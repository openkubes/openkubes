package labcompat

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

var ctx = context.Background()

const (
	clientKey   = "client-key-0123456789abcdef0123456789abcdef"
	operatorKey = "operator-key-0123456789abcdef0123456789abcdef"
	diagnoseKey = "diagnose-key-0123456789abcdef0123456789abcdef"
	clusterUID  = "cluster-uid-1"
	executorID  = "system:serviceaccount:kagent-execution:lab-executor"
)

type fx struct {
	t     *testing.T
	c     *cluster
	st    *store.SQLite
	h     *HITL
	mcp   *httptest.Server
	admin *httptest.Server
}

type staticDiagnoser struct{}

func (staticDiagnoser) Inspect(_ context.Context, name string) (json.RawMessage, error) {
	if name == "missing" {
		return nil, engine.ErrNotFound
	}
	return json.RawMessage(`{"deployment":"` + name + `"}`), nil
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, c: newCluster()}
	raw, err := os.ReadFile("../../spec/examples/kagent-lab.policy.yaml")
	f.must(err)
	pol, err := policy.Load(raw, policy.Runtime{ControlPlaneNamespaces: []string{"kagent-execution", "kagent"}})
	f.must(err)
	f.st, err = store.Open(ctx, store.Options{Path: filepath.Join(t.TempDir(), "ledger.db")})
	f.must(err)
	t.Cleanup(func() { _ = f.st.Close() })
	f.must(f.st.BindCluster(ctx, "kind-ok-hitl-hotl-lab", clusterUID))
	e, err := engine.New(engine.Config{Store: f.st, Policy: pol, Live: f.c, Writer: f.c, Witness: witness{c: f.c}, WitnessKeys: witnessKeys,
		ClusterUID: clusterUID, Executor: executorID, Profile: "hitl", Holder: "pod-1"})
	f.must(err)
	f.must(e.ActivatePolicy(ctx, "lab-install"))
	if ok, err := f.st.AcquireLease(ctx, "hitl", "pod-1", time.Hour); err != nil || !ok {
		t.Fatal("lease", err)
	}
	_, err = e.Start(ctx)
	f.must(err)
	f.h = &HITL{Engine: e, Store: f.st, Diagnoser: staticDiagnoser{}, Cluster: clusterUID, Agent: AgentPrincipal(), Operator: OperatorPrincipal()}
	f.mcp = httptest.NewServer(f.h.Handler(clientKey, diagnoseKey))
	f.admin = httptest.NewServer(f.h.Admin(operatorKey))
	t.Cleanup(f.mcp.Close)
	t.Cleanup(f.admin.Close)
	f.c.put(deployment("web", 2))
	return f
}

func (f *fx) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func post(t *testing.T, url, key string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

// call invokes a tool on /mcp and returns the decoded text and isError.
func (f *fx) call(path, key, tool string, args any) (map[string]any, bool) {
	f.t.Helper()
	code, out := post(f.t, f.mcp.URL+path, key, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": tool, "arguments": args}})
	if code != 200 {
		f.t.Fatalf("%s: HTTP %d %v", tool, code, out)
	}
	result := out["result"].(map[string]any)
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	var v map[string]any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		f.t.Fatalf("%s: %s", tool, text)
	}
	return v, result["isError"].(bool)
}

func (f *fx) tool(tool string, args any) map[string]any {
	f.t.Helper()
	v, isErr := f.call("/mcp", clientKey, tool, args)
	if isErr {
		f.t.Fatalf("%s: %v", tool, v)
	}
	return v
}

// refused calls a tool that must fail with an error starting with prefix.
func (f *fx) refused(tool string, args any, prefix string) {
	f.t.Helper()
	v, isErr := f.call("/mcp", clientKey, tool, args)
	msg, _ := v["error"].(string)
	if !isErr || !strings.HasPrefix(msg, prefix) {
		f.t.Fatalf("%s: want error %q, got %v", tool, prefix, v)
	}
}

func (f *fx) decide(body map[string]any) (int, map[string]any) {
	f.t.Helper()
	return post(f.t, f.admin.URL+"/decision", operatorKey, body)
}

func (f *fx) approve(p map[string]any) map[string]any {
	f.t.Helper()
	code, out := f.decide(map[string]any{"proposal_id": p["id"], "digest": p["digest"], "mode": "one-time", "decision": "approve", "ttl_seconds": 60})
	if code != 200 {
		f.t.Fatalf("approve: %d %v", code, out)
	}
	return out["approval"].(map[string]any)
}

func (f *fx) state() Ledger {
	f.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, f.admin.URL+"/state", nil)
	req.Header.Set("Authorization", "Bearer "+operatorKey)
	res, err := http.DefaultClient.Do(req)
	f.must(err)
	defer res.Body.Close()
	var l Ledger
	f.must(json.NewDecoder(res.Body).Decode(&l))
	return l
}

