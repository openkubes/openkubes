package labcompat

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

const fixtureImage = "registry.example/fixture:1"

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type hfx struct {
	t     *testing.T
	c     *cluster
	clk   *clock
	st    *store.SQLite
	e     *engine.Engine
	h     *HOTL
	mcp   *httptest.Server
	admin *httptest.Server
	obs   *httptest.Server
}

func newHOTL(t *testing.T) *hfx {
	t.Helper()
	f := &hfx{t: t, c: newCluster(), clk: &clock{t: time.Now().UTC().Truncate(time.Second)}}
	raw, err := os.ReadFile("../../spec/examples/kagent-lab.policy.yaml")
	f.must(err)
	pol, err := policy.Load(raw, policy.Runtime{ControlPlaneNamespaces: []string{"kagent-execution", "kagent"}})
	f.must(err)
	f.st, err = store.Open(ctx, store.Options{Path: filepath.Join(t.TempDir(), "ledger.db"), Now: f.clk.Now})
	f.must(err)
	t.Cleanup(func() { _ = f.st.Close() })
	f.must(f.st.BindCluster(ctx, "kind-ok-hitl-hotl-lab", clusterUID))
	keys := map[string]engine.WitnessKey{"lab-repair-verifier-1": {Identity: RepairVerifierIdentity, Key: witnessKey.Public().(ed25519.PublicKey)}}
	f.e, err = engine.New(engine.Config{Store: f.st, Policy: pol, Live: f.c, Writer: f.c,
		Witness:     witness{c: f.c, now: f.clk.Now, identity: RepairVerifierIdentity, keyID: "lab-repair-verifier-1"},
		WitnessKeys: keys, ClusterUID: clusterUID, Executor: RepairExecutorIdentity, Profile: "hotl", Holder: "pod-1", Now: f.clk.Now})
	f.must(err)
	f.must(f.e.ActivatePolicy(ctx, "lab-install"))
	if ok, err := f.st.AcquireLease(ctx, "hotl", "pod-1", time.Hour); err != nil || !ok {
		t.Fatal("lease", err)
	}
	_, err = f.e.Start(ctx)
	f.must(err)
	f.h = &HOTL{Engine: f.e, Store: f.st, Executor: RepairExecutorIdentity, Cluster: clusterUID, Operator: RepairOperatorPrincipal(), Now: f.clk.Now,
		Observer: &RepairObserver{Live: f.c, Identity: RepairExecutorIdentity, ClusterUID: clusterUID, FixtureImage: fixtureImage, Now: f.clk.Now}}
	f.mcp = httptest.NewServer(f.h.Handler(clientKey))
	f.admin = httptest.NewServer(f.h.Admin(operatorKey))
	witnessObs := &RepairObserver{Live: f.c, Identity: RepairVerifierIdentity, ClusterUID: clusterUID, FixtureImage: fixtureImage, Now: f.clk.Now}
	f.obs = httptest.NewServer(witnessObs.Handler(operatorKey))
	t.Cleanup(f.mcp.Close)
	t.Cleanup(f.admin.Close)
	t.Cleanup(f.obs.Close)
	return f
}

func (f *hfx) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func fixturePod() map[string]any {
	return map[string]any{"automountServiceAccountToken": false,
		"volumes": []any{map[string]any{"name": "state", "emptyDir": map[string]any{}}},
		"containers": []any{map[string]any{"name": "worker", "image": fixtureImage,
			"command":      []any{"/bin/sh", "-ec", repairCommand},
			"volumeMounts": []any{map[string]any{"name": "state", "mountPath": "/lab"}},
			"securityContext": map[string]any{"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true,
				"capabilities": map[string]any{"drop": []any{"ALL"}}}}}}
}

