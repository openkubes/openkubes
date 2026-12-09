package engine

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

// Lab: TestApprovedExactlyOnce, TestTypedPrimitive... (core_test.go).
func TestScaleApprovedExecutesExactlyOnceAndVerifies(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	if p.Tier != "HITL_REQUIRED" || p.Target.UID != "uid-deployment-web" {
		t.Fatalf("proposal %+v", p)
	}
	a := f.approve(p, "alice")
	op, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	f.must(err)
	if op.Status != store.StatusAppliedUnverified || op.TransitionID != "ok-tx-"+p.ID {
		t.Fatalf("operation %+v", op)
	}
	w := f.writes()
	if len(w) != 1 || w[0].Verb != "patch" || w[0].Kind != "Deployment" || w[0].Name != "web" {
		t.Fatalf("writes %+v", w)
	}
	// Exactly: uid and resourceVersion preconditions, the one field, the annotation.
	ops := w[0].Patch
	if len(ops) != 4 || ops[0].Op != "test" || ops[0].Path != "/metadata/uid" || ops[1].Op != "test" || ops[1].Path != "/metadata/resourceVersion" ||
		ops[2].Op != "replace" || ops[2].Path != "/spec/replicas" || ops[3].Path != "/metadata/annotations/ops.openkubes.io~1transition-id" ||
		ops[3].Value != op.TransitionID {
		t.Fatalf("patch %+v", ops)
	}
	// Replay of the same authority is refused and never reaches the API.
	_, err = f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	if Code(err) == "" {
		t.Fatal("replay was not refused")
	}
	if len(f.writes()) != 1 {
		t.Fatal("replay reached the API")
	}
	status, err := f.hitl.Verify(ctx, op.ID)
	f.must(err)
	if status != store.StatusVerified {
		t.Fatalf("verify: %s", status)
	}
	// The block is cleared: the next change of the target may proceed.
	p2 := f.propose(policy.ScaleDeployment, "web", `{"replicas":2}`)
	a2 := f.approve(p2, "alice")
	op2, err := f.hitl.ExecuteAuthorized(ctx, p2.ID, a2.ID)
	f.must(err)
	if op2.Status != store.StatusAppliedUnverified {
		t.Fatalf("second operation %+v", op2)
	}
	f.must(f.st.VerifyChain(ctx, 0))
}

