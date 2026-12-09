package engine

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

var errLost = &APIError{Code: 500, Message: "etcdserver: request timed out"}

func reconciler(sub string) store.Principal {
	p := human(sub)
	p.Roles = []string{RoleReconciler}
	return p
}

// unknownScale executes an approved scale of name (2 -> 3) whose answer is
// lost: applied says whether the change reached the cluster.
func (f *fx) unknownScale(name string, applied bool) (store.Proposal, store.Operation) {
	f.t.Helper()
	f.scaleable(name, 2)
	p := f.propose(policy.ScaleDeployment, name, `{"replicas":3}`)
	a := f.approve(p, "alice")
	if applied {
		f.c.lost = errLost
	} else {
		f.c.answer = func(APICall) (bool, error) { return false, &APIError{Code: 503, Message: "unavailable"} }
	}
	op, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	f.c.lost, f.c.answer = nil, nil
	f.must(err)
	if op.Status != store.StatusUnknown {
		f.t.Fatalf("operation %+v", op)
	}
	return p, op
}

// engineWith builds a hitl engine on the same ledger under an edited copy of the policy.
func (f *fx) engineWith(edit func(*policy.Policy)) *Engine {
	f.t.Helper()
	p := *f.policy
	edit(&p)
	e, err := New(Config{Store: f.st, Policy: &p, Live: f.c, Writer: f.c, Witness: f.w, WitnessKeys: witnessKeys,
		ClusterUID: clusterUID, Executor: "system:serviceaccount:kagent-execution:ok-hitl-executor", Profile: "hitl", Holder: "exec-1", Now: f.clk.Now})
	f.must(err)
	return e
}

func (f *fx) acknowledge(e *Engine, ev Evidence, classification, sub string) (store.Reconciliation, error) {
	return e.Acknowledge(ctx, Acknowledgement{OperationID: ev.Operation.ID, AttestationID: ev.Attestation.ID,
		PayloadDigest: ev.Attestation.PayloadDigest, Classification: classification, Note: "checked the live object", By: reconciler(sub)})
}

func TestReconcileAppliedChangeWithLostAnswer(t *testing.T) {
	f := newFx(t)
	p, op := f.unknownScale("web", true)
	ev, err := f.hitl.CollectEvidence(ctx, op.ID, reconciler("carol"))
	f.must(err)
	if ev.Comparison.Suggested != MatchesIntended || ev.Attestation.Purpose != "reconciliation" || ev.Attestation.Verdict != "NOT_EVALUATED" {
		t.Fatalf("evidence %+v", ev)
	}
	var replicas Row
	for _, r := range ev.Comparison.Rows {
		if r.Field == "spec.replicas" {
			replicas = r
		}
	}
	if replicas.Before != 2 || replicas.Intended != 3 || replicas.Actual != float64(3) {
		t.Fatalf("replicas row %+v", replicas)
	}
	if blocks, _ := f.st.OpenBlocks(ctx); len(blocks) != 1 {
		t.Fatal("evidence cleared the block")
	}
	rec, err := f.acknowledge(f.hitl, ev, MatchesIntended, "carol")
	f.must(err)
	if rec.Status != "COMPLETED" || rec.Suggested != MatchesIntended || rec.Classification != MatchesIntended || rec.RequestedBy.SUB != "carol" {
		t.Fatalf("reconciliation %+v", rec)
	}
	got, _ := f.st.Operation(ctx, op.ID)
	if got.Status != store.StatusReconciled {
		t.Fatalf("operation %s", got.Status)
	}
	if blocks, _ := f.st.OpenBlocks(ctx); len(blocks) != 0 {
		t.Fatal("reconciliation left the block open")
	}
	// Nothing was re-submitted, and the consumed authority stays consumed.
	if len(f.writes()) != 1 {
		t.Fatalf("%d writes", len(f.writes()))
	}
	if a, _ := f.st.Authorization(ctx, op.AuthorizationID); a.Status != "CONSUMED" {
		t.Fatalf("authorization %s", a.Status)
	}
	// The target can be changed again only through a new proposal.
	if _, err := f.hitl.ExecuteAuthorized(ctx, p.ID, op.AuthorizationID); Code(err) == "" {
		t.Fatal("reconciled authority executed again")
	}
	if f.events("RECONCILIATION_EVIDENCE") != 1 || f.events("RECONCILED") != 1 {
		t.Fatal("audit events missing")
	}
}