// repairable adds Deployment, ReplicaSet, PDB and Ready Pods p0..pN-1.
func (f *hfx) repairable(name string, replicas int) {
	d := deployment(name, replicas)
	meta(d)["uid"] = "uid-deployment-" + name
	d["spec"].(map[string]any)["template"].(map[string]any)["spec"] = fixturePod()
	f.c.put(d)
	f.c.put(engine.Object{"kind": "ReplicaSet", "metadata": map[string]any{"name": name + "-h1", "namespace": labNamespace, "uid": "uid-rs-" + name,
		"labels":          map[string]any{"app": name},
		"annotations":     map[string]any{"deployment.kubernetes.io/revision": "1"},
		"ownerReferences": []any{map[string]any{"kind": "Deployment", "name": name, "uid": "uid-deployment-" + name, "controller": true}}},
		"spec":   map[string]any{"replicas": float64(replicas), "template": map[string]any{"metadata": map[string]any{"labels": map[string]any{"app": name}}, "spec": fixturePod()}},
		"status": map[string]any{"readyReplicas": float64(replicas)}})
	f.c.put(engine.Object{"kind": "PodDisruptionBudget", "metadata": map[string]any{"name": name, "namespace": labNamespace, "generation": float64(1)},
		"spec": map[string]any{"minAvailable": float64(replicas - 1), "unhealthyPodEvictionPolicy": "IfHealthyBudget",
			"selector": map[string]any{"matchLabels": map[string]any{"app": name}}},
		"status": map[string]any{"observedGeneration": float64(1), "expectedPods": float64(replicas), "desiredHealthy": float64(replicas - 1),
			"currentHealthy": float64(replicas)}})
	for i := range replicas {
		f.pod(name, fmt.Sprintf("p%d", i), true)
	}
}

func (f *hfx) pod(dep, suffix string, ready bool) {
	status := "True"
	if !ready {
		status = "False"
	}
	f.c.put(engine.Object{"kind": "Pod",
		"metadata": map[string]any{"name": dep + "-h1-" + suffix, "namespace": labNamespace, "uid": "uid-pod-" + dep + "-" + suffix,
			"labels":          map[string]any{"app": dep},
			"ownerReferences": []any{map[string]any{"kind": "ReplicaSet", "uid": "uid-rs-" + dep, "controller": true}}},
		"spec": fixturePod(),
		"status": map[string]any{"phase": "Running", "conditions": []any{map[string]any{"type": "Ready", "status": status,
			"lastTransitionTime": f.clk.Now().Add(-10 * time.Minute).Format(time.RFC3339)}}}})
}

// fault makes pod suffix fail like the fixture: not Ready, exit code 23.
func (f *hfx) fault(dep, suffix string) {
	f.c.edit("Pod", dep+"-h1-"+suffix, func(o engine.Object) {
		st := o["status"].(map[string]any)
		st["conditions"] = []any{map[string]any{"type": "Ready", "status": "False", "lastTransitionTime": f.clk.Now().Format(time.RFC3339)}}
		st["containerStatuses"] = []any{map[string]any{"name": "worker", "lastState": map[string]any{"terminated": map[string]any{"exitCode": float64(23)}}}}
	})
	f.c.edit("PodDisruptionBudget", dep, func(o engine.Object) {
		o["status"].(map[string]any)["currentHealthy"] = o["status"].(map[string]any)["expectedPods"].(float64) - 1
	})
}

// replace simulates the ReplicaSet controller after an eviction.
func (f *hfx) replace(dep, suffix string) {
	f.pod(dep, suffix, true)
	f.c.edit("PodDisruptionBudget", dep, func(o engine.Object) {
		o["status"].(map[string]any)["currentHealthy"] = o["status"].(map[string]any)["expectedPods"]
	})
}

func (f *hfx) observe(name string) (int, map[string]any) {
	f.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, f.obs.URL+"/observe?deployment="+name, nil)
	req.Header.Set("Authorization", "Bearer "+operatorKey)
	res, err := http.DefaultClient.Do(req)
	f.must(err)
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (f *hfx) binding(name string) string {
	f.t.Helper()
	code, out := f.observe(name)
	if code != 200 {
		f.t.Fatalf("observe %s: %d %v", name, code, out)
	}
	return out["observed"].(map[string]any)["binding"].(string)
}

func (f *hfx) grant(body map[string]any) (int, map[string]any) {
	f.t.Helper()
	return post(f.t, f.admin.URL+"/grant", operatorKey, body)
}

func (f *hfx) granted(name string, uses int) string {
	f.t.Helper()
	code, out := f.grant(map[string]any{"deployment": name, "binding": f.binding(name), "ttl_seconds": 600, "max_uses": uses, "min_interval_seconds": 60})
	if code != 200 {
		f.t.Fatalf("grant: %d %v", code, out)
	}
	return out["id"].(string)
}