func TestProposalRefusals(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	f.scaleable("auto", 2)
	f.c.put(Object{"kind": "HorizontalPodAutoscaler", "metadata": map[string]any{"name": "auto", "namespace": ns},
		"spec": map[string]any{"scaleTargetRef": map[string]any{"kind": "Deployment", "name": "auto"}}})
	f.c.put(func() Object {
		d := deployment("flux", 2, "docker.io/library/nginx:1.27")
		obj(d, "metadata", "labels")["kustomize.toolkit.fluxcd.io/name"] = "apps"
		return d
	}())
	cases := []struct {
		action policy.Action
		ns     string
		name   string
		params string
		origin string
		code   string
	}{
		{policy.ScaleDeployment, ns, "web", `{"replicas":3,"image":"evil"}`, "agent", CodeBadParameters},
		{policy.ScaleDeployment, ns, "web", `{"replicas":3,"replicas":4}`, "agent", CodeBadParameters},
		{policy.ScaleDeployment, ns, "web", `{}`, "agent", CodeBadParameters},
		{policy.ScaleDeployment, ns, "web", `{"replicas":3.5}`, "agent", CodeBadParameters},
		{policy.ScaleDeployment, ns, "web", `{"replicas":11}`, "agent", "PARAMETER_DENIED"},
		{policy.ScaleDeployment, ns, "web", `{"replicas":0}`, "agent", "PARAMETER_DENIED"},
		{policy.ScaleDeployment, ns, "web", `{"replicas":2}`, "agent", CodeNoChange},
		{policy.ScaleDeployment, ns, "missing", `{"replicas":2}`, "agent", CodeTargetMissing},
		{policy.ScaleDeployment, "kube-system", "web", `{"replicas":3}`, "agent", CodeTargetMissing},
		{policy.ScaleDeployment, ns, "auto", `{"replicas":3}`, "agent", "AUTOSCALER_OWNS_TARGET"},
		{policy.ScaleDeployment, ns, "flux", `{"replicas":3}`, "agent", policy.ReasonGitOpsManaged},
		{policy.ProposeGitPR, ns, "web", `{}`, "agent", CodeNoPlugin},
		{"delete_namespace", ns, "web", `{}`, "agent", CodeNoPlugin},
		{policy.ScaleDeployment, ns, "web", `{"replicas":3}`, "detector", store.CodeBadRequest},
		{policy.SetIngressBackend, ns, "web", `{"backend":"healthy"}`, "agent", CodeTargetMissing},
	}
	for _, c := range cases {
		_, err := f.hitl.Propose(ctx, Request{Action: c.action, Namespace: c.ns, Name: c.name, Parameters: c.params, Origin: c.origin, Proposer: agent()})
		if Code(err) != c.code {
			t.Errorf("%s %s/%s %s: got %q (%v), want %s", c.action, c.ns, c.name, c.params, Code(err), err, c.code)
		}
	}
	// Labels come from live state: a namespace outside the policy is refused by policy
	// before any read result could matter.
	f.c.put(func() Object {
		d := deployment("web", 2, "x")
		obj(d, "metadata")["namespace"] = "kube-system"
		return d
	}())
	_, err := f.hitl.Propose(ctx, Request{Action: policy.ScaleDeployment, Namespace: "kube-system", Name: "web", Parameters: `{"replicas":3}`, Origin: "agent", Proposer: agent()})
	wantCode(t, err, policy.ReasonNamespaceNotAllowed)
	if len(f.writes()) != 0 {
		t.Fatal("a refused proposal wrote to the cluster")
	}
}

// Lab: TestDigestMismatch.
func TestDecisionBindsDigests(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	err := f.hitl.Decide(ctx, store.Decision{ID: store.NewID(), SubjectType: "proposal", SubjectID: p.ID, SubjectDigest: strings.Repeat("0", 64),
		ReviewDigest: p.ReviewDigest, Verdict: "approve", Actor: human("alice")})
	wantCode(t, err, store.CodeDigestMismatch)
	_, err = f.hitl.Authorize(ctx, p.ID)
	wantCode(t, err, store.CodeApprovalsMissing)
	// An agent principal can never decide.
	err = f.hitl.Decide(ctx, store.Decision{ID: store.NewID(), SubjectType: "proposal", SubjectID: p.ID, SubjectDigest: p.Digest,
		ReviewDigest: p.ReviewDigest, Verdict: "approve", Actor: agent()})
	if Code(err) == "" {
		t.Fatal("a service principal approved a proposal")
	}
}

// The review artifact a human approves names the exact request and both values.
func TestReviewArtifactCoversRequest(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	for _, want := range []string{`"before":2`, `"after":3`, `"request":{`, `"rollback":`, `"expires_at":"` + p.ExpiresAt, `"/spec/replicas"`} {
		if !strings.Contains(p.ReviewArtifact, want) {
			t.Errorf("review artifact lacks %s: %s", want, p.ReviewArtifact)
		}
	}
	stored, err := f.st.Proposal(ctx, p.ID)
	f.must(err)
	if stored.Digest != p.Digest || stored.ReviewDigest != p.ReviewDigest {
		t.Fatal("stored proposal differs")
	}
}