func TestReconcileSuggestionsFollowTheEvidence(t *testing.T) {
	for name, tc := range map[string]struct {
		applied bool
		after   func(*fx)
		want    string
	}{
		"not applied":                {false, nil, MatchesBefore},
		"applied":                    {true, nil, MatchesIntended},
		"applied, then changed":      {true, func(f *fx) { f.c.edit("Deployment", "web", func(o Object) { obj(o, "spec")["replicas"] = float64(7) }) }, Diverged},
		"not applied, changed":       {false, func(f *fx) { f.c.edit("Deployment", "web", func(o Object) { obj(o, "spec")["replicas"] = float64(5) }) }, Diverged},
		"someone else's same change": {false, func(f *fx) { f.c.edit("Deployment", "web", func(o Object) { obj(o, "spec")["replicas"] = float64(3) }) }, Diverged},
		"spec changed elsewhere": {false, func(f *fx) {
			f.c.edit("Deployment", "web", func(o Object) { obj(o, "metadata")["generation"] = float64(9) })
		}, Diverged},
		"deleted": {true, func(f *fx) { f.c.remove("Deployment", "web") }, TargetGone},
		"recreated": {true, func(f *fx) {
			f.c.remove("Deployment", "web")
			f.scaleable("web", 3)
			f.c.edit("Deployment", "web", func(o Object) { obj(o, "metadata")["uid"] = "uid-recreated" })
		}, TargetGone},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFx(t)
			_, op := f.unknownScale("web", tc.applied)
			if tc.after != nil {
				tc.after(f)
			}
			ev, err := f.hitl.CollectEvidence(ctx, op.ID, reconciler("carol"))
			f.must(err)
			if ev.Comparison.Suggested != tc.want {
				t.Fatalf("suggested %s, want %s: %+v", ev.Comparison.Suggested, tc.want, ev.Comparison.Rows)
			}
			// The human may classify differently from the suggestion; it is recorded as such.
			rec, err := f.acknowledge(f.hitl, ev, Diverged, "carol")
			f.must(err)
			if rec.Suggested != tc.want || rec.Classification != Diverged || rec.Status != "COMPLETED" {
				t.Fatalf("reconciliation %+v", rec)
			}
		})
	}
}

func TestReconcileUnverifiedOperation(t *testing.T) {
	f := newFx(t)
	f.scaleable("web", 2)
	p := f.propose(policy.ScaleDeployment, "web", `{"replicas":3}`)
	a := f.approve(p, "alice")
	f.c.answer = func(APICall) (bool, error) { return false, nil } // acknowledged, not applied
	op, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	f.must(err)
	f.c.answer = nil
	f.clk.Advance(91 * time.Second)
	if st, err := f.hitl.Verify(ctx, op.ID); err != nil || st != store.StatusUnverified {
		t.Fatalf("verify %s %v", st, err)
	}
	ev, err := f.hitl.CollectEvidence(ctx, op.ID, reconciler("carol"))
	f.must(err)
	if ev.Comparison.Suggested != MatchesBefore {
		t.Fatalf("suggested %s", ev.Comparison.Suggested)
	}
	rec, err := f.acknowledge(f.hitl, ev, MatchesBefore, "carol")
	f.must(err)
	if got, _ := f.st.Operation(ctx, op.ID); rec.Status != "COMPLETED" || got.Status != store.StatusReconciled {
		t.Fatalf("reconciliation %+v, operation %s", rec, got.Status)
	}
}

func TestReconcileMandateStaysSuspended(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3, "p1")
	m := f.mandate(policy.EvictUnhealthyPod, "web", 3, 60)
	f.c.lost = errLost
	o := f.detectOne(f.hotl)
	f.c.lost = nil
	if o.Operation == nil || o.Operation.Status != store.StatusUnknown {
		t.Fatalf("outcome %+v", o)
	}
	ev, err := f.hotl.CollectEvidence(ctx, o.Operation.ID, reconciler("carol"))
	f.must(err)
	if ev.Comparison.Suggested != MatchesIntended {
		t.Fatalf("suggested %s: %+v", ev.Comparison.Suggested, ev.Comparison.Rows)
	}
	if _, err := f.acknowledge(f.hotl, ev, MatchesIntended, "carol"); err != nil {
		t.Fatal(err)
	}
	got, _ := f.st.Mandate(ctx, m.ID)
	if got.Status != "SUSPENDED" {
		t.Fatalf("mandate %s after reconciliation", got.Status)
	}
	if out, err := f.hotl.RunDetectors(ctx); err != nil || len(out) != 0 {
		t.Fatalf("suspended mandate still detects: %+v %v", out, err)
	}
	if len(f.writes()) != 1 {
		t.Fatalf("%d writes", len(f.writes()))
	}
}