func (f *hfx) state() RepairLedger {
	f.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, f.admin.URL+"/state", nil)
	req.Header.Set("Authorization", "Bearer "+operatorKey)
	res, err := http.DefaultClient.Do(req)
	f.must(err)
	defer res.Body.Close()
	var l RepairLedger
	f.must(json.NewDecoder(res.Body).Decode(&l))
	return l
}

func (f *hfx) tick() {
	f.t.Helper()
	_, err := f.e.RunDetectors(ctx)
	f.must(err)
	f.clk.Advance(time.Second) // the witness reads after the claim
	VerifyPending(ctx, f.e, f.st, f.t.Logf)
}

func (f *hfx) inspect() map[string]any {
	f.t.Helper()
	fx := &fx{t: f.t, mcp: f.mcp}
	return fx.tool("inspect_repair", map[string]any{"namespace": labNamespace, "name": "selected"})
}

func (f *hfx) writes() int {
	f.c.mu.Lock()
	defer f.c.mu.Unlock()
	return f.c.writes
}

// Lab: hotl install, hotl-fault, positive repair; D11: the detector repairs,
// the witness verifies, the agent only reads.
func TestDetectorRepairsUnderMandate(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 2)
	id := f.granted("repair-once", 2)
	l := f.state()
	m := l.Mandates[id]
	if l.Stopped || l.Active != id || m.Status != "ACTIVE" || m.Revoked || m.Issuer != "local-repair-operator" || m.Action != repairAction ||
		m.Binding != f.binding("repair-once") || m.Expires.Sub(m.Issued) != 600*time.Second || l.Engine != "ok-control-plane" {
		t.Fatalf("mandate %+v ledger %+v", m, l)
	}
	f.tick()
	if f.writes() != 0 || len(f.state().Operations) != 0 {
		t.Fatal("a healthy deployment was repaired")
	}
	if r := f.inspect(); r["status"] != "HEALTHY" || r["last_operation"] != nil {
		t.Fatalf("inspect healthy: %v", r)
	}
	f.fault("repair-once", "p1")
	if r := f.inspect(); r["status"] != "REPAIR_PENDING" {
		t.Fatalf("inspect before the detector: %v", r)
	}
	f.tick() // not due: min_interval_seconds
	if f.writes() != 0 {
		t.Fatal("the detector ran before min_interval_seconds")
	}
	f.clk.Advance(61 * time.Second)
	f.tick()
	if f.writes() != 1 {
		t.Fatalf("writes %d", f.writes())
	}
	if r := f.inspect(); r["status"] != string(store.StatusAppliedUnverified) {
		t.Fatalf("inspect converging: %v", r)
	}
	l = f.state()
	if len(l.Operations) != 1 {
		t.Fatalf("operations %+v", l.Operations)
	}
	var op *RepairOperation
	for _, o := range l.Operations {
		op = o
	}
	if op.Status != string(store.StatusAppliedUnverified) || op.Witness != nil {
		t.Fatalf("unverified operation shows a readback: %+v", op)
	}
	f.replace("repair-once", "p2")
	f.clk.Advance(3 * time.Second)
	f.tick()
	l = f.state()
	op = l.Operations[op.ID]
	if op.Status != "VERIFIED" || op.Client != "detector" || op.MandateID != id || op.Pod.Name != "repair-once-h1-p1" || !op.Pod.Fault ||
		op.Witness == nil || op.Witness.Identity != RepairVerifierIdentity || op.Witness.Observed.DeploymentUID != "uid-deployment-repair-once" ||
		op.Request["verb"] != "evict" || op.Request["uid"] != "uid-pod-repair-once-p1" || op.Submission == nil || len(op.RequestDigest) != 64 {
		t.Fatalf("verified operation %+v witness %+v", op, op.Witness)
	}
	for _, p := range op.Witness.Observed.Pods {
		if p.UID == op.Pod.UID || !p.Ready {
			t.Fatalf("readback %+v", op.Witness.Observed.Pods)
		}
	}
	if l.Mandates[id].Uses != 1 || l.Mandates[id].Revoked {
		t.Fatalf("uses %+v", l.Mandates[id])
	}
	v := l.Verifications[op.ID]
	if len(v) == 0 || v[len(v)-1].Verdict != "SATISFIED" || v[len(v)-1].KeyID != "lab-repair-verifier-1" {
		t.Fatalf("verifications %+v", v)
	}
	var kinds []string
	for _, e := range l.Events {
		if e.Operation == op.ID {
			kinds = append(kinds, e.Kind)
			if e.Kind == "AUTHORIZED_INTENT" && (e.Identity != RepairExecutorIdentity || e.RequestDigest != op.RequestDigest || e.Mandate != id) {
				t.Fatalf("intent %+v", e)
			}
		}
	}
	if strings.Join(kinds, ",") != "PROPOSED,AUTHORIZED_INTENT,EXECUTION_RESULT,INDEPENDENT_READBACK" {
		t.Fatalf("events %v", kinds)
	}
	// The lab's offline evidence check (verify-repair.jq) runs over this export.
	if out := os.Getenv("OK236_REPAIR_LEDGER_OUT"); out != "" {
		b, _ := json.MarshalIndent(l, "", " ")
		f.must(os.WriteFile(out, b, 0o600))
	}
	r := f.inspect()
	last := r["last_operation"].(map[string]any)
	if r["status"] != "HEALTHY" || last["status"] != "VERIFIED" || last["verified_by_witness"] != true ||
		!strings.Contains(r["final_response"].(map[string]any)["final_report"].(string), "VERIFIED by "+RepairVerifierIdentity) {
		t.Fatalf("inspect after repair: %v", r)
	}
	// A later mandate for the same UID has not repaired anything yet.
	f.clk.Advance(time.Second)
	if next := f.granted("repair-once", 2); next == id {
		t.Fatal("mandate was not superseded")
	}
	r = f.inspect()
	if r["status"] != "HEALTHY" || r["last_operation"] != nil ||
		strings.Contains(r["final_response"].(map[string]any)["final_report"].(string), "Last repair under the mandate") {
		t.Fatalf("fresh mandate inherited a historical repair: %v", r)
	}
}