// Lab: live state changes after approval → no submission, authority kept.
func TestStateChangeAfterApprovalRefusesWithoutConsuming(t *testing.T) {
	for name, change := range map[string]func(*fx){
		"replicas": func(f *fx) { f.c.edit("Deployment", "web", func(o Object) { obj(o, "spec")["replicas"] = float64(4) }) },
		"version":  func(f *fx) { f.c.edit("Deployment", "web", func(Object) {}) },
		"recreated": func(f *fx) {
			f.c.remove("Deployment", "web")
			f.c.put(func() Object { d := deployment("web", 2, "x"); obj(d, "metadata")["uid"] = "uid-new"; return d }())
		},
		"gitops": func(f *fx) {
			f.c.edit("Deployment", "web", func(o Object) { obj(o, "metadata", "labels")["argocd.argoproj.io/instance"] = "apps" })
		},
		"autoscaled": func(f *fx) {
			f.c.put(Object{"kind": "HorizontalPodAutoscaler", "metadata": map[string]any{"name": "web", "namespace": ns},
				"spec": map[string]any{"scaleTargetRef": map[string]any{"kind": "Deployment", "name": "web"}}})
		},
		"deleted": func(f *fx) { f.c.remove("Deployment", "web") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFx(t)
			f.scaleable("web", 2)
			p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
			a := f.approve(p, "alice")
			change(f)
			_, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
			if Code(err) == "" {
				t.Fatalf("executed despite %s", name)
			}
			if len(f.writes()) != 0 {
				t.Fatal("refused execution reached the API")
			}
			got, err := f.st.Authorization(ctx, a.ID)
			f.must(err)
			if got.Status != "ISSUED" {
				t.Fatalf("authorization %s after a refused revalidation", got.Status)
			}
			if f.events("REVALIDATION_REFUSED") != 1 {
				t.Fatal("refusal not recorded")
			}
		})
	}
}

// Lab: TestApprovalExpiryWhilePreparingSubmission.
func TestApprovalExpiryWhilePreparingSubmission(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	a := f.approve(p, "alice")
	f.c.onRead = func(string, string) { f.clk.Advance(60 * time.Second) } // a slow read identity
	_, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	wantCode(t, err, store.CodeAuthorizationExpiry)
	if len(f.writes()) != 0 {
		t.Fatal("expired authority reached the API")
	}
}

// claimHook decorates a store to run a function right after a successful claim.
type claimHook struct {
	store.Store
	after  func()
	claim  error
	result error
}

func (h *claimHook) Claim(ctx context.Context, r store.ClaimRequest) (store.Operation, error) {
	if h.claim != nil {
		return store.Operation{}, h.claim
	}
	op, err := h.Store.Claim(ctx, r)
	if err == nil && h.after != nil {
		h.after()
	}
	return op, err
}

func (h *claimHook) RecordResult(ctx context.Context, id string, r store.Result) error {
	if h.result != nil {
		return h.result
	}
	return h.Store.RecordResult(ctx, id, r)
}

// Expiry between claim and submit: NOT_SUBMITTED, authority stays consumed.
func TestExpiryBetweenClaimAndSubmit(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	a := f.approve(p, "alice")
	f.open(func(s store.Store) store.Store {
		return &claimHook{Store: s, after: func() { f.clk.Advance(3 * time.Minute) }}
	})
	op, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	f.must(err)
	if op.Status != store.StatusNotSubmitted || op.SubmittedAt != "" || len(f.writes()) != 0 {
		t.Fatalf("operation %+v, writes %d", op, len(f.writes()))
	}
	got, _ := f.st.Authorization(ctx, a.ID)
	if got.Status != "CONSUMED" {
		t.Fatalf("authorization %s; consumed authority is never restored", got.Status)
	}
	if blocks, _ := f.st.OpenBlocks(ctx); len(blocks) != 0 {
		t.Fatal("NOT_SUBMITTED left the target blocked")
	}
}

