package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// multiRepair is a fake cluster with several independently observed deployments.
type multiRepair struct {
	states map[string]*RepairSnapshot
	errs   map[string]error
	calls  map[string]int
}

func (f *multiRepair) Observe(_ context.Context, name string) (RepairSnapshot, error) {
	if err := f.errs[name]; err != nil {
		return RepairSnapshot{}, err
	}
	s, ok := f.states[name]
	if !ok {
		return RepairSnapshot{}, errors.New("DEPLOYMENT_UNAVAILABLE")
	}
	copy := *s
	copy.Pods = append([]RepairPod(nil), s.Pods...)
	return copy, nil
}

func (f *multiRepair) Evict(_ context.Context, name string, p RepairPod) error {
	f.calls[name]++
	s := f.states[name]
	for i := range s.Pods {
		if s.Pods[i].UID == p.UID {
			s.Pods[i] = RepairPod{Name: name + "-rs-new", UID: name + "-replacement", Version: "30", Owner: "rs", Ready: true, Phase: "Running"}
		}
	}
	s.CurrentHealthy = len(s.Pods)
	return nil
}

func (f *multiRepair) add(name string) {
	pods := make([]RepairPod, 3)
	for i := range pods {
		pods[i] = RepairPod{Name: fmt.Sprintf("%s-rs-%d", name, i), UID: fmt.Sprintf("%s-%d", name, i), Version: "1", Owner: "rs", Ready: true, Phase: "Running"}
	}
	f.states[name] = &RepairSnapshot{DeploymentName: name, DeploymentUID: name + "-uid", Generation: 1, SpecDigest: name + "-spec",
		TemplateDigest: name + "-template", PDBUID: name + "-pdb", PDBDigest: name + "-pdb-spec", DeploymentReplicas: 3,
		CurrentHealthy: 3, DesiredHealthy: 1, Pods: pods}
}

func (f *multiRepair) breakPod(name string) {
	s := f.states[name]
	s.Pods[2].Ready = false
	s.Pods[2].Fault = true
	s.CurrentHealthy = 2
}

func parallelEngine(t *testing.T, names ...string) (*RepairEngine, *multiRepair, *time.Time) {
	t.Helper()
	now := time.Now().UTC()
	f := &multiRepair{states: map[string]*RepairSnapshot{}, errs: map[string]error{}, calls: map[string]int{}}
	for _, name := range names {
		f.add(name)
	}
	e, err := newRepairEngine(filepath.Join(t.TempDir(), "repair.json"), "test-cluster", f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	e.clock = func() time.Time { return now }
	e.witness = func(_ context.Context, name string) (RepairWitness, error) {
		s, err := f.Observe(context.Background(), name)
		return RepairWitness{repairVerifierIdentity, "test-cluster", now, s}, err
	}
	return e, f, &now
}

func grantFor(t *testing.T, e *RepairEngine, name string) *RepairMandate {
	t.Helper()
	g, err := e.grant(context.Background(), name, "", 30*time.Minute, 3, 60)
	if err != nil {
		t.Fatalf("grant %s: %v", name, err)
	}
	return g
}

func selected(t *testing.T, e *RepairEngine) *RepairOperation {
	t.Helper()
	v, err := e.inspect(context.Background(), namespace, "selected")
	if err != nil {
		t.Fatal(err)
	}
	p, ok := v.(*RepairOperation)
	if !ok {
		t.Fatalf("no repair operation: %#v", v)
	}
	return p
}

func TestRepairParallelMandatesRepairEachDeployment(t *testing.T) {
	e, f, now := parallelEngine(t, "hotl-a", "hotl-b")
	a, b := grantFor(t, e, "hotl-a"), grantFor(t, e, "hotl-b")
	if e.state.Mandates[a.ID].Revoked || e.state.Mandates[b.ID].Revoked {
		t.Fatal("a grant for another deployment revoked an existing mandate")
	}
	for _, name := range []string{"hotl-b", "hotl-a"} {
		f.breakPod(name)
		p := selected(t, e)
		if p.Before.DeploymentName != name {
			t.Fatalf("selected %s, want the broken %s", p.Before.DeploymentName, name)
		}
		if result, err := e.execute(context.Background(), p.ID, p.Digest); err != nil || result.Status != "VERIFIED" {
			t.Fatalf("repair of %s: %v %v", name, result, err)
		}
		*now = now.Add(61 * time.Second)
	}
	if f.calls["hotl-a"] != 1 || f.calls["hotl-b"] != 1 || e.state.Mandates[a.ID].Uses != 1 || e.state.Mandates[b.ID].Uses != 1 {
		t.Fatalf("each mandate must pay for its own deployment: calls=%v", f.calls)
	}
}

func TestRepairRegrantSupersedesOnlySameDeployment(t *testing.T) {
	e, _, _ := parallelEngine(t, "hotl-a", "hotl-b")
	first, other := grantFor(t, e, "hotl-a"), grantFor(t, e, "hotl-b")
	second := grantFor(t, e, "hotl-a")
	if !e.state.Mandates[first.ID].Revoked || e.state.Mandates[second.ID].Revoked || e.state.Mandates[other.ID].Revoked {
		t.Fatal("regrant must supersede exactly the previous mandate of the same deployment")
	}
}

func TestRepairRotationDoesNotStarveOtherDeployments(t *testing.T) {
	e, f, _ := parallelEngine(t, "hotl-a", "hotl-b", "hotl-c")
	for _, name := range []string{"hotl-a", "hotl-b", "hotl-c"} {
		grantFor(t, e, name)
	}
	// hotl-a needs attention but has no safe automated repair; hotl-c has one.
	f.errs["hotl-a"] = errors.New("INSUFFICIENT_REPLICAS: scale to at least two replicas")
	f.breakPod("hotl-c")
	if p := selected(t, e); p.Before.DeploymentName != "hotl-c" {
		t.Fatalf("actionable repair starved: selected %s", p.Before.DeploymentName)
	}
	f.errs["hotl-b"] = errors.New("DEPLOYMENT_UNAVAILABLE")
	f.add("hotl-c")
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		_, err := e.inspect(context.Background(), namespace, "selected")
		if err == nil {
			t.Fatal("attention without an error")
		}
		seen[strings.SplitN(err.Error(), ":", 2)[0]] = true
	}
	if !seen["INSUFFICIENT_REPLICAS"] || !seen["DEPLOYMENT_UNAVAILABLE"] {
		t.Fatalf("checks did not rotate across deployments needing attention: %v", seen)
	}
}