// D11: the agent has no write tool left.
func TestAgentHasOnlyInspect(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 2)
	f.granted("repair-once", 2)
	f.fault("repair-once", "p1")
	code, out := post(t, f.mcp.URL+"/mcp", clientKey, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	tools := out["result"].(map[string]any)["tools"].([]any)
	if code != 200 || len(tools) != 1 || tools[0].(map[string]any)["name"] != "inspect_repair" {
		t.Fatalf("tools %v", out)
	}
	fx := &fx{t: t, mcp: f.mcp}
	for _, name := range []string{"execute_repair", "propose_rollout_restore", "propose_change", "execute_change"} {
		fx.refused(name, map[string]any{"operation_id": strings.Repeat("a", 32), "digest": strings.Repeat("b", 64)}, "UNSUPPORTED_REPAIR_TOOL")
	}
	fx.refused("inspect_repair", map[string]any{"namespace": "default", "name": "selected"}, "SCOPE_DENIED")
	f.repairable("web", 2)
	outside, denied := fx.call("/mcp", clientKey, "inspect_repair", map[string]any{"namespace": labNamespace, "name": "web"})
	if !denied || outside["error"] != "SCOPE_DENIED: deployment" {
		t.Fatalf("a name outside the mandate must be refused before observation: %v", outside)
	}
	if r := fx.tool("inspect_repair", map[string]any{"namespace": "kagent-lab", "name": "repair-once"}); r["status"] != "REPAIR_PENDING" {
		t.Fatalf("explicit mandated inspect: %v", r)
	}
	if code, _ := post(t, f.mcp.URL+"/mcp", operatorKey, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}); code != 401 {
		t.Fatal("operator key accepted as agent")
	}
	if code, _ := post(t, f.admin.URL+"/stop", clientKey, nil); code != 401 {
		t.Fatal("agent key reached the operator API")
	}
	if f.writes() != 0 || len(f.state().Operations) != 0 {
		t.Fatal("an agent call wrote")
	}
}