// Lab: TestMissingExpiredRevokedAndRejected.
func TestMissingExpiredRevokedAndRejectedAuthority(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	_, err := f.hitl.ExecuteAuthorized(ctx, p.ID, store.NewID())
	wantCode(t, err, store.CodeProposalState) // not approved: no authority exists

	a := f.approve(p, "alice")
	_, err = f.hitl.ExecuteAuthorized(ctx, p.ID, store.NewID())
	if Code(err) == "" {
		t.Fatal("an unknown authorization executed")
	}
	f.must(f.st.RevokeAuthorization(ctx, a.ID, human("carol")))
	_, err = f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	wantCode(t, err, store.CodeAuthorizationState)

	p2 := f.propose(policy.ScaleDeployment, "web", `{"replicas":4}`)
	f.must(f.hitl.Decide(ctx, store.Decision{ID: store.NewID(), SubjectType: "proposal", SubjectID: p2.ID, SubjectDigest: p2.Digest,
		ReviewDigest: p2.ReviewDigest, Verdict: "reject", Reason: "too many replicas", Actor: human("alice")}))
	_, err = f.hitl.Authorize(ctx, p2.ID)
	if Code(err) == "" {
		t.Fatal("a rejected proposal was authorized")
	}

	p3 := f.propose(policy.ScaleDeployment, "web", `{"replicas":5}`)
	a3 := f.approve(p3, "alice")
	f.clk.Advance(121 * time.Second) // policy: oneTime.ttlSeconds 120
	_, err = f.hitl.ExecuteAuthorized(ctx, p3.ID, a3.ID)
	wantCode(t, err, store.CodeAuthorizationExpiry)

	// Another proposal's authorization never executes this one.
	p4 := f.propose(policy.ScaleDeployment, "web", `{"replicas":6}`)
	f.approve(p4, "alice")
	p5 := f.propose(policy.ScaleDeployment, "web", `{"replicas":7}`)
	a5 := f.approve(p5, "alice")
	_, err = f.hitl.ExecuteAuthorized(ctx, p4.ID, a5.ID)
	wantCode(t, err, store.CodeAuthorityMismatch)
	if len(f.writes()) != 0 {
		t.Fatal("refused authority reached the API")
	}
}

// Lab: TestScopeAndUnapprovedMutationKinds, TestStandingGrantCannotAuthorizeCriticalAction.
func TestStandingGrantCannotAuthorizeCriticalAction(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	for _, a := range []policy.Action{policy.ScaleDeployment, policy.SetDeploymentImage, policy.SetIngressBackend} {
		_, err := f.hotl.RequestMandate(ctx, MandateRequest{Action: a, Namespace: ns, Name: "web", TTLSeconds: 600, MaxUses: 1, MinIntervalSeconds: 60,
			RequestedBy: human("alice")})
		wantCode(t, err, policy.ReasonMandateNotAllowed)
	}
	f.repairable("api", 3)
	for _, r := range []MandateRequest{
		{TTLSeconds: 3601, MaxUses: 1, MinIntervalSeconds: 60},
		{TTLSeconds: 600, MaxUses: 11, MinIntervalSeconds: 60},
		{TTLSeconds: 600, MaxUses: 1, MinIntervalSeconds: 59},
	} {
		r.Action, r.Namespace, r.Name, r.RequestedBy = policy.EvictUnhealthyPod, ns, "api", human("alice")
		_, err := f.hotl.RequestMandate(ctx, r)
		wantCode(t, err, policy.ReasonMandateLimits)
	}
	// A pending mandate (no human approval) cannot be activated.
	m, err := f.hotl.RequestMandate(ctx, MandateRequest{Action: policy.EvictUnhealthyPod, Namespace: ns, Name: "api", TTLSeconds: 600, MaxUses: 1,
		MinIntervalSeconds: 60, RequestedBy: human("alice")})
	f.must(err)
	_, err = f.hotl.ActivateMandate(ctx, m.ID)
	wantCode(t, err, store.CodeApprovalsMissing)
}

func TestClassify(t *testing.T) {
	sent := errors.New("read: connection reset by peer")
	for _, c := range []struct {
		err  error
		want store.Status
	}{
		{nil, store.StatusAppliedUnverified},
		{&NotSentError{Err: errors.New("dial tcp: connection refused")}, store.StatusNotSubmitted},
		{&APIError{Code: 400}, store.StatusRefused},
		{&APIError{Code: 409}, store.StatusRefused},
		{&APIError{Code: 422}, store.StatusRefused},
		{&APIError{Code: 429}, store.StatusRefused},
		{&APIError{Code: 499}, store.StatusRefused},
		{&APIError{Code: 500}, store.StatusUnknown},
		{&APIError{Code: 504}, store.StatusUnknown},
		{&APIError{Code: 302}, store.StatusUnknown},
		{&APIError{Code: 0}, store.StatusUnknown},
		{sent, store.StatusUnknown},
		{io.ErrUnexpectedEOF, store.StatusUnknown},
		{context.DeadlineExceeded, store.StatusUnknown},
		{context.Canceled, store.StatusUnknown},
	} {
		if got := Classify(c.err); got != c.want {
			t.Errorf("Classify(%v) = %s, want %s", c.err, got, c.want)
		}
	}
}