func TestReconcileNeedsTheReconcilerRole(t *testing.T) {
	f := newFx(t)
	_, op := f.unknownScale("web", true)
	noRole := human("carol")
	service := store.Principal{ISS: "ok-agent-adapter", SUB: "kagent/k8s-agent", AuthMethod: "service", Roles: []string{RoleReconciler}}
	dev := store.Principal{ISS: "dev", SUB: "carol", AuthMethod: "dev", Roles: []string{RoleReconciler}}
	anonymous := store.Principal{AuthMethod: "oidc", Roles: []string{RoleReconciler}}
	for name, tc := range map[string]struct {
		by   store.Principal
		code string
	}{
		"no role":   {noRole, CodeRoleRequired},
		"service":   {service, CodeUnauthenticated},
		"anonymous": {anonymous, CodeUnauthenticated},
	} {
		if _, err := f.hitl.CollectEvidence(ctx, op.ID, tc.by); Code(err) != tc.code {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := f.hitl.Acknowledge(ctx, Acknowledgement{OperationID: op.ID, Classification: MatchesIntended, Note: "n", By: tc.by}); Code(err) != tc.code {
			t.Errorf("%s acknowledge: %v", name, err)
		}
		if _, err := f.hitl.DecideReconciliation(ctx, ReconciliationDecision{Verdict: "approve", By: tc.by}); Code(err) != tc.code {
			t.Errorf("%s decide: %v", name, err)
		}
	}
	// dev principals only under a lab policy.
	if _, err := f.hitl.CollectEvidence(ctx, op.ID, dev); err != nil {
		t.Fatalf("dev under lab policy: %v", err)
	}
	prod := f.engineWith(func(p *policy.Policy) { p.Spec.Environment = "production" })
	if _, err := prod.CollectEvidence(ctx, op.ID, dev); Code(err) != CodeUnauthenticated {
		t.Fatalf("dev under production policy: %v", err)
	}
	if f.events("RECONCILIATION_EVIDENCE") != 1 {
		t.Fatal("refused callers produced evidence")
	}
	// The generic decision path cannot bypass the role.
	err := f.hitl.Decide(ctx, store.Decision{ID: store.NewID(), SubjectType: "reconciliation", SubjectID: store.NewID(), Verdict: "approve", Actor: noRole})
	wantCode(t, err, store.CodeBadRequest)
}

func TestReconcileRefusals(t *testing.T) {
	f := newFx(t)
	_, op := f.unknownScale("web", true)
	ev, err := f.hitl.CollectEvidence(ctx, op.ID, reconciler("carol"))
	f.must(err)
	ack := func(edit func(*Acknowledgement)) error {
		a := Acknowledgement{OperationID: op.ID, AttestationID: ev.Attestation.ID, PayloadDigest: ev.Attestation.PayloadDigest,
			Classification: MatchesIntended, Note: "checked", By: reconciler("carol")}
		edit(&a)
		_, err := f.hitl.Acknowledge(ctx, a)
		return err
	}
	// Evidence of another operation, and a verification attestation.
	_, other := f.unknownScale("api", true)
	otherEv, err := f.hitl.CollectEvidence(ctx, other.ID, reconciler("carol"))
	f.must(err)
	f.scaleable("ok", 2)
	pOK := f.propose(policy.ScaleDeployment, "ok", `{"replicas":3}`)
	verified, err := f.hitl.ExecuteAuthorized(ctx, pOK.ID, f.approve(pOK, "alice").ID)
	f.must(err)
	if st, _ := f.hitl.Verify(ctx, verified.ID); st != store.StatusVerified {
		t.Fatal("setup: not verified")
	}
	for name, tc := range map[string]struct {
		edit func(*Acknowledgement)
		code string
	}{
		"payload digest": {func(a *Acknowledgement) { a.PayloadDigest = strings.Repeat("0", 64) }, store.CodeDigestMismatch},
		"other operation": {func(a *Acknowledgement) {
			a.AttestationID = otherEv.Attestation.ID
			a.PayloadDigest = otherEv.Attestation.PayloadDigest
		}, store.CodeAttestation},
		"unknown attestation": {func(a *Acknowledgement) { a.AttestationID = store.NewID() }, store.CodeNotFound},
		"empty note":          {func(a *Acknowledgement) { a.Note = "" }, store.CodeBadRequest},
		"long note":           {func(a *Acknowledgement) { a.Note = strings.Repeat("x", 2001) }, store.CodeBadRequest},
		"classification":      {func(a *Acknowledgement) { a.Classification = "FINE" }, store.CodeBadRequest},
		"verified operation":  {func(a *Acknowledgement) { a.OperationID = verified.ID }, store.CodeOperationState},
	} {
		if err := ack(tc.edit); Code(err) != tc.code {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.hitl.CollectEvidence(ctx, verified.ID, reconciler("carol")); Code(err) != store.CodeOperationState {
		t.Fatalf("evidence for a verified operation: %v", err)
	}
	if _, err := f.hitl.CollectEvidence(ctx, store.NewID(), reconciler("carol")); Code(err) != store.CodeNotFound {
		t.Fatalf("evidence for no operation: %v", err)
	}
	// Evidence older than reconciliationMaxAgeSeconds (120 s) is refused.
	f.clk.Advance(121 * time.Second)
	if err := ack(func(*Acknowledgement) {}); Code(err) != store.CodeAttestation {
		t.Fatalf("stale evidence: %v", err)
	}
	if got, _ := f.st.Operation(ctx, op.ID); got.Status != store.StatusUnknown {
		t.Fatalf("refused acknowledgements changed the operation: %s", got.Status)
	}
	// Fresh evidence completes; afterwards the operation is closed.
	ev, err = f.hitl.CollectEvidence(ctx, op.ID, reconciler("carol"))
	f.must(err)
	if _, err := f.acknowledge(f.hitl, ev, MatchesIntended, "carol"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.acknowledge(f.hitl, ev, MatchesBefore, "carol"); Code(err) != store.CodeOperationState {
		t.Fatalf("acknowledgement of a reconciled operation: %v", err)
	}
	if _, err := f.hitl.CollectEvidence(ctx, op.ID, reconciler("carol")); Code(err) != store.CodeOperationState {
		t.Fatalf("evidence for a reconciled operation: %v", err)
	}
}

func TestReconcileTwoReconcilers(t *testing.T) {
	f := newFx(t)
	_, op := f.unknownScale("web", true)
	prod := f.engineWith(func(p *policy.Policy) { p.Spec.Approvals.Reconciliation.Required = 2 })
	ev, err := prod.CollectEvidence(ctx, op.ID, reconciler("carol"))
	f.must(err)
	rec, err := f.acknowledge(prod, ev, MatchesIntended, "carol")
	f.must(err)
	if rec.Status != "PENDING_APPROVAL" {
		t.Fatalf("reconciliation %+v", rec)
	}
	if _, err := f.acknowledge(prod, ev, MatchesIntended, "carol"); Code(err) != store.CodeDecisionState {
		t.Fatalf("identical acknowledgement: %v", err)
	}
	if blocks, _ := f.st.OpenBlocks(ctx); len(blocks) != 1 {
		t.Fatal("a pending reconciliation cleared the block")
	}
	decide := func(sub, verdict, digest string, roles ...string) (store.Reconciliation, error) {
		by := human(sub)
		by.Roles = roles
		return prod.DecideReconciliation(ctx, ReconciliationDecision{ReconciliationID: rec.ID, SubjectDigest: digest, Verdict: verdict,
			Reason: "agree", By: by})
	}
	// The requester again does not count twice; no role; wrong digest.
	if _, err := decide("carol", "approve", rec.BindingDigest, RoleReconciler); Code(err) != store.CodeDecisionState {
		t.Fatalf("second approval by the requester: %v", err)
	}
	if _, err := decide("dave", "approve", rec.BindingDigest); Code(err) != CodeRoleRequired {
		t.Fatalf("approval without role: %v", err)
	}
	if _, err := decide("dave", "approve", strings.Repeat("0", 64), RoleReconciler); Code(err) != store.CodeDigestMismatch {
		t.Fatalf("approval of another digest: %v", err)
	}
	if _, err := decide("dave", "maybe", rec.BindingDigest, RoleReconciler); Code(err) != store.CodeBadRequest {
		t.Fatalf("unknown verdict: %v", err)
	}
	r, err := decide("dave", "approve", rec.BindingDigest, RoleReconciler)
	f.must(err)
	if got, _ := f.st.Operation(ctx, op.ID); r.Status != "COMPLETED" || got.Status != store.StatusReconciled {
		t.Fatalf("reconciliation %+v, operation %s", r, got.Status)
	}
	if blocks, _ := f.st.OpenBlocks(ctx); len(blocks) != 0 {
		t.Fatal("block still open")
	}
}

func TestReconcileRejectKeepsTheBlock(t *testing.T) {
	f := newFx(t)
	_, op := f.unknownScale("web", true)
	prod := f.engineWith(func(p *policy.Policy) { p.Spec.Approvals.Reconciliation.Required = 2 })
	ev, err := prod.CollectEvidence(ctx, op.ID, reconciler("carol"))
	f.must(err)
	rec, err := f.acknowledge(prod, ev, MatchesBefore, "carol")
	f.must(err)
	if _, err := prod.DecideReconciliation(ctx, ReconciliationDecision{ReconciliationID: rec.ID, SubjectDigest: rec.BindingDigest,
		Verdict: "reject", By: reconciler("dave")}); Code(err) != store.CodeBadRequest {
		t.Fatalf("reject without reason: %v", err)
	}
	r, err := prod.DecideReconciliation(ctx, ReconciliationDecision{ReconciliationID: rec.ID, SubjectDigest: rec.BindingDigest,
		Verdict: "reject", Reason: "the replicas are 3: it matches the intended state", By: reconciler("dave")})
	f.must(err)
	if got, _ := f.st.Operation(ctx, op.ID); r.Status != "REJECTED" || got.Status != store.StatusUnknown {
		t.Fatalf("reconciliation %+v, operation %s", r, got.Status)
	}
	if blocks, _ := f.st.OpenBlocks(ctx); len(blocks) != 1 {
		t.Fatal("a rejected reconciliation cleared the block")
	}
	// A new acknowledgement with the right classification can still complete.
	rec2, err := f.acknowledge(prod, ev, MatchesIntended, "dave")
	f.must(err)
	r, err = prod.DecideReconciliation(ctx, ReconciliationDecision{ReconciliationID: rec2.ID, SubjectDigest: rec2.BindingDigest,
		Verdict: "approve", By: reconciler("carol")})
	f.must(err)
	if r.Status != "COMPLETED" {
		t.Fatalf("second reconciliation %+v", r)
	}
}

func TestReconcileEvidenceMustBeSigned(t *testing.T) {
	f := newFx(t)
	_, op := f.unknownScale("web", true)
	f.w.tamper = func(o *Observation) { o.Purpose = "verification" }
	if _, err := f.hitl.CollectEvidence(ctx, op.ID, reconciler("carol")); Code(err) != CodeWitness {
		t.Fatalf("observation for another purpose: %v", err)
	}
	f.w.tamper = nil
	f.w.key, f.w.keyID = ed25519Key(9), "w1"
	if _, err := f.hitl.CollectEvidence(ctx, op.ID, reconciler("carol")); Code(err) != CodeWitness {
		t.Fatalf("observation with a foreign key: %v", err)
	}
	f.w.key = nil
	if f.events("RECONCILIATION_EVIDENCE") != 0 || f.events("ATTESTED") != 0 {
		t.Fatal("rejected evidence was recorded")
	}
	if f.events("WITNESS_REJECTED") != 2 {
		t.Fatalf("%d WITNESS_REJECTED events", f.events("WITNESS_REJECTED"))
	}
	none := f.engineWith(func(*policy.Policy) {})
	none.cfg.Witness = nil
	if _, err := none.CollectEvidence(ctx, op.ID, reconciler("carol")); Code(err) != CodeNotVerifiable {
		t.Fatalf("no witness: %v", err)
	}
	broken := f.engineWith(func(*policy.Policy) {})
	broken.cfg.Witness = failingWitness{}
	if _, err := broken.CollectEvidence(ctx, op.ID, reconciler("carol")); Code(err) != CodeWitnessUnavailable {
		t.Fatalf("witness down: %v", err)
	}
}

type failingWitness struct{}

func (failingWitness) Observe(context.Context, ObservationRequest) (SignedObservation, error) {
	return SignedObservation{}, errors.New("connection refused")
}