func TestGrantRefusals(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 2)
	f.repairable("web", 3)
	binding := f.binding("repair-once")
	for name, body := range map[string]map[string]any{
		"ttl 0":         {"ttl_seconds": 0, "max_uses": 1, "min_interval_seconds": 60},
		"ttl 59":        {"ttl_seconds": 59, "max_uses": 1, "min_interval_seconds": 60},
		"ttl > 1h":      {"ttl_seconds": 3601, "max_uses": 1, "min_interval_seconds": 60},
		"no uses":       {"ttl_seconds": 60, "max_uses": 0, "min_interval_seconds": 60},
		"11 uses":       {"ttl_seconds": 60, "max_uses": 11, "min_interval_seconds": 60},
		"interval 59":   {"ttl_seconds": 60, "max_uses": 1, "min_interval_seconds": 59},
		"interval > 1h": {"ttl_seconds": 60, "max_uses": 1, "min_interval_seconds": 3601},
	} {
		if code, out := f.grant(body); code != 409 || out["error"] != "MANDATE_LIMITS_DENIED" {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	if code, out := f.grant(map[string]any{"binding": strings.Repeat("0", 64), "ttl_seconds": 60, "max_uses": 1, "min_interval_seconds": 60}); code != 409 ||
		!strings.HasPrefix(out["error"].(string), "MANDATE_REVIEW_CHANGED") {
		t.Fatalf("stale review: %d %v", code, out)
	}
	f.fault("web", "p0")
	if code, out := f.grant(map[string]any{"deployment": "web", "ttl_seconds": 60, "max_uses": 1, "min_interval_seconds": 60}); code != 409 ||
		!strings.HasPrefix(out["error"].(string), "MANDATE_BASELINE_NOT_HEALTHY") {
		t.Fatalf("unhealthy baseline: %d %v", code, out)
	}
	f.c.mu.Lock()
	delete(f.c.objs, key("PodDisruptionBudget", labNamespace, "repair-once"))
	f.c.mu.Unlock()
	if code, out := f.grant(map[string]any{"binding": binding, "ttl_seconds": 60, "max_uses": 1, "min_interval_seconds": 60}); code != 409 ||
		!strings.HasPrefix(out["error"].(string), "PDB_MISSING") {
		t.Fatalf("missing PDB: %d %v", code, out)
	}
	if code, _ := f.grant(map[string]any{"ttl_seconds": 60, "max_uses": 1, "min_interval_seconds": 60, "extra": true}); code != 400 {
		t.Fatal("unknown field accepted")
	}
	if len(f.state().Mandates) != 0 {
		t.Fatalf("a refused grant recorded a mandate: %+v", f.state().Mandates)
	}
}

// The review is bound to the engine's own pins: a change between the
// operator's read and the engine's read is rejected, not approved.
func TestGrantRejectsChangedReview(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 2)
	binding := f.binding("repair-once")
	f.c.edit("PodDisruptionBudget", "repair-once", func(o engine.Object) {
		o["spec"].(map[string]any)["minAvailable"] = float64(0)
	})
	code, out := f.grant(map[string]any{"binding": binding, "ttl_seconds": 60, "max_uses": 1, "min_interval_seconds": 60})
	if code != 409 || !strings.HasPrefix(out["error"].(string), "MANDATE_REVIEW_CHANGED") {
		t.Fatalf("%d %v", code, out)
	}
}

// onGet runs fn once, just before the n-th Get of kind.
type onGet struct {
	engine.LiveReader
	kind string
	n    int
	fn   func()
}

func (o *onGet) Get(ctx context.Context, kind, ns, name string) (engine.Object, error) {
	if kind == o.kind {
		if o.n--; o.n == 0 {
			o.fn()
		}
	}
	return o.LiveReader.Get(ctx, kind, ns, name)
}

// The budget changes after the engine pinned it but before the grant is
// decided: the human reviewed a state that is gone, so nothing is granted.
func TestGrantRejectsReviewChangedDuringGrant(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 2)
	binding := f.binding("repair-once")
	obs := f.h.Observer
	obs.Live = &onGet{LiveReader: f.c, kind: "Deployment", n: 2, fn: func() {
		f.c.edit("PodDisruptionBudget", "repair-once", func(o engine.Object) {
			o["spec"].(map[string]any)["minAvailable"] = float64(0)
		})
	}}
	code, out := f.grant(map[string]any{"binding": binding, "ttl_seconds": 60, "max_uses": 1, "min_interval_seconds": 60})
	if code != 409 || !strings.HasPrefix(out["error"].(string), "MANDATE_REVIEW_CHANGED") {
		t.Fatalf("%d %v", code, out)
	}
	if l := f.state(); !l.Stopped || len(l.Mandates) != 1 {
		t.Fatalf("a changed review left authority: %+v", l.Mandates)
	}
	for _, m := range f.state().Mandates {
		if m.Status != "REJECTED" {
			t.Fatalf("mandate %s", m.Status)
		}
	}
}