// Every outcome is recorded; only answered refusals clear the block.
func TestSubmitOutcomes(t *testing.T) {
	for _, c := range []struct {
		name    string
		err     error
		status  store.Status
		blocked bool
	}{
		{"conflict", &APIError{Code: 422, Message: "test failed"}, store.StatusRefused, false},
		{"not sent", &NotSentError{Err: errors.New("dial")}, store.StatusNotSubmitted, false},
		{"server error", &APIError{Code: 500}, store.StatusUnknown, true},
		{"reset", errors.New("connection reset"), store.StatusUnknown, true},
		{"applied", nil, store.StatusAppliedUnverified, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFx(t)
			f.scaleable("web", 2)
			f.c.answer = func(APICall) (bool, error) { return c.err == nil, c.err }
			p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
			a := f.approve(p, "alice")
			op, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
			f.must(err)
			if op.Status != c.status {
				t.Fatalf("status %s, want %s", op.Status, c.status)
			}
			blocks, _ := f.st.OpenBlocks(ctx)
			if (len(blocks) == 1) != c.blocked {
				t.Fatalf("blocks %+v", blocks)
			}
			got, _ := f.st.Authorization(ctx, a.ID)
			if got.Status != "CONSUMED" {
				t.Fatalf("authorization %s", got.Status)
			}
			// A blocked target refuses the next execution before any read.
			p2 := f.propose(policy.ScaleDeployment, "web", `{"replicas":4}`)
			a2 := f.approve(p2, "alice")
			_, err = f.hitl.ExecuteAuthorized(ctx, p2.ID, a2.ID)
			if c.blocked {
				wantCode(t, err, store.CodeTargetBlocked)
				if len(f.writes()) != 1 {
					t.Fatal("blocked target reached the API")
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Lab: TestPersistenceFailureStopsSubmission.
func TestPersistenceFailureStopsSubmission(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	a := f.approve(p, "alice")
	f.open(func(s store.Store) store.Store { return &claimHook{Store: s, claim: errors.New("disk I/O error")} })
	if _, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID); err == nil {
		t.Fatal("executed without a durable claim")
	}
	if len(f.writes()) != 0 {
		t.Fatal("submitted without a durable claim")
	}
}

// Lab: TestUnknownOutcomeNeverReplayedAfterRestart; a lost result is UNKNOWN.
func TestUnknownOutcomeNeverReplayedAfterRestart(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	a := f.approve(p, "alice")
	f.open(func(s store.Store) store.Store { return &claimHook{Store: s, result: errors.New("disk full")} })
	op, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	if err == nil || op.ID == "" {
		t.Fatalf("lost result not reported: %+v %v", op, err)
	}
	recovered := f.restart()
	if len(recovered) != 1 || recovered[0].ID != op.ID || recovered[0].Status != store.StatusUnknown {
		t.Fatalf("recovered %+v", recovered)
	}
	_, err = f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	if Code(err) == "" {
		t.Fatal("UNKNOWN operation replayed after restart")
	}
	if len(f.writes()) != 1 {
		t.Fatalf("%d writes; an uncertain submission is never repeated", len(f.writes()))
	}
	if blocks, _ := f.st.OpenBlocks(ctx); len(blocks) != 1 {
		t.Fatal("UNKNOWN must keep the target blocked")
	}
}

// Lab: TestConcurrentReplay.
func TestConcurrentReplaySubmitsOnce(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	a := f.approve(p, "alice")
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 1 || len(f.writes()) != 1 {
		t.Fatalf("%d executions, %d writes", ok, len(f.writes()))
	}
}

func TestImageChange(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	for params, code := range map[string]string{
		`{"container":"app","image":"ghcr.io/evil/app:1"}`:            "PARAMETER_DENIED",
		`{"container":"sidecar","image":"docker.io/library/nginx:2"}`: "CONTAINER_NOT_FOUND",
		`{"container":"app","image":"docker.io/library/nginx:1.27"}`:  CodeNoChange,
		`{"container":"app"}`: "PARAMETER_DENIED",
	} {
		_, err := f.hitl.Propose(ctx, Request{Action: policy.SetDeploymentImage, Namespace: ns, Name: "web", Parameters: params, Origin: "agent", Proposer: agent()})
		if Code(err) != code {
			t.Errorf("%s: got %q (%v), want %s", params, Code(err), err, code)
		}
	}
	f.c.edit("Deployment", "web", func(o Object) {
		c := list(o, "spec", "template", "spec", "containers")[0].(map[string]any)
		obj(c, "securityContext")["privileged"] = true
	})
	_, err := f.hitl.Propose(ctx, Request{Action: policy.SetDeploymentImage, Namespace: ns, Name: "web",
		Parameters: `{"container":"app","image":"docker.io/library/nginx:1.28"}`, Origin: "agent", Proposer: agent()})
	wantCode(t, err, "UNSAFE_POD_TEMPLATE")

	f.scaleable("api", 2)
	p := f.propose(policy.SetDeploymentImage, "api", `{"container":"app","image":"docker.io/library/nginx:1.28"}`)
	a := f.approve(p, "alice")
	op, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	f.must(err)
	ops := f.writes()[0].Patch
	if ops[2].Op != "test" || ops[2].Path != "/spec/template/spec/containers/0/name" || ops[3].Path != "/spec/template/spec/containers/0/image" {
		t.Fatalf("patch %+v", ops)
	}
	status, err := f.hitl.Verify(ctx, op.ID)
	f.must(err)
	if status != store.StatusVerified {
		t.Fatalf("verify %s", status)
	}
}

func service(name string, selector map[string]any) Object {
	return Object{"kind": "Service", "metadata": map[string]any{"name": name, "namespace": ns},
		"spec": map[string]any{"type": "ClusterIP", "selector": selector}}
}

func ingress(backend string) Object {
	return Object{"kind": "Ingress", "metadata": map[string]any{"name": "lab-ingress", "namespace": ns},
		"spec": map[string]any{"rules": []any{map[string]any{"host": "lab.example.test", "http": map[string]any{"paths": []any{
			map[string]any{"path": "/", "pathType": "Prefix", "backend": map[string]any{"service": map[string]any{"name": backend,
				"port": map[string]any{"number": float64(80)}}}}}}}}}}
}

func TestIngressBackend(t *testing.T) {
	f := newFx(t)
	f.c.put(ingress("healthy"))
	f.c.put(service("healthy", map[string]any{"app": "healthy"}))
	f.c.put(service("healthy-alt", map[string]any{"app": "healthy"}))
	_, err := f.hitl.Propose(ctx, Request{Action: policy.SetIngressBackend, Namespace: ns, Name: "lab-ingress", Parameters: `{"backend":"admin"}`, Origin: "agent", Proposer: agent()})
	wantCode(t, err, "PARAMETER_DENIED")
	_, err = f.hitl.Propose(ctx, Request{Action: policy.SetIngressBackend, Namespace: ns, Name: "lab-ingress", Parameters: `{"backend":"healthy"}`, Origin: "agent", Proposer: agent()})
	wantCode(t, err, CodeNoChange)

	f.c.put(service("healthy-alt", map[string]any{"app": "admin"}))
	_, err = f.hitl.Propose(ctx, Request{Action: policy.SetIngressBackend, Namespace: ns, Name: "lab-ingress", Parameters: `{"backend":"healthy-alt"}`, Origin: "agent", Proposer: agent()})
	wantCode(t, err, "UNEXPECTED_SERVICE_SCOPE")
	f.c.put(service("healthy-alt", map[string]any{"app": "healthy"}))

	f.c.edit("Ingress", "lab-ingress", func(o Object) {
		r := list(o, "spec", "rules")[0].(map[string]any)
		r["host"] = "evil.example.test"
	})
	_, err = f.hitl.Propose(ctx, Request{Action: policy.SetIngressBackend, Namespace: ns, Name: "lab-ingress", Parameters: `{"backend":"healthy-alt"}`, Origin: "agent", Proposer: agent()})
	wantCode(t, err, "UNEXPECTED_INGRESS_HOST")
	f.c.put(ingress("healthy"))

	p := f.propose(policy.SetIngressBackend, "lab-ingress", `{"backend":"healthy-alt"}`)
	// A Service changing scope between proposal and execution is a state change.
	a := f.approve(p, "alice")
	f.c.edit("Service", "healthy-alt", func(Object) {})
	_, err = f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	wantCode(t, err, CodeStateChanged)

	p = f.propose(policy.SetIngressBackend, "lab-ingress", `{"backend":"healthy-alt"}`)
	a = f.approve(p, "alice")
	op, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	f.must(err)
	status, err := f.hitl.Verify(ctx, op.ID)
	f.must(err)
	if status != store.StatusVerified {
		t.Fatalf("verify %s", status)
	}
}

// Lab: TestReadbackRejectsSelfClaims — the writer's 2xx is never verification.
func TestVerificationNeedsIndependentEvidence(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	f.c.answer = func(APICall) (bool, error) { return false, nil } // acknowledged, not applied
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	a := f.approve(p, "alice")
	op, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	f.must(err)
	f.clk.Advance(time.Second)
	status, err := f.hitl.Verify(ctx, op.ID)
	f.must(err)
	if status != store.StatusAppliedUnverified {
		t.Fatalf("verified a change the witness did not see: %s", status)
	}
	if f.events("ATTESTED") != 1 {
		t.Fatal("NOT_SATISFIED observation not recorded")
	}
	// Someone else makes the same change: without this operation's transition
	// annotation it is not evidence for this operation.
	f.c.edit("Deployment", "web", func(o Object) { obj(o, "spec")["replicas"] = float64(3) })
	status, err = f.hitl.Verify(ctx, op.ID)
	f.must(err)
	if status != store.StatusAppliedUnverified {
		t.Fatalf("verified a change made by someone else: %s", status)
	}
	f.clk.Advance(91 * time.Second) // policy: witness.verifyTimeoutSeconds 90
	status, err = f.hitl.Verify(ctx, op.ID)
	f.must(err)
	if status != store.StatusUnverified {
		t.Fatalf("after the deadline: %s", status)
	}
	if blocks, _ := f.st.OpenBlocks(ctx); len(blocks) != 1 {
		t.Fatal("UNVERIFIED must keep the target blocked")
	}
	// Verification resumes from the ledger: nothing is pending any more.
	if pending, _ := f.hitl.Pending(ctx); len(pending) != 0 {
		t.Fatalf("pending %+v", pending)
	}
}

func TestWitnessObservationChecks(t *testing.T) {
	other := ed25519Key(7)
	for name, w := range map[string]func(*witness){
		"unknown key": func(w *witness) { w.key, w.keyID = other, "w9" },
		"forged":      func(w *witness) { w.key, w.keyID = other, "w1" },
		"before claim": func(w *witness) {
			w.tamper = func(o *Observation) { o.ObservedAt = store.Timestamp(w.clk.Now().Add(-1500 * time.Millisecond)) }
		},
		"stale": func(w *witness) {
			w.tamper = func(o *Observation) { o.ObservedAt = store.Timestamp(w.clk.Now().Add(-time.Hour)) }
		},
		"future": func(w *witness) {
			w.tamper = func(o *Observation) { o.ObservedAt = store.Timestamp(w.clk.Now().Add(time.Minute)) }
		},
		"other op":      func(w *witness) { w.tamper = func(o *Observation) { o.OperationID = store.NewID() } },
		"other cluster": func(w *witness) { w.tamper = func(o *Observation) { o.ClusterUID = "cluster-uid-2" } },
		"other target":  func(w *witness) { w.tamper = func(o *Observation) { o.Target.Name = "api" } },
		"identity": func(w *witness) {
			w.tamper = func(o *Observation) { o.Witness = "system:serviceaccount:kagent:ok-hitl-executor" }
		},
		"fewer objects": func(w *witness) { w.tamper = func(o *Observation) { o.Observed = nil } },
		"not canonical": func(w *witness) { w.raw = func(b []byte) []byte { return append([]byte(" "), b...) } },
		"unknown field": func(w *witness) {
			w.raw = func(b []byte) []byte { return append([]byte(`{"a":1,`), b[1:]...) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFx(t)
			f.scaleable("web", 2)
			p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
			a := f.approve(p, "alice")
			op, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
			f.must(err)
			f.clk.Advance(time.Second)
			w(f.w)
			status, err := f.hitl.Verify(ctx, op.ID)
			wantCode(t, err, CodeWitness)
			if status != store.StatusAppliedUnverified || f.events("WITNESS_REJECTED") != 1 {
				t.Fatalf("status %s", status)
			}
		})
	}
}

// A refusal by the ledger happens before any live read.
func TestRefusedAuthorityNeverReadsLiveState(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	a := f.approve(p, "alice")
	f.must(f.st.RevokeAuthorization(ctx, a.ID, human("carol")))
	reads := 0
	f.c.onRead = func(string, string) { reads++ }
	_, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	wantCode(t, err, store.CodeAuthorizationState)
	if reads != 0 {
		t.Fatalf("%d live reads for refused authority", reads)
	}
}

// The caller going away after the claim does not lose the outcome.
func TestOutcomeRecordedWhenCallerCancels(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	a := f.approve(p, "alice")
	cctx, cancel := context.WithCancel(ctx)
	f.c.answer = func(APICall) (bool, error) { cancel(); return false, context.Canceled }
	op, err := f.hitl.ExecuteAuthorized(cctx, p.ID, a.ID)
	f.must(err)
	if op.Status != store.StatusUnknown {
		t.Fatalf("operation %+v", op)
	}
}

func TestDeploymentStateRefusals(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	f.c.edit("Deployment", "web", func(o Object) { obj(o, "spec")["paused"] = true })
	_, err := f.hitl.Propose(ctx, Request{Action: policy.ScaleDeployment, Namespace: ns, Name: "web", Parameters: `{"replicas":3}`, Origin: "agent", Proposer: agent()})
	wantCode(t, err, "DEPLOYMENT_UNAVAILABLE")
	f.c.edit("Deployment", "web", func(o Object) {
		delete(obj(o, "spec"), "paused")
		obj(o, "spec", "selector")["matchExpressions"] = []any{}
	})
	_, err = f.hitl.Propose(ctx, Request{Action: policy.ScaleDeployment, Namespace: ns, Name: "web", Parameters: `{"replicas":3}`, Origin: "agent", Proposer: agent()})
	wantCode(t, err, "UNSUPPORTED_SELECTOR")
}

func TestIngressOutsideRuleIsNotTouched(t *testing.T) {
	f := newFx(t)
	f.c.put(ingress("admin"))
	f.c.put(service("healthy", map[string]any{"app": "healthy"}))
	f.c.put(service("healthy-alt", map[string]any{"app": "healthy"}))
	_, err := f.hitl.Propose(ctx, Request{Action: policy.SetIngressBackend, Namespace: ns, Name: "lab-ingress", Parameters: `{"backend":"healthy"}`, Origin: "agent", Proposer: agent()})
	wantCode(t, err, "UNEXPECTED_INGRESS_BACKEND")
}

func TestProposerMustBeAuthenticated(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	for _, p := range []store.Principal{{}, {ISS: "x", SUB: "y"}, {ISS: "x", AuthMethod: "oidc"}, {ISS: "x", SUB: "y", AuthMethod: "prompt"}} {
		_, err := f.hitl.Propose(ctx, Request{Action: policy.ScaleDeployment, Namespace: ns, Name: "web", Parameters: `{"replicas":3}`, Origin: "agent", Proposer: p})
		wantCode(t, err, store.CodeBadRequest)
	}
}