func (f *fx) kinds(proposal string) []string {
	var out []string
	for _, e := range f.state().Events {
		if e.Proposal == proposal {
			out = append(out, e.Kind)
		}
	}
	return out
}

func scale(name, value string) map[string]any {
	return map[string]any{"action": "set_deployment_replicas", "namespace": "kagent-lab", "name": name, "value": value}
}

func execArgs(p map[string]any) map[string]any {
	return p["execute_arguments"].(map[string]any)
}

// The agents see exactly the old tools (golden captured from the lab executor
// at ok236-prod/step-08).
func TestToolsAreTheOldExecutors(t *testing.T) {
	f := newFx(t)
	golden, err := os.ReadFile("testdata/hitl-tools.json")
	f.must(err)
	_, out := post(t, f.mcp.URL+"/mcp", clientKey, map[string]any{"jsonrpc": "2.0", "id": 7, "method": "tools/list"})
	var want, got any
	f.must(json.Unmarshal(golden, &want))
	raw, _ := json.Marshal(out["result"].(map[string]any)["tools"])
	f.must(json.Unmarshal(raw, &got))
	a, _ := json.Marshal(want)
	b, _ := json.Marshal(got)
	if string(a) != string(b) {
		t.Fatalf("tools differ from the old executor:\n%s\n%s", a, b)
	}
}

func TestTransport(t *testing.T) {
	f := newFx(t)
	if code, out := post(t, f.mcp.URL+"/mcp", "wrong-key-0123456789abcdef0123456789", map[string]any{}); code != 401 || out["error"] != "UNAUTHORIZED_CLIENT" {
		t.Fatalf("wrong key: %d %v", code, out)
	}
	if code, _ := post(t, f.mcp.URL+"/mcp", diagnoseKey, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}); code != 401 {
		t.Fatalf("diagnose key on /mcp: %d", code)
	}
	if code, _ := post(t, f.mcp.URL+"/mcp", clientKey, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); code != 202 {
		t.Fatalf("notification: %d", code)
	}
	if code, out := post(t, f.mcp.URL+"/mcp", clientKey, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"protocolVersion": "2025-06-18"}}); code != 200 || out["result"].(map[string]any)["protocolVersion"] != "2025-06-18" {
		t.Fatalf("initialize: %d %v", code, out)
	}
	if _, out := post(t, f.mcp.URL+"/mcp", clientKey, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "resources/list"}); out["error"].(map[string]any)["code"] != float64(-32601) {
		t.Fatalf("unknown method: %v", out)
	}
	if code, out := post(t, f.mcp.URL+"/mcp", clientKey, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping", "extra": true}); code != 400 || out["error"] != "INVALID_RPC" {
		t.Fatalf("unknown field: %d %v", code, out)
	}
	req, _ := http.NewRequest(http.MethodGet, f.mcp.URL+"/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+clientKey)
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 405 {
		t.Fatalf("GET: %v %v", res, err)
	}
	if code, out := post(t, f.admin.URL+"/state", clientKey, nil); code != 401 || out["error"] != "OPERATOR_AUTH_REQUIRED" {
		t.Fatalf("client key on admin: %d %v", code, out)
	}
	v, isErr := f.call("/mcp", clientKey, "propose_change", map[string]any{"action": "set_deployment_replicas", "namespace": "kagent-lab", "name": "web", "value": "3", "replicas": 3})
	if !isErr || !strings.Contains(v["error"].(string), "unknown field") {
		t.Fatalf("unknown argument: %v", v)
	}
	if v, isErr := f.call("/mcp", clientKey, "delete_everything", map[string]any{}); !isErr || v["error"] != "UNKNOWN_TOOL" {
		t.Fatalf("unknown tool: %v", v)
	}
}