func TestStopAndRevoke(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 2)
	f.repairable("web", 2)
	a := f.granted("repair-once", 2)
	b := f.granted("web", 2)
	if code, out := post(t, f.admin.URL+"/revoke", operatorKey, map[string]any{"mandate_id": b}); code != 200 || out["revoked"] != true {
		t.Fatalf("revoke: %d %v", code, out)
	}
	if code, _ := post(t, f.admin.URL+"/revoke", operatorKey, map[string]any{"mandate_id": "nope"}); code != 400 {
		t.Fatal("malformed ID accepted")
	}
	if code, _ := post(t, f.admin.URL+"/revoke", operatorKey, map[string]any{"mandate_id": strings.Repeat("c", 32)}); code != 409 {
		t.Fatal("unknown mandate revoked")
	}
	if l := f.state(); l.Stopped || l.Mandates[a].Revoked || !l.Mandates[b].Revoked {
		t.Fatalf("after one revoke: %+v", l.Mandates)
	}
	if code, out := post(t, f.admin.URL+"/stop", operatorKey, nil); code != 200 || out["stopped"] != true {
		t.Fatalf("stop: %d %v", code, out)
	}
	l := f.state()
	if !l.Stopped || !l.Mandates[a].Revoked || l.Mandates[a].StatusReason != "MANDATE_REVOKED_OR_STOPPED" {
		t.Fatalf("after stop: %+v", l.Mandates)
	}
	f.fault("repair-once", "p1")
	f.clk.Advance(61 * time.Second)
	f.tick()
	if f.writes() != 0 {
		t.Fatal("a revoked mandate repaired")
	}
	fx := &fx{t: t, mcp: f.mcp}
	fx.refused("inspect_repair", map[string]any{"namespace": labNamespace, "name": "selected"}, "NO_ACTIVE_MANDATE")
	var revoked int
	for _, e := range l.Events {
		if e.Kind == "REVOKED" {
			revoked++
		}
	}
	if revoked != 2 {
		t.Fatalf("revocation events %+v", l.Events)
	}
}

// Lab: single_use_drill. An exhausted mandate authorizes nothing more.
func TestSingleUseExhausts(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 2)
	id := f.granted("repair-once", 1)
	f.fault("repair-once", "p1")
	f.tick()
	f.replace("repair-once", "p2")
	f.clk.Advance(3 * time.Second)
	f.tick()
	l := f.state()
	if m := l.Mandates[id]; m.Uses != 1 || m.Status != "EXHAUSTED" || !m.Revoked || !l.Stopped {
		t.Fatalf("after one use: %+v stopped=%v", m, l.Stopped)
	}
	f.fault("repair-once", "p0")
	f.clk.Advance(61 * time.Second)
	f.tick()
	if f.writes() != 1 || f.state().Mandates[id].Uses != 1 {
		t.Fatal("an exhausted mandate repaired again")
	}
}

// A new grant for the same deployment supersedes the old mandate.
func TestGrantSupersedes(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 2)
	a := f.granted("repair-once", 1)
	b := f.granted("repair-once", 2)
	l := f.state()
	if !l.Mandates[a].Revoked || l.Mandates[a].StatusReason != "superseded" || l.Mandates[b].Revoked || l.Active != b {
		t.Fatalf("%+v", l.Mandates)
	}
}

func TestParallelLimit(t *testing.T) {
	f := newHOTL(t)
	for i := range maxParallelMandates {
		name := fmt.Sprintf("app%d", i)
		f.repairable(name, 2)
		f.granted(name, 1)
	}
	f.repairable("one-more", 2)
	code, out := f.grant(map[string]any{"deployment": "one-more", "ttl_seconds": 60, "max_uses": 1, "min_interval_seconds": 60})
	if code != 409 || !strings.HasPrefix(out["error"].(string), "MANDATE_PARALLEL_LIMIT") {
		t.Fatalf("%d %v", code, out)
	}
	// Rotation: "selected" visits every mandated deployment in turn.
	seen := map[string]bool{}
	for range maxParallelMandates {
		seen[f.inspect()["deployment"].(string)] = true
	}
	if len(seen) != maxParallelMandates {
		t.Fatalf("rotation visited %v", seen)
	}
}