func TestRepairRevokeOneMandateKeepsOthers(t *testing.T) {
	e, f, _ := parallelEngine(t, "hotl-a", "hotl-b")
	a := grantFor(t, e, "hotl-a")
	grantFor(t, e, "hotl-b")
	f.breakPod("hotl-a")
	p := selected(t, e)
	if _, err := e.revoke(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.execute(context.Background(), p.ID, p.Digest); err == nil || !strings.Contains(err.Error(), "MANDATE_REVOKED_OR_STOPPED") {
		t.Fatalf("revoked mandate still authorized: %v", err)
	}
	f.add("hotl-a")
	f.breakPod("hotl-b")
	q := selected(t, e)
	if q.Before.DeploymentName != "hotl-b" {
		t.Fatalf("revoked deployment still checked: %s", q.Before.DeploymentName)
	}
	if result, err := e.execute(context.Background(), q.ID, q.Digest); err != nil || result.Status != "VERIFIED" || f.calls["hotl-a"] != 0 {
		t.Fatalf("other mandate stopped working: %v %v calls=%v", result, err, f.calls)
	}
	if e.state.Stopped {
		t.Fatal("revoking one mandate stopped all automation")
	}
}

func TestRepairUncertainOutcomeBlocksOnlyItsDeployment(t *testing.T) {
	e, f, now := parallelEngine(t, "hotl-a", "hotl-b")
	grantFor(t, e, "hotl-a")
	grantFor(t, e, "hotl-b")
	f.breakPod("hotl-a")
	p := selected(t, e)
	e.state.Operations[p.ID].Status = "UNKNOWN"
	*now = now.Add(61 * time.Second)
	again := selected(t, e)
	if _, err := e.execute(context.Background(), again.ID, again.Digest); err == nil || !strings.Contains(err.Error(), "PREVIOUS_REPAIR_NOT_VERIFIED") {
		t.Fatalf("uncertain outcome did not block its own deployment: %v", err)
	}
	f.add("hotl-a")
	f.breakPod("hotl-b")
	q := selected(t, e)
	if result, err := e.execute(context.Background(), q.ID, q.Digest); err != nil || result.Status != "VERIFIED" {
		t.Fatalf("uncertain outcome on hotl-a blocked hotl-b: %v %v", result, err)
	}
	if f.calls["hotl-a"] != 0 {
		t.Fatal("blocked deployment reached the API")
	}
}

func TestRepairParallelMandateLimit(t *testing.T) {
	names := make([]string, maxParallelMandates+1)
	for i := range names {
		names[i] = fmt.Sprintf("hotl-%02d", i)
	}
	e, _, _ := parallelEngine(t, names...)
	for _, name := range names[:maxParallelMandates] {
		grantFor(t, e, name)
	}
	if _, err := e.grant(context.Background(), names[maxParallelMandates], "", time.Minute, 1, 60); err == nil || !strings.Contains(err.Error(), "MANDATE_PARALLEL_LIMIT") {
		t.Fatalf("parallel mandate limit not enforced: %v", err)
	}
	grantFor(t, e, names[0]) // replacing an existing mandate stays possible
}

func TestRepairHealthyCheckNamesEveryMandatedDeployment(t *testing.T) {
	e, _, _ := parallelEngine(t, "hotl-a", "hotl-b")
	grantFor(t, e, "hotl-a")
	grantFor(t, e, "hotl-b")
	v, err := e.call(httptest.NewRequest("POST", "/mcp", nil), "inspect_repair", json.RawMessage(`{"namespace":"kagent-lab","name":"selected"}`))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(v)
	if !strings.Contains(string(data), "Checked mandated deployments: hotl-a, hotl-b") || !strings.Contains(string(data), `"status":"HEALTHY"`) {
		t.Fatalf("healthy report does not name every checked deployment: %s", data)
	}
}

func TestRepairAdminRevokeRequiresOperatorKey(t *testing.T) {
	e, _, _ := parallelEngine(t, "hotl-a")
	g := grantFor(t, e, "hotl-a")
	operator, agent := strings.Repeat("b", 64), strings.Repeat("a", 64)
	for _, key := range []string{agent, operator} {
		r := httptest.NewRequest("POST", "/revoke", strings.NewReader(`{"mandate_id":"`+g.ID+`"}`))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		e.admin(operator).ServeHTTP(w, r)
		if key == agent && (w.Code != 401 || e.state.Mandates[g.ID].Revoked) {
			t.Fatal("agent credential revoked a mandate")
		}
		if key == operator && (w.Code != 200 || !e.state.Mandates[g.ID].Revoked) {
			t.Fatalf("operator revoke failed: %d %s", w.Code, w.Body)
		}
	}
}