// Lab: phase4-drills.sh boundary_drills and the approve/execute/verify flow.
func TestApproveExecuteVerify(t *testing.T) {
	f := newFx(t)
	p := f.tool("propose_change", scale("web", "3"))
	if p["status"] != "PENDING" || p["risk"] != "HITL" || p["client"] != "hitl-agent" || len(p["digest"].(string)) != 64 || len(p["id"].(string)) != 32 {
		t.Fatalf("proposal %v", p)
	}
	args := execArgs(p)
	if args["value"] != "3" || args["proposal_id"] != p["id"] || args["digest"] != p["digest"] {
		t.Fatalf("execute_arguments %v", args)
	}
	before := p["before"].(map[string]any)
	if before["value"] != float64(2) || before["uid"] == "" || before["resource_version"] == "" {
		t.Fatalf("before %v", before)
	}
	if patch := p["patch"].([]any); len(patch) < 3 || patch[0].(map[string]any)["op"] != "test" {
		t.Fatalf("patch %v", patch)
	}
	f.refused("execute_change", args, "PERMISSION_REQUIRED")
	read := map[string]any{"proposal_id": p["id"]}
	wantCommand := "make approval-grant PROPOSAL=" + p["id"].(string) + " DIGEST=" + p["digest"].(string) + " TTL_SECONDS=120"
	if got := f.tool("get_proposal", read); !strings.HasSuffix(got["final_report"].(string), "\n"+wantCommand) || f.c.writes != 0 || len(f.state().Grants) != 0 {
		t.Fatalf("missing approval report or unexpected change: %v", got)
	}
	g := f.approve(p)
	if got := f.tool("get_proposal", read); strings.Contains(got["final_report"].(string), "make approval-grant") {
		t.Fatalf("proposal already has an approval: %v", got)
	}
	if g["proposal_id"] != p["id"] || g["digest"] != p["digest"] || g["mode"] != "one-time" || g["issuer_key_id"] != "local-operator" || g["consumed"] != false {
		t.Fatalf("approval %v", g)
	}
	wrong := maps(args)
	wrong["digest"] = strings.Repeat("0", 64)
	f.refused("execute_change", wrong, "DIGEST_MISMATCH")
	other := maps(args)
	other["value"] = "4"
	f.refused("execute_change", other, "DISPLAYED_CHANGE_MISMATCH")
	if f.c.writes != 0 {
		t.Fatalf("%d writes before a valid execution", f.c.writes)
	}
	out := f.tool("execute_change", args)
	applied := out["proposal"].(map[string]any)
	if applied["status"] != "APPLIED_NOT_VERIFIED" || f.c.writes != 1 {
		t.Fatalf("execution %v, %d writes", out, f.c.writes)
	}
	f.refused("execute_change", args, "PROPOSAL_APPLIED_NOT_VERIFIED")
	if f.c.writes != 1 {
		t.Fatal("replay wrote again")
	}
	f.h.VerifyOnce(ctx, t.Logf)
	got := f.tool("get_proposal", map[string]any{"proposal_id": p["id"]})
	if got["status"] != "VERIFIED" || got["terminal"] != true || !strings.Contains(got["final_report"].(string), "witness") {
		t.Fatalf("get_proposal %v", got)
	}
	l := f.state()
	if l.Schema != LedgerSchema || l.Cluster != clusterUID || l.Engine != "ok-control-plane" {
		t.Fatalf("ledger header %+v", l)
	}
	gr := l.Grants[g["id"].(string)]
	if gr == nil || !gr.Consumed || gr.Revoked {
		t.Fatalf("grant %+v", gr)
	}
	ver := l.Verifications[p["id"].(string)]
	if len(ver) != 1 || ver[0].Verdict != "SATISFIED" || ver[0].Witness != witnessIdentity || ver[0].Purpose != "verification" {
		t.Fatalf("verifications %+v", ver)
	}
	var intent, result bool
	for _, e := range l.Events {
		intent = intent || (e.Kind == "AUTHORIZED_INTENT" && e.Identity == executorID && e.Grant == g["id"] && e.Digest == p["digest"])
		result = result || (e.Kind == "EXECUTION_RESULT" && e.Result == "APPLIED_NOT_VERIFIED")
	}
	kinds := f.kinds(p["id"].(string))
	if !intent || !result || !slices.Contains(kinds, "PROPOSED") || !slices.Contains(kinds, "APPROVED") || !slices.Contains(kinds, "DENIED") {
		t.Fatalf("events %v", kinds)
	}
	d, _ := f.c.Get(ctx, "Deployment", labNamespace, "web")
	if d["spec"].(map[string]any)["replicas"] != float64(3) {
		t.Fatal("replicas not 3")
	}
}