// A detector refusal is reported to the agent as DENIED with its code.
func TestDetectorRefusalIsReported(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 3)
	f.granted("repair-once", 2)
	f.fault("repair-once", "p1")
	f.fault("repair-once", "p2") // two failing Pods: no single safe candidate
	f.tick()
	r := f.inspect()
	if r["status"] != "DENIED" || !strings.HasPrefix(r["request_error"].(string), "INSUFFICIENT_HEALTHY_CAPACITY") && !strings.HasPrefix(r["request_error"].(string), "NO_SAFE_REPAIR_CANDIDATE") {
		t.Fatalf("%v", r)
	}
	if f.writes() != 0 {
		t.Fatal("refused detector wrote")
	}
}

// allow_restore grants the pinned restore instead of eviction: one ACTIVE
// mandate per target.
func TestAllowRestoreGrantsRestore(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 2)
	code, out := f.grant(map[string]any{"binding": f.binding("repair-once"), "allow_restore": true, "ttl_seconds": 600, "max_uses": 1, "min_interval_seconds": 60})
	if code != 200 || out["action"] != restoreAction || out["allow_restore"] != true || out["template_digest"] == "" {
		t.Fatalf("%d %v", code, out)
	}
	f.tick()
	if f.writes() != 0 {
		t.Fatal("a healthy rollout was restored")
	}
}

func TestRepairObserver(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 2)
	code, out := f.observe("")
	o := out["observed"].(map[string]any)
	if code != 200 || out["identity"] != RepairVerifierIdentity || out["cluster_uid"] != clusterUID || o["deployment_name"] != "repair-once" ||
		o["demo_fault_supported"] != true || len(o["pods"].([]any)) != 2 || o["desired_healthy"] != float64(1) {
		t.Fatalf("%d %v", code, out)
	}
	f.fault("repair-once", "p1")
	_, out = f.observe("repair-once")
	for _, p := range out["observed"].(map[string]any)["pods"].([]any) {
		pod := p.(map[string]any)
		if (pod["name"] == "repair-once-h1-p1") != (pod["fault_exit_23"] == true && pod["ready"] == false) {
			t.Fatalf("fault not observed: %v", pod)
		}
	}
	cases := map[string]func(){
		"PDB_MISSING": func() {
			f.repairable("nopdb", 2)
			f.c.mu.Lock()
			delete(f.c.objs, key("PodDisruptionBudget", labNamespace, "nopdb"))
			f.c.mu.Unlock()
		},
		"INSUFFICIENT_REPLICAS": func() {
			f.repairable("single", 2)
			f.c.edit("Deployment", "single", func(o engine.Object) { o["spec"].(map[string]any)["replicas"] = float64(1) })
		},
		"ROLLOUT_NOT_STABLE": func() {
			f.repairable("rolling", 2)
			f.c.edit("Deployment", "rolling", func(o engine.Object) { o["status"].(map[string]any)["updatedReplicas"] = float64(1) })
		},
		"GITOPS_MANAGED": func() {
			f.repairable("argo", 2)
			f.c.edit("Deployment", "argo", func(o engine.Object) { meta(o)["labels"].(map[string]any)["argocd.argoproj.io/instance"] = "x" })
		},
		"AUTOSCALER_OWNS_REPAIR_BASELINE": func() {
			f.repairable("scaled", 2)
			f.c.put(engine.Object{"kind": "HorizontalPodAutoscaler", "metadata": map[string]any{"name": "scaled", "namespace": labNamespace},
				"spec": map[string]any{"scaleTargetRef": map[string]any{"kind": "Deployment", "name": "scaled"}}})
		},
		"FOREIGN_REPAIR_OWNER": func() {
			f.repairable("foreign", 2)
			f.c.edit("Pod", "foreign-h1-p0", func(o engine.Object) {
				meta(o)["ownerReferences"] = []any{map[string]any{"kind": "ReplicaSet", "uid": "someone-else", "controller": true}}
			})
		},
		"UNSAFE_REPAIR_POD": func() {
			f.repairable("unsafe", 2)
			f.c.edit("Pod", "unsafe-h1-p0", func(o engine.Object) { o["spec"].(map[string]any)["hostNetwork"] = true })
		},
		"DEPLOYMENT_NOT_FOUND": func() {},
	}
	names := map[string]string{"PDB_MISSING": "nopdb", "INSUFFICIENT_REPLICAS": "single", "ROLLOUT_NOT_STABLE": "rolling", "GITOPS_MANAGED": "argo",
		"AUTOSCALER_OWNS_REPAIR_BASELINE": "scaled", "FOREIGN_REPAIR_OWNER": "foreign", "UNSAFE_REPAIR_POD": "unsafe", "DEPLOYMENT_NOT_FOUND": "ghost"}
	for code, setup := range cases {
		setup()
		status, out := f.observe(names[code])
		if status != 409 || !strings.HasPrefix(out["error"].(string), code) {
			t.Errorf("%s: %d %v", code, status, out)
		}
	}
	req, _ := http.NewRequest(http.MethodGet, f.obs.URL+"/observe?deployment=repair-once", nil)
	req.Header.Set("Authorization", "Bearer "+clientKey)
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 401 {
		t.Fatal("agent key observed")
	}
}

