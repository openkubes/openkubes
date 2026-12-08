package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeAPI struct {
	writes   int
	before   Snapshot
	err      error
	afterGet func()
}

func (f *fakeAPI) Get(context.Context, Change) (Snapshot, error) {
	if f.afterGet != nil {
		f.afterGet()
	}
	return f.before, nil
}
func (f *fakeAPI) Patch(context.Context, Change, []map[string]any) error { f.writes++; return f.err }
func testEngine(t *testing.T) (*Engine, *fakeAPI) {
	t.Helper()
	f := &fakeAPI{before: Snapshot{UID: "test-uid", Version: "12", Generation: 1, Value: "healthy", SpecDigest: "before-spec"}}
	e, err := newEngine(filepath.Join(t.TempDir(), "ledger.json"), "test-cluster", "test-executor", f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e, f
}
func proposal(t *testing.T, e *Engine) *Proposal {
	t.Helper()
	p, err := e.propose(context.Background(), "hitl-agent", Change{Action: "set_ingress_backend", Namespace: namespace, Name: "lab-ingress", Backend: "healthy-alt"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func approved(t *testing.T, e *Engine, p *Proposal) *Grant {
	t.Helper()
	g, err := e.decision(p.ID, p.Digest, "test-human", "one-time", "approve", "", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestApprovedExactlyOnce(t *testing.T) {
	e, f := testEngine(t)
	p := proposal(t, e)
	approved(t, e, p)
	if _, err := e.execute(context.Background(), "hitl-agent", p.ID, p.Digest); err != nil {
		t.Fatal(err)
	}
	if _, err := e.execute(context.Background(), "hitl-agent", p.ID, p.Digest); err == nil {
		t.Fatal("approval replay succeeded")
	}
	if f.writes != 1 {
		t.Fatalf("writes=%d", f.writes)
	}
}
func TestDigestMismatch(t *testing.T) {
	e, f := testEngine(t)
	p := proposal(t, e)
	approved(t, e, p)
	if _, err := e.execute(context.Background(), "hitl-agent", p.ID, "tampered"); err == nil {
		t.Fatal("tampered digest executed")
	}
	if f.writes != 0 {
		t.Fatal("API mutated")
	}
}

func TestApprovalExpiryWhilePreparingSubmission(t *testing.T) {
	for _, phase := range []string{"live-read", "durable-reservation"} {
		t.Run(phase, func(t *testing.T) {
			e, f := testEngine(t)
			now := time.Now().UTC()
			e.clock = func() time.Time { return now }
			p := proposal(t, e)
			g := approved(t, e, p)
			if phase == "live-read" {
				f.afterGet = func() { now = g.Expires.Add(time.Nanosecond) }
			} else {
				e.write = func(path string, data []byte) error {
					err := atomicWrite(path, data)
					now = g.Expires.Add(time.Nanosecond)
					return err
				}
			}
			if _, err := e.execute(context.Background(), "hitl-agent", p.ID, p.Digest); err == nil {
				t.Fatal("approval expired during preparation but API mutation succeeded")
			}
			if f.writes != 0 {
				t.Fatal("expired authority reached the Kubernetes API")
			}
			if phase == "durable-reservation" && (!e.state.Grants[g.ID].Consumed || e.state.Proposals[p.ID].Status != "EXPIRED_BEFORE_SUBMIT") {
				t.Fatal("expired reservation was not retained as a final non-submission")
			}
		})
	}
}
func TestMissingExpiredRevokedAndRejected(t *testing.T) {
	for _, which := range []string{"missing", "expired", "revoked", "rejected", "foreign-client", "stale-version", "changed-uid", "changed-spec"} {
		t.Run(which, func(t *testing.T) {
			e, f := testEngine(t)
			p := proposal(t, e)
			client := "hitl-agent"
			if which == "rejected" {
				_, err := e.decision(p.ID, p.Digest, "test-human", "one-time", "reject", "preserve current traffic", time.Minute)
				if err != nil {
					t.Fatal(err)
				}
			} else if which != "missing" {
				g := approved(t, e, p)
				switch which {
				case "expired":
					e.clock = func() time.Time { return g.Expires.Add(time.Second) }
				case "revoked":
					if err := e.revoke(g.ID, "test-human"); err != nil {
						t.Fatal(err)
					}
				case "foreign-client":
					client = "foreign-agent"
				case "stale-version":
					f.before.Version = "13"
				case "changed-uid":
					f.before.UID = "replacement"
				case "changed-spec":
					f.before.SpecDigest = "different"
				}
			}
			if _, err := e.execute(context.Background(), client, p.ID, p.Digest); err == nil {
				t.Fatal("unauthorized action succeeded")
			}
			if f.writes != 0 {
				t.Fatal("API mutated")
			}
		})
	}
}
func TestScopeAndUnapprovedMutationKinds(t *testing.T) {
	replicas := maxLabReplicas + 1
	oneReplica := 1
	for _, c := range []Change{
		{Action: "set_ingress_backend", Namespace: "default", Name: "lab-ingress", Backend: "healthy-alt"},
		{Action: "set_ingress_backend", Namespace: namespace, Name: "foreign", Backend: "healthy-alt"},
		{Action: "set_ingress_backend", Namespace: namespace, Name: "lab-ingress", Backend: "external"},
		{Action: "set_deployment_replicas", Namespace: namespace, Name: "healthy", Replicas: &replicas},
		{Action: "set_deployment_replicas", Namespace: namespace, Name: "path/escape", Replicas: &oneReplica},
		{Action: "set_deployment_replicas", Namespace: "default", Name: "healthy", Replicas: &oneReplica},
		{Action: "patch_deployment", Namespace: namespace, Name: "healthy"},
		{Action: "delete_pod", Namespace: namespace, Name: "healthy"},
	} {
		e, f := testEngine(t)
		if _, err := e.propose(context.Background(), "hitl-agent", c); err == nil {
			t.Fatalf("scope accepted: %+v", c)
		}
		if f.writes != 0 {
			t.Fatal("API mutated")
		}
	}
}
func TestStandingGrantCannotAuthorizeCriticalAction(t *testing.T) {
	e, f := testEngine(t)
	p := proposal(t, e)
	if _, err := e.decision(p.ID, p.Digest, "test-human", "standing", "approve", "", time.Minute); err == nil {
		t.Fatal("standing grant accepted")
	}
	if f.writes != 0 {
		t.Fatal("API mutated")
	}
}
func TestPersistenceFailureStopsSubmission(t *testing.T) {
	e, f := testEngine(t)
	p := proposal(t, e)
	approved(t, e, p)
	e.write = func(string, []byte) error { return errors.New("simulated fsync failure") }
	if _, err := e.execute(context.Background(), "hitl-agent", p.ID, p.Digest); err == nil {
		t.Fatal("persistence failure ignored")
	}
	if f.writes != 0 {
		t.Fatal("API called before durable reservation")
	}
	e.write = atomicWrite
	if _, err := e.execute(context.Background(), "hitl-agent", p.ID, p.Digest); err == nil {
		t.Fatal("poisoned executor resumed")
	}
}
func TestUnknownOutcomeNeverReplayedAfterRestart(t *testing.T) {
	e, f := testEngine(t)
	p := proposal(t, e)
	approved(t, e, p)
	f.err = errors.New("request outcome unknown")
	_, _ = e.execute(context.Background(), "hitl-agent", p.ID, p.Digest)
	file := e.file
	e.Close()
	next, err := newEngine(file, "test-cluster", "test-executor", f)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	f.err = nil
	if _, err = next.execute(context.Background(), "hitl-agent", p.ID, p.Digest); err == nil {
		t.Fatal("ambiguous mutation retried")
	}
	if f.writes != 1 {
		t.Fatalf("writes=%d", f.writes)
	}
}
func TestConcurrentReplay(t *testing.T) {
	e, f := testEngine(t)
	p := proposal(t, e)
	approved(t, e, p)
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = e.execute(context.Background(), "hitl-agent", p.ID, p.Digest) }()
	}
	wg.Wait()
	if f.writes != 1 {
		t.Fatalf("writes=%d", f.writes)
	}
}
func TestSecondProcessAndForeignClusterRefused(t *testing.T) {
	e, f := testEngine(t)
	if x, err := newEngine(e.file, "test-cluster", "other", f); err == nil {
		x.Close()
		t.Fatal("second writer accepted")
	}
	file := e.file
	e.Close()
	if x, err := newEngine(file, "other-cluster", "other", f); err == nil {
		x.Close()
		t.Fatal("foreign cluster ledger accepted")
	}
}
func TestCorruptLedgerRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	if err := os.WriteFile(path, []byte("not-json"), 0600); err != nil {
		t.Fatal(err)
	}
	if x, err := newEngine(path, "test-cluster", "executor", &fakeAPI{}); err == nil {
		x.Close()
		t.Fatal("corrupt ledger accepted")
	}
}
func TestStrictInputRejectsExtraMutationFields(t *testing.T) {
	var c Change
	if err := decodeStrict(strings.NewReader(`{"action":"set_ingress_backend","namespace":"kagent-lab","name":"lab-ingress","backend":"healthy-alt","patch":{"serviceAccountName":"admin"}}`), &c); err == nil {
		t.Fatal("arbitrary patch input accepted")
	}
}
func TestCallerAuthenticationAndAdminSeparation(t *testing.T) {
	e, f := testEngine(t)
	key := strings.Repeat("a", 64)
	admin := strings.Repeat("b", 64)
	for _, auth := range []string{"", "Bearer wrong", "Bearer " + admin} {
		r := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		r.Header.Set("Authorization", auth)
		w := httptest.NewRecorder()
		e.mcp(key).ServeHTTP(w, r)
		if w.Code != 401 {
			t.Fatal("unauthorized MCP accepted")
		}
	}
	r := httptest.NewRequest("GET", "/state", nil)
	r.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	e.admin(admin).ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("model credential reached operator authority")
	}
	if f.writes != 0 {
		t.Fatal("API mutated")
	}
}
func TestDisplayedChangeTamperingDenied(t *testing.T) {
	e, f := testEngine(t)
	p := proposal(t, e)
	approved(t, e, p)
	args, _ := json.Marshal(ExecuteArguments{p.ID, p.Digest, ToolChange{p.Change.Action, p.Change.Namespace, p.Change.Name, "healthy"}})
	r := httptest.NewRequest("POST", "/mcp", nil)
	if _, err := e.call(r, "execute_change", args); err == nil {
		t.Fatal("altered displayed change accepted")
	}
	if f.writes != 0 {
		t.Fatal("API mutated")
	}
}
func TestRuntimeProxyBlocksManagementAndPathEvasion(t *testing.T) {
	for _, path := range []string{"/api/agents", "/api/modelconfigs", "/api/toolservers", "/api/a2a/kagent/other", "/api/sessions/../agents", "/api/sessions%2f..%2fagents", "/api/sessions//agents"} {
		r := httptest.NewRequest("POST", path, bytes.NewReader([]byte(`{}`)))
		if runtimeAllowed(r) {
			t.Fatalf("management route accepted: %s", path)
		}
	}
	for _, v := range []struct{ method, path string }{{"POST", "/api/sessions"}, {"GET", "/api/sessions/test-id"}, {"POST", "/api/sessions/test-id/events"}, {"POST", "/api/tasks"}, {"GET", "/api/tasks/test-id"}} {
		r := httptest.NewRequest(v.method, v.path, nil)
		if !runtimeAllowed(r) {
			t.Fatalf("runtime route blocked: %s", v.path)
		}
	}
	if runtimeAllowed(httptest.NewRequest(http.MethodDelete, "/api/sessions/test-id", nil)) {
		t.Fatal("unneeded destructive session method accepted")
	}
}