func TestApprovalCommandRequiresPendingPermissionRefusal(t *testing.T) {
	f := newFx(t)
	p := f.tool("propose_change", scale("web", "3"))
	read := map[string]any{"proposal_id": p["id"]}
	assertNoCommand := func() {
		t.Helper()
		if got := f.tool("get_proposal", read); strings.Contains(got["final_report"].(string), "make approval-grant") {
			t.Fatalf("unexpected approval command: %v", got)
		}
	}
	assertNoCommand()
	bad := maps(execArgs(p))
	bad["digest"] = strings.Repeat("0", 64)
	f.refused("execute_change", bad, "DIGEST_MISMATCH")
	assertNoCommand()
	f.refused("execute_change", execArgs(p), "PERMISSION_REQUIRED")
	f.h.Now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	assertNoCommand()
}

func maps(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

func TestRejectIsFinal(t *testing.T) {
	f := newFx(t)
	p := f.tool("propose_change", scale("web", "3"))
	if code, out := f.decide(map[string]any{"proposal_id": p["id"], "digest": p["digest"], "decision": "reject"}); code != 409 || out["error"] != "REJECTION_REASON_REQUIRED" {
		t.Fatalf("reject without reason: %d %v", code, out)
	}
	code, out := f.decide(map[string]any{"proposal_id": p["id"], "digest": p["digest"], "decision": "reject", "reason": "not during the freeze"})
	if code != 200 || out["decision"] != "reject" || out["approval"] != nil {
		t.Fatalf("reject: %d %v", code, out)
	}
	got := f.tool("get_proposal", map[string]any{"proposal_id": p["id"]})
	if got["status"] != "REJECTED" || got["reason"] != "not during the freeze" || got["terminal"] != true ||
		strings.Contains(got["final_report"].(string), "make approval-grant") {
		t.Fatalf("get_proposal %v", got)
	}
	f.refused("execute_change", execArgs(p), "PROPOSAL_REJECTED: not during the freeze")
	if code, out := f.decide(map[string]any{"proposal_id": p["id"], "digest": p["digest"], "mode": "one-time", "decision": "approve", "ttl_seconds": 60}); code != 409 || out["error"] != "PROPOSAL_NOT_PENDING" {
		t.Fatalf("approve after reject: %d %v", code, out)
	}
	if kinds := f.kinds(p["id"].(string)); !slices.Contains(kinds, "REJECTED") {
		t.Fatalf("events %v", kinds)
	}
	for _, e := range f.state().Events {
		if e.Kind == "REJECTED" && e.Result != "not during the freeze" {
			t.Fatalf("rejection event %+v", e)
		}
	}
	if f.c.writes != 0 {
		t.Fatal("a rejected proposal wrote")
	}
}

func TestDecisionRefusals(t *testing.T) {
	f := newFx(t)
	p := f.tool("propose_change", scale("web", "3"))
	base := func(edit func(map[string]any)) map[string]any {
		b := map[string]any{"proposal_id": p["id"], "digest": p["digest"], "mode": "one-time", "decision": "approve", "ttl_seconds": 60}
		edit(b)
		return b
	}
	for name, tc := range map[string]struct {
		body map[string]any
		want string
	}{
		"standing":       {base(func(b map[string]any) { b["mode"] = "standing" }), "FRESH_ONE_TIME_APPROVAL_REQUIRED"},
		"unknown":        {base(func(b map[string]any) { b["decision"] = "maybe" }), "FRESH_ONE_TIME_APPROVAL_REQUIRED"},
		"ttl zero":       {base(func(b map[string]any) { b["ttl_seconds"] = 0 }), "APPROVAL_TTL_DENIED"},
		"ttl long":       {base(func(b map[string]any) { b["ttl_seconds"] = 121 }), "APPROVAL_TTL_DENIED"},
		"wrong digest":   {base(func(b map[string]any) { b["digest"] = strings.Repeat("0", 64) }), "PROPOSAL_MISMATCH"},
		"wrong proposal": {base(func(b map[string]any) { b["proposal_id"] = store.NewID() }), "PROPOSAL_MISMATCH"},
	} {
		if code, out := f.decide(tc.body); code != 409 || out["error"] != tc.want {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	if code, out := f.decide(map[string]any{"proposal_id": p["id"], "unknown": 1}); code != 400 {
		t.Fatalf("unknown field: %d %v", code, out)
	}
	g := f.approve(p)
	if code, out := f.decide(base(func(map[string]any) {})); code != 409 || out["error"] != "APPROVAL_ALREADY_EXISTS" {
		t.Fatalf("second approval: %d %v", code, out)
	}
	if code, out := f.decide(map[string]any{"decision": "revoke", "approval_id": g["id"]}); code != 200 || out["revoked"] != true {
		t.Fatalf("revoke: %d %v", code, out)
	}
	f.refused("execute_change", execArgs(p), "APPROVAL_INVALID_EXPIRED_REVOKED_OR_CONSUMED")
	if code, out := f.decide(map[string]any{"decision": "revoke", "approval_id": store.NewID()}); code != 409 || out["error"] != "APPROVAL_NOT_FOUND" {
		t.Fatalf("revoke unknown: %d %v", code, out)
	}
	if gr := f.state().Grants[g["id"].(string)]; gr == nil || !gr.Revoked {
		t.Fatalf("grant %+v", gr)
	}
	if f.c.writes != 0 {
		t.Fatal("refused decisions wrote")
	}
}

func TestScopeErrors(t *testing.T) {
	f := newFx(t)
	f.c.put(ingress("healthy"))
	f.c.put(service("healthy"))
	f.c.put(service("healthy-alt"))
	for name, tc := range map[string]struct {
		args map[string]any
		want string
	}{
		"namespace":      {map[string]any{"action": "set_deployment_replicas", "namespace": "kube-system", "name": "web", "value": "3"}, "SCOPE_DENIED: namespace"},
		"too many":       {scale("web", "11"), "SCOPE_DENIED: scale value"},
		"not a number":   {scale("web", "03"), "SCOPE_DENIED: scale value"},
		"action":         {map[string]any{"action": "delete_deployment", "namespace": "kagent-lab", "name": "web", "value": "x"}, "UNSUPPORTED_ACTION"},
		"backend":        {map[string]any{"action": "set_ingress_backend", "namespace": "kagent-lab", "name": "lab-ingress", "value": "admin"}, "SCOPE_DENIED: ingress action"},
		"image registry": {map[string]any{"action": "set_deployment_image", "namespace": "kagent-lab", "name": "web", "value": "app=ghcr.io/evil/app:1"}, "SCOPE_DENIED: "},
		"no change":      {scale("web", "2"), "NO_CHANGE_REQUIRED"},
		"missing target": {scale("nothing", "3"), "TARGET_NOT_FOUND"},
	} {
		v, isErr := f.call("/mcp", clientKey, "propose_change", tc.args)
		if msg, _ := v["error"].(string); !isErr || !strings.HasPrefix(msg, tc.want) {
			t.Errorf("%s: %v", name, v)
		}
	}
	v, _ := f.call("/mcp", clientKey, "propose_change", scale("web", "11"))
	if !strings.HasPrefix(v["next_step"].(string), "Invalid or unsupported arguments") {
		t.Fatalf("hint %v", v)
	}
	if got := f.state(); len(got.Proposals) != 0 {
		t.Fatalf("refused proposals recorded: %v", got.Proposals)
	}
	f.refused("get_proposal", map[string]any{"proposal_id": store.NewID()}, "PROPOSAL_NOT_FOUND")
}

func TestTargetChangedBeforeExecution(t *testing.T) {
	f := newFx(t)
	p := f.tool("propose_change", scale("web", "3"))
	f.approve(p)
	f.c.edit("Deployment", "web", func(o engine.Object) { o["spec"].(map[string]any)["replicas"] = float64(5) })
	f.refused("execute_change", execArgs(p), "TARGET_CHANGED")
	if f.c.writes != 0 {
		t.Fatal("a changed target was written")
	}
}

func TestLostAnswerIsUnknownAndBlocks(t *testing.T) {
	f := newFx(t)
	p := f.tool("propose_change", scale("web", "3"))
	f.approve(p)
	f.c.lost = &engine.APIError{Code: 500, Message: "etcdserver: request timed out"}
	f.refused("execute_change", execArgs(p), "EXECUTION_UNKNOWN")
	if got := f.tool("get_proposal", map[string]any{"proposal_id": p["id"]}); got["status"] != "UNKNOWN" || got["terminal"] != true {
		t.Fatalf("get_proposal %v", got)
	}
	// The block holds until reconciliation: a new proposal can be made and
	// approved, but not executed.
	next := f.tool("propose_change", scale("web", "4"))
	f.approve(next)
	f.refused("execute_change", execArgs(next), "TARGET_BLOCKED")
	f.h.VerifyOnce(ctx, t.Logf)
	if got := f.tool("get_proposal", map[string]any{"proposal_id": p["id"]}); got["status"] != "UNKNOWN" {
		t.Fatal("an UNKNOWN operation was verified")
	}
	if f.c.writes != 1 {
		t.Fatalf("%d writes", f.c.writes)
	}
}

func TestRefusedByTheAPIServer(t *testing.T) {
	f := newFx(t)
	p := f.tool("propose_change", scale("web", "3"))
	f.approve(p)
	f.c.fail = &engine.APIError{Code: 403, Message: "forbidden"}
	f.refused("execute_change", execArgs(p), "EXECUTION_REFUSED")
	if got := f.tool("get_proposal", map[string]any{"proposal_id": p["id"]}); got["status"] != "REFUSED" {
		t.Fatalf("get_proposal %v", got)
	}
}

func TestIngressBackend(t *testing.T) {
	f := newFx(t)
	f.c.put(ingress("healthy"))
	f.c.put(service("healthy"))
	f.c.put(service("healthy-alt"))
	p := f.tool("propose_change", map[string]any{"action": "set_ingress_backend", "namespace": "kagent-lab", "name": "lab-ingress", "value": "healthy-alt"})
	if p["change"].(map[string]any)["backend"] != "healthy-alt" || p["before"].(map[string]any)["value"] != "healthy" || execArgs(p)["value"] != "healthy-alt" {
		t.Fatalf("proposal %v", p)
	}
	f.approve(p)
	if out := f.tool("execute_change", execArgs(p)); out["proposal"].(map[string]any)["status"] != "APPLIED_NOT_VERIFIED" {
		t.Fatalf("execute %v", out)
	}
	f.h.VerifyOnce(ctx, t.Logf)
	if got := f.tool("get_proposal", map[string]any{"proposal_id": p["id"]}); got["status"] != "VERIFIED" {
		t.Fatalf("get_proposal %v", got)
	}
}

func TestImageAndRestoreShapes(t *testing.T) {
	f := newFx(t)
	p := f.tool("propose_change", map[string]any{"action": "set_deployment_image", "namespace": "kagent-lab", "name": "web", "value": "app=docker.io/library/nginx:1.28"})
	b := p["before"].(map[string]any)
	if p["change"].(map[string]any)["parameter"] != "app=docker.io/library/nginx:1.28" || b["value"] != "docker.io/library/nginx:1.27" ||
		b["write_value"] != "docker.io/library/nginx:1.28" || !strings.HasSuffix(b["write_path"].(string), "/image") {
		t.Fatalf("image proposal %v", p)
	}
	if execArgs(p)["value"] != "app=docker.io/library/nginx:1.28" {
		t.Fatalf("execute_arguments %v", execArgs(p))
	}
}

func TestDiagnose(t *testing.T) {
	f := newFx(t)
	_, out := post(t, f.mcp.URL+"/diagnose", diagnoseKey, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	tools := out["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 1 || tools[0].(map[string]any)["name"] != "inspect_deployment" {
		t.Fatalf("diagnose tools %v", tools)
	}
	if v, isErr := f.call("/diagnose", diagnoseKey, "propose_change", scale("web", "3")); !isErr || v["error"] != "SCOPE_DENIED: diagnostic client is read-only" {
		t.Fatalf("diagnose propose: %v", v)
	}
	if v, isErr := f.call("/diagnose", diagnoseKey, "inspect_deployment", map[string]any{"name": "web"}); isErr || v["deployment"] != "web" {
		t.Fatalf("inspect: %v", v)
	}
	if v, isErr := f.call("/mcp", clientKey, "inspect_deployment", map[string]any{"name": "web"}); isErr || v["deployment"] != "web" {
		t.Fatalf("inspect on /mcp: %v", v)
	}
	if code, _ := post(t, f.mcp.URL+"/diagnose", clientKey, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}); code != 401 {
		t.Fatalf("client key on /diagnose: %d", code)
	}
	// The remote diagnoser carries the sidecar's answer and errors unchanged.
	sidecar := httptest.NewServer(MCP(diagnoseKey, func() []any { return []any{InspectDeploymentTool()} },
		func(_ context.Context, name string, args json.RawMessage) (any, error) {
			var in struct{ Name string }
			_ = json.Unmarshal(args, &in)
			if in.Name == "missing" {
				return nil, errString("deployment missing not found")
			}
			return map[string]any{"name": in.Name, "event_reasons": []string{"BackOff"}}, nil
		}, ""))
	defer sidecar.Close()
	d := NewRemoteDiagnoser(sidecar.URL, diagnoseKey)
	got, err := d.Inspect(ctx, "web")
	if err != nil || !strings.Contains(string(got), `"event_reasons":["BackOff"]`) {
		t.Fatalf("remote inspect: %s %v", got, err)
	}
	if _, err := d.Inspect(ctx, "missing"); err == nil || err.Error() != "deployment missing not found" {
		t.Fatalf("remote error: %v", err)
	}
	if _, err := NewRemoteDiagnoser(sidecar.URL, clientKey).Inspect(ctx, "web"); err == nil {
		t.Fatal("wrong sidecar key accepted")
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestStateIsOldShape(t *testing.T) {
	f := newFx(t)
	p := f.tool("propose_change", scale("web", "3"))
	f.approve(p)
	req, _ := http.NewRequest(http.MethodGet, f.admin.URL+"/state", nil)
	req.Header.Set("Authorization", "Bearer "+operatorKey)
	res, err := http.DefaultClient.Do(req)
	f.must(err)
	defer res.Body.Close()
	var raw map[string]json.RawMessage
	f.must(json.NewDecoder(res.Body).Decode(&raw))
	var keys []string
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if strings.Join(keys, ",") != "cluster_uid,engine,events,grants,proposals,schema,verifications" {
		t.Fatalf("keys %v", keys)
	}
	var props map[string]map[string]any
	f.must(json.Unmarshal(raw["proposals"], &props))
	var pk []string
	for k := range props[p["id"].(string)] {
		pk = append(pk, k)
	}
	sort.Strings(pk)
	if strings.Join(pk, ",") != "before,change,client,cluster_uid,created_at,digest,expires_at,id,patch,risk,status" {
		t.Fatalf("proposal keys %v", pk)
	}
}

// Lab: boundary_drills "expired-approval": a shorter TTL asked by the
// operator is honored; it can never extend the policy's 120 s.
func TestOperatorTTLShortensAuthority(t *testing.T) {
	f := newFx(t)
	p := f.tool("propose_change", scale("web", "3"))
	code, out := f.decide(map[string]any{"proposal_id": p["id"], "digest": p["digest"], "mode": "one-time", "decision": "approve", "ttl_seconds": 1})
	if code != 200 {
		t.Fatalf("approve: %d %v", code, out)
	}
	g := out["approval"].(map[string]any)
	issued, _ := time.Parse(time.RFC3339Nano, g["issued_at"].(string))
	expires, _ := time.Parse(time.RFC3339Nano, g["expires_at"].(string))
	if d := expires.Sub(issued); d <= 0 || d > 1100*time.Millisecond {
		t.Fatalf("authorization lasts %s", d)
	}
	time.Sleep(1100 * time.Millisecond)
	f.refused("execute_change", execArgs(p), "APPROVAL_INVALID_EXPIRED_REVOKED_OR_CONSUMED")
	if f.c.writes != 0 {
		t.Fatal("an expired approval wrote")
	}
	q := f.tool("propose_change", scale("web", "4"))
	code, out = f.decide(map[string]any{"proposal_id": q["id"], "digest": q["digest"], "mode": "one-time", "decision": "approve", "ttl_seconds": 120})
	g = out["approval"].(map[string]any)
	issued, _ = time.Parse(time.RFC3339Nano, g["issued_at"].(string))
	expires, _ = time.Parse(time.RFC3339Nano, g["expires_at"].(string))
	if d := expires.Sub(issued); code != 200 || d < 119*time.Second || d > 121*time.Second {
		t.Fatalf("policy TTL: %d %v", code, out)
	}
}

// The ad hoc observation reports the live target in the proposal's
// before-state shape, so the console's before/after comparison holds.
func TestObserverMatchesBefore(t *testing.T) {
	f := newFx(t)
	f.c.put(ingress("healthy"))
	o := &Observer{Live: f.c, Identity: witnessIdentity}
	srv := httptest.NewServer(o.Handler(operatorKey))
	defer srv.Close()
	p := f.tool("propose_change", scale("web", "3"))
	change := p["change"]
	code, obs := post(t, srv.URL+"/observe", operatorKey, change)
	if code != 200 || obs["schema"] != ObservationSchema || obs["identity"] != witnessIdentity {
		t.Fatalf("observe: %d %v", code, obs)
	}
	observed, before := obs["observed"].(map[string]any), p["before"].(map[string]any)
	for _, k := range []string{"uid", "generation", "spec_digest", "value", "resource_version"} {
		if observed[k] != before[k] {
			t.Errorf("%s: observed %v, before %v", k, observed[k], before[k])
		}
	}
	if len(before["spec_digest"].(string)) != 64 {
		t.Fatalf("spec digest %v", before["spec_digest"])
	}
	f.approve(p)
	f.tool("execute_change", execArgs(p))
	_, after := post(t, srv.URL+"/observe", operatorKey, change)
	a := after["observed"].(map[string]any)
	if a["value"] != float64(3) || a["spec_digest"] == before["spec_digest"] || a["generation"] != before["generation"].(float64)+1 {
		t.Fatalf("after %v", a)
	}
	ing := map[string]any{"action": "set_ingress_backend", "namespace": "kagent-lab", "name": "lab-ingress", "backend": "healthy-alt"}
	if _, out := post(t, srv.URL+"/observe", operatorKey, ing); out["observed"].(map[string]any)["value"] != "healthy" {
		t.Fatalf("ingress %v", out)
	}
	for name, body := range map[string]any{
		"foreign namespace": map[string]any{"action": "set_deployment_replicas", "namespace": "default", "name": "web"},
		"foreign ingress":   map[string]any{"action": "set_ingress_backend", "namespace": "kagent-lab", "name": "other"},
		"missing":           map[string]any{"action": "set_deployment_replicas", "namespace": "kagent-lab", "name": "nothing"},
		"unknown action":    map[string]any{"action": "delete", "namespace": "kagent-lab", "name": "web"},
	} {
		code, out := post(t, srv.URL+"/observe", operatorKey, body)
		msg, _ := out["error"].(string)
		if code != 409 || (strings.HasPrefix(name, "foreign") && !strings.HasPrefix(msg, "SCOPE_DENIED")) {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	if code, _ := post(t, srv.URL+"/observe", clientKey, change); code != 401 {
		t.Fatal("client key observed")
	}
	if code, _ := post(t, srv.URL+"/observe", operatorKey, map[string]any{"action": "x", "extra": 1}); code != 400 {
		t.Fatal("unknown field accepted")
	}
}

type typedLive struct{ obj engine.Object }

func (l typedLive) Get(context.Context, string, string, string) (engine.Object, error) {
	return l.obj, nil
}
func (l typedLive) List(context.Context, string, string, map[string]string) ([]engine.Object, error) {
	return nil, nil
}

// Lab: the real reader decodes numbers as int64, not float64.
func TestObserverReadsTypedNumbers(t *testing.T) {
	o := &Observer{Live: typedLive{engine.Object{
		"metadata": map[string]any{"uid": "u", "resourceVersion": "7", "generation": int64(9)},
		"spec":     map[string]any{"replicas": int64(1)},
	}}}
	obs, err := o.Observe(context.Background(), Change{Action: scaleAction, Namespace: labNamespace, Name: "healthy"})
	if err != nil || obs.Observed.Generation != 9 || obs.Observed.Value != 1 {
		t.Fatalf("%v %+v", err, obs.Observed)
	}
}