func TestMissingBudgetOnObservedStalledRolloutAllowsSetupOnly(t *testing.T) {
	f := newHOTL(t)
	const name = "stalled"
	f.repairable(name, 2)
	f.c.edit("Deployment", name, func(o engine.Object) {
		status := o["status"].(map[string]any)
		status["updatedReplicas"], status["readyReplicas"] = float64(1), float64(2)
	})
	f.c.mu.Lock()
	pdbKey := key("PodDisruptionBudget", labNamespace, name)
	pdb := f.c.objs[pdbKey]
	delete(f.c.objs, pdbKey)
	f.c.mu.Unlock()
	for _, tc := range []struct {
		ready, observed int
		want            string
	}{
		{2, 1, "PDB_MISSING:"},
		{1, 1, "PDB_MISSING:"},
		{0, 1, "PDB_SETUP_WAIT_FOR_READY:"},
		{2, 0, "ROLLOUT_NOT_STABLE:"},
	} {
		f.c.edit("Deployment", name, func(o engine.Object) {
			status := o["status"].(map[string]any)
			status["readyReplicas"], status["observedGeneration"] = float64(tc.ready), float64(tc.observed)
		})
		code, out := f.observe(name)
		if code != 409 || !strings.HasPrefix(out["error"].(string), tc.want) || out["observed"] != nil {
			t.Fatalf("ready=%d observed=%d: %d %v", tc.ready, tc.observed, code, out)
		}
	}
	f.c.mu.Lock()
	f.c.objs[pdbKey] = pdb
	f.c.mu.Unlock()
	f.c.edit("Deployment", name, func(o engine.Object) {
		o["status"].(map[string]any)["observedGeneration"] = float64(1)
	})
	if code, out := f.observe(name); code != 409 || !strings.HasPrefix(out["error"].(string), "ROLLOUT_NOT_STABLE:") {
		t.Fatalf("a budget made the stalled deployment an eligible HOTL baseline: %d %v", code, out)
	}
}

// A Deployment missing one of its Pods is neither a grantable baseline nor
// HEALTHY: the remaining Ready Pod does not prove the desired count.
func TestMissingReplicaIsNotHealthy(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 3)
	f.granted("repair-once", 3)
	f.c.mu.Lock()
	delete(f.c.objs, key("Pod", labNamespace, "repair-once-h1-p1"))
	f.c.mu.Unlock()
	if r := f.inspect(); r["status"] != "REPAIR_PENDING" {
		t.Fatalf("missing replica reported %v", r["status"])
	}
	if code, out := f.grant(map[string]any{"ttl_seconds": 60, "max_uses": 1, "min_interval_seconds": 60}); code != 409 || out["error"] != "MANDATE_BASELINE_NOT_PROVEN" {
		t.Fatalf("grant over a missing replica: %d %v", code, out)
	}
}
