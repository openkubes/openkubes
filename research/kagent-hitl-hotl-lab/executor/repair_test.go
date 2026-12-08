package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeRepair struct {
	state    RepairSnapshot
	calls    int
	err      error
	readHook func()
}

func (f *fakeRepair) Observe(context.Context, string) (RepairSnapshot, error) {
	if f.readHook != nil {
		f.readHook()
	}
	copy := f.state
	copy.Pods = append([]RepairPod(nil), f.state.Pods...)
	return copy, nil
}
func (f *fakeRepair) Evict(_ context.Context, _ string, p RepairPod) error {
	f.calls++
	if f.err != nil {
		return f.err
	}
	for i := range f.state.Pods {
		if f.state.Pods[i].UID == p.UID {
			f.state.Pods[i] = RepairPod{Name: "repair-once-rs-new", UID: "replacement", Version: "30", Owner: "rs", Ready: true, Phase: "Running"}
		}
	}
	f.state.CurrentHealthy = len(f.state.Pods)
	return nil
}
func repairTestEngine(t *testing.T) (*RepairEngine, *fakeRepair, *time.Time) {
	t.Helper()
	now := time.Now().UTC()
	f := &fakeRepair{state: RepairSnapshot{At: now, DeploymentUID: "deployment", Generation: 1, SpecDigest: "spec", TemplateDigest: "template", PDBUID: "pdb", PDBDigest: "pdb-spec", CurrentHealthy: 1, DesiredHealthy: 1,
		Pods: []RepairPod{{Name: "repair-once-rs-good", UID: "healthy", Version: "10", Owner: "rs", Ready: true, Phase: "Running"}, {Name: "repair-once-rs-bad", UID: "faulted", Version: "12", Owner: "rs", Fault: true, Phase: "Running"}}}}
	e, err := newRepairEngine(filepath.Join(t.TempDir(), "repair.json"), "test-cluster", f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	e.clock = func() time.Time { return now }
	e.witness = func(context.Context, string) (RepairWitness, error) {
		return RepairWitness{repairVerifierIdentity, "test-cluster", now, f.state}, nil
	}
	return e, f, &now
}
func repairProposal(t *testing.T, e *RepairEngine) *RepairOperation {
	t.Helper()
	v, err := e.inspect(context.Background(), namespace, repairName)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := v.(*RepairOperation)
	if !ok {
		t.Fatalf("no repair operation: %T", v)
	}
	return p
}
func repairGrant(t *testing.T, e *RepairEngine) *RepairMandate {
	t.Helper()
	g, err := e.grant(context.Background(), repairName, "", time.Minute, 3, 60)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestRepairMaximumTTLUsesOneIssuanceInstant(t *testing.T) {
	e, _, now := repairTestEngine(t)
	// A real clock advances between calls; a frozen test clock concealed the
	// extra nanoseconds that made a maximum-duration mandate unusable.
	e.clock = func() time.Time {
		*now = now.Add(time.Nanosecond)
		return *now
	}
	g, err := e.grant(context.Background(), repairName, "", time.Hour, 3, 60)
	if err != nil {
		t.Fatal(err)
	}
	if g.Expires.Sub(g.Issued) != time.Hour {
		t.Fatalf("maximum TTL drifted: %v", g.Expires.Sub(g.Issued))
	}
	p := repairProposal(t, e)
	if _, err = e.execute(context.Background(), p.ID, p.Digest); err != nil {
		t.Fatalf("maximum-duration mandate could not repair: %v", err)
	}
}

func TestRepairMandateTargetsSelectedThreeReplicaDeployment(t *testing.T) {
	e, f, _ := repairTestEngine(t)
	f.state.DeploymentName = "demo-app"
	f.state.DeploymentReplicas = 3
	f.state.Binding = "reviewed-intent"
	f.state.CurrentHealthy = 3
	f.state.Pods = []RepairPod{
		{Name: "demo-app-rs-first", UID: "first", Owner: "rs", Version: "1", Phase: "Running", Ready: true},
		{Name: "demo-app-rs-second", UID: "second", Owner: "rs", Version: "2", Phase: "Running", Ready: true},
		{Name: "demo-app-rs-third", UID: "third", Owner: "rs", Version: "3", Phase: "Running", Ready: true},
	}
	ctx := context.Background()
	if _, err := e.grant(ctx, "demo-app", "stale", time.Hour, 10, 60); err == nil {
		t.Fatal("accepted a stale review")
	}
	if _, err := e.grant(ctx, "demo-app", f.state.Binding, time.Hour, 11, 60); err == nil {
		t.Fatal("accepted more than ten uses")
	}
	g, err := e.grant(ctx, "demo-app", f.state.Binding, time.Hour, 10, 60)
	if err != nil || g.DeploymentName != "demo-app" || g.MaxUses != 10 {
		t.Fatalf("grant: %v, %v", g, err)
	}
	f.state.Pods[2].Ready = false
	f.state.Pods[2].Failure = "crash-loop"
	f.state.CurrentHealthy = 2
	if _, err = e.inspect(ctx, namespace, repairName); err == nil {
		t.Fatal("active mandate exposed an unrelated deployment")
	}
	selected, err := e.inspect(ctx, namespace, "selected")
	if err != nil {
		t.Fatal(err)
	}
	p := selected.(*RepairOperation)
	if p.Pod.UID != "third" || p.Pod.Fault {
		t.Fatalf("wrong candidate: %+v", p.Pod)
	}
	result, err := e.execute(ctx, p.ID, p.Digest)
	if err != nil || result.Status != "VERIFIED" || f.calls != 1 {
		t.Fatalf("repair: %v, %v, evictions=%d", result, err, f.calls)
	}
	report := repairModelReport(result, result.Before, "")
	if !report.Outcome.Verified || report.Outcome.ReadyPods != 3 ||
		report.Outcome.PreservedPods == nil || *report.Outcome.PreservedPods != 2 {
		t.Fatalf("incorrect independent report for three replicas: %+v", report.Outcome)
	}
}

func TestRepairWireExposesOnlyExplicitOperationID(t *testing.T) {
	e, f, _ := repairTestEngine(t)
	g := repairGrant(t, e)
	r := httptest.NewRequest("POST", "/mcp", nil)
	v, err := e.call(r, "inspect_repair", json.RawMessage(`{"namespace":"kagent-lab","name":"repair-once"}`))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(v)
	var view map[string]any
	if err = json.Unmarshal(data, &view); err != nil {
		t.Fatal(err)
	}
	id, _ := view["operation_id"].(string)
	hash, _ := view["digest"].(string)
	if id == "" || id == g.ID || e.state.Operations[id] == nil || view["id"] != nil || view["mandate_id"] != nil {
		t.Fatalf("ambiguous repair operation identifier: %s", data)
	}
	wrong, _ := json.Marshal(map[string]string{"operation_id": g.ID, "digest": hash})
	if _, err = e.call(r, "execute_repair", wrong); err == nil || err.Error() != "REPAIR_OPERATION_NOT_FOUND" || f.calls != 0 {
		t.Fatalf("mandate ID confused with an executable operation: %v", err)
	}
	args, _ := json.Marshal(map[string]string{"operation_id": id, "digest": hash})
	if _, err = e.call(r, "execute_repair", args); err != nil || f.calls != 1 {
		t.Fatalf("explicit operation ID failed: %v", err)
	}
}

func TestRepairStandingMandateEvictsOnceAndVerifies(t *testing.T) {
	e, f, _ := repairTestEngine(t)
	g := repairGrant(t, e)
	p := repairProposal(t, e)
	// Status churn is allowed; the actual request must bind the fresh version.
	f.state.Pods[1].Version = "13"
	result, err := e.execute(context.Background(), p.ID, p.Digest)
	if err != nil || result.Status != "VERIFIED" || result.Witness == nil || f.calls != 1 {
		t.Fatalf("repair failed: %+v %v calls=%d", result, err, f.calls)
	}
	if result.Submission.Version != "13" || result.RequestDigest == "" || e.state.Mandates[g.ID].Uses != 1 {
		t.Fatal("actual fresh request/use evidence missing")
	}
	if _, err = e.execute(context.Background(), p.ID, p.Digest); err == nil {
		t.Fatal("repair replay succeeded")
	}
	if f.calls != 1 {
		t.Fatal("repair replay reached API")
	}
}
func TestRepairDeniesMissingRevokedExpiredAndForeignAuthority(t *testing.T) {
	for _, which := range []string{"missing", "revoked", "expired", "owner", "template", "pdb", "digest", "namespace", "client", "exhausted", "rate", "capacity", "healthy-target"} {
		t.Run(which, func(t *testing.T) {
			e, f, now := repairTestEngine(t)
			var g *RepairMandate
			if which != "missing" {
				g = repairGrant(t, e)
			}
			p := repairProposal(t, e)
			hash := p.Digest
			switch which {
			case "revoked":
				if err := e.stop(); err != nil {
					t.Fatal(err)
				}
			case "expired":
				*now = g.Expires.Add(time.Second)
			case "owner":
				f.state.DeploymentUID = "foreign"
			case "template":
				f.state.TemplateDigest = "changed"
			case "pdb":
				f.state.PDBDigest = "changed"
			case "digest":
				hash = "wrong"
			case "namespace":
				e.state.Operations[p.ID].Namespace = "default"
			case "client":
				e.state.Operations[p.ID].Client = "hitl-agent"
			case "exhausted":
				e.state.Mandates[g.ID].Uses = 3
			case "rate":
				e.state.LastSubmit = *now
			case "capacity":
				f.state.CurrentHealthy = 0
				f.state.Pods[0].Ready = false
			case "healthy-target":
				f.state.Pods[1].Ready = true
			}
			if _, err := e.execute(context.Background(), p.ID, hash); err == nil {
				t.Fatal("unsafe repair accepted")
			}
			if f.calls != 0 {
				t.Fatal("unsafe repair reached API")
			}
		})
	}
}
func TestRepairRevocationWhileLiveReadIsPreparing(t *testing.T) {
	e, f, _ := repairTestEngine(t)
	repairGrant(t, e)
	p := repairProposal(t, e)
	entered, resume := make(chan struct{}), make(chan struct{})
	f.readHook = func() { close(entered); <-resume }
	result := make(chan error, 1)
	go func() { _, err := e.execute(context.Background(), p.ID, p.Digest); result <- err }()
	<-entered
	if err := e.stop(); err != nil {
		t.Fatal(err)
	}
	close(resume)
	if err := <-result; err == nil || !strings.Contains(err.Error(), "REVOKED") {
		t.Fatalf("pre-submit stop did not deny: %v", err)
	}
	if f.calls != 0 {
		t.Fatal("revoked preparing request reached API")
	}
}
func TestRepairPersistenceExpiryAndUnknownOutcomeFailClosed(t *testing.T) {
	for _, which := range []string{"persistence", "expiry-during-read", "expiry-during-fsync", "unknown", "refused"} {
		t.Run(which, func(t *testing.T) {
			e, f, now := repairTestEngine(t)
			g := repairGrant(t, e)
			p := repairProposal(t, e)
			switch which {
			case "persistence":
				e.write = func(string, []byte) error { return errors.New("fsync failed") }
			case "expiry-during-read":
				f.readHook = func() { *now = g.Expires.Add(time.Second) }
			case "expiry-during-fsync":
				e.write = func(path string, data []byte) error {
					err := atomicWrite(path, data)
					*now = g.Expires.Add(time.Second)
					return err
				}
			case "unknown":
				f.err = errors.New("response lost")
			case "refused":
				f.err = APIStatusError{429}
			}
			if _, err := e.execute(context.Background(), p.ID, p.Digest); err == nil {
				t.Fatal("unsafe outcome reported success")
			}
			expected := 0
			if which == "unknown" || which == "refused" {
				expected = 1
			}
			if f.calls != expected {
				t.Fatalf("calls=%d expected=%d", f.calls, expected)
			}
			if _, err := e.execute(context.Background(), p.ID, p.Digest); err == nil {
				t.Fatal("unsafe operation replay succeeded")
			}
			if f.calls != expected {
				t.Fatal("unsafe replay submitted again")
			}
		})
	}
}
func TestRepairReadbackRejectsSelfClaimsAndLosesNoHealthyReplica(t *testing.T) {
	e, f, now := repairTestEngine(t)
	repairGrant(t, e)
	p := repairProposal(t, e)
	f.Evict(context.Background(), repairName, p.Pod)
	valid := RepairWitness{repairVerifierIdentity, "test-cluster", *now, f.state}
	if !repaired(*p, valid) {
		t.Fatal("valid replacement not recognized")
	}
	for _, which := range []string{"self", "wrong-cluster", "old-pod", "other-healthy-replaced", "desired-spec"} {
		w := valid
		w.Observed.Pods = append([]RepairPod(nil), valid.Observed.Pods...)
		switch which {
		case "self":
			w.Identity = repairIdentity
		case "wrong-cluster":
			w.Cluster = "other"
		case "old-pod":
			w.Observed.Pods[1].UID = p.Pod.UID
		case "other-healthy-replaced":
			w.Observed.Pods[0].UID = "foreign"
		case "desired-spec":
			w.Observed.SpecDigest = "different"
		}
		if repaired(*p, w) {
			t.Fatalf("untrustworthy read-back accepted: %s", which)
		}
	}
}
func TestRepairAdminCannotBeCalledWithAgentCredential(t *testing.T) {
	e, _, _ := repairTestEngine(t)
	r := httptest.NewRequest("POST", "/grant", strings.NewReader(`{"ttl_seconds":3600,"max_uses":3,"min_interval_seconds":60}`))
	r.Header.Set("Authorization", "Bearer "+strings.Repeat("a", 64))
	w := httptest.NewRecorder()
	e.admin(strings.Repeat("b", 64)).ServeHTTP(w, r)
	if w.Code != 401 || len(e.state.Mandates) != 0 {
		t.Fatal("agent granted itself authority")
	}
}

func TestRepairCandidateRequiresRemainingHealthyCapacity(t *testing.T) {
	_, f, _ := repairTestEngine(t)
	f.state.CurrentHealthy = 0
	f.state.Pods[0].Ready = false
	if _, err := repairCandidate(f.state); err == nil {
		t.Fatal("zero healthy capacity allowed repair")
	}
}

func TestRepairRestartPreservesUncertainUseAndBlocksFurtherMutation(t *testing.T) {
	e, f, _ := repairTestEngine(t)
	g := repairGrant(t, e)
	p := repairProposal(t, e)
	e.state.Mandates[g.ID].Uses = 1
	e.state.Operations[p.ID].Status = "EXECUTING"
	if err := e.persist(); err != nil {
		t.Fatal(err)
	}
	e.Close()
	restarted, err := newRepairEngine(e.file, "test-cluster", f)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	if restarted.state.Operations[p.ID].Status != "UNKNOWN" || restarted.state.Mandates[g.ID].Uses != 1 {
		t.Fatal("uncertain reservation restored")
	}
	next := repairProposal(t, restarted)
	if _, err = restarted.execute(context.Background(), next.ID, next.Digest); err == nil {
		t.Fatal("unverified prior operation allowed another mutation")
	}
	if f.calls != 0 {
		t.Fatal("uncertain replay reached API")
	}
}
