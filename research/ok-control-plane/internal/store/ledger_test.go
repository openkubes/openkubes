package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEveryConnectionGetsTheSettings(t *testing.T) {
	f := newFx(t)
	f.s.db.SetMaxIdleConns(4)
	var conns []interface{ Close() error }
	for i := 0; i < 3; i++ {
		c, err := f.s.db.Conn(ctx)
		f.must(err)
		conns = append(conns, c)
		for pragma, want := range map[string]string{"foreign_keys": "1", "busy_timeout": "30000", "journal_mode": "wal", "synchronous": "2"} {
			var got string
			f.must(c.QueryRowContext(ctx, "PRAGMA "+pragma).Scan(&got))
			if got != want {
				t.Fatalf("connection %d: PRAGMA %s = %s, want %s", i, pragma, got, want)
			}
		}
	}
	for _, c := range conns {
		c.Close()
	}
}

func TestDatabaseFileIsPrivate(t *testing.T) {
	f := newFx(t)
	st, err := os.Stat(f.path)
	f.must(err)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", st.Mode().Perm())
	}
}

func TestReopenKeepsStateAndRefusesSchemaDrift(t *testing.T) {
	f := newFx(t)
	f.must(f.s.Close())
	s := open(t, f.path, f.clk)
	if b, ok, err := s.Cluster(ctx); err != nil || !ok || b.UID != clusterUID {
		t.Fatalf("binding after reopen: %+v %v %v", b, ok, err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE schema_migrations SET checksum = ?`, zeroHash); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(ctx, Options{Path: f.path, Now: f.clk.Now}); err == nil || !strings.Contains(err.Error(), "refusing to open") {
		t.Fatalf("drifted schema opened: %v", err)
	}
}

func TestClusterBindsOnce(t *testing.T) {
	f := newFx(t)
	wantCode(t, f.s.BindCluster(ctx, "other", "uid-2"), CodeAlreadyBound)
	s := open(t, filepath.Join(t.TempDir(), "unbound.db"), f.clk)
	_, err := s.Claim(ctx, ClaimRequest{ProposalID: NewID(), AuthorizationID: NewID(), ExecutorIdentity: "x", Profile: "hitl", Holder: "h"})
	if RefusalCode(err) == "" {
		t.Fatalf("claim on an unbound ledger: %v", err)
	}
}

func TestLease(t *testing.T) {
	f := newFx(t)
	if ok, _ := f.s.AcquireLease(ctx, "hitl", "exec-2", time.Minute); ok {
		t.Fatal("second holder acquired an unexpired lease")
	}
	if ok, _ := f.s.RenewLease(ctx, "hitl", "exec-2", time.Minute); ok {
		t.Fatal("non-holder renewed")
	}
	f.clk.Advance(2 * time.Hour)
	if ok, _ := f.s.RenewLease(ctx, "hitl", "exec-1", time.Minute); ok {
		t.Fatal("expired lease renewed instead of re-acquired")
	}
	if ok, err := f.s.AcquireLease(ctx, "hitl", "exec-2", time.Minute); err != nil || !ok {
		t.Fatalf("expired lease not taken over: %v %v", ok, err)
	}
	p, a := f.authorized(web())
	wantCode(t, f.s.Preflight(ctx, hitlReq(p, a)), CodeLeaseNotHeld)
	_, err := f.s.Claim(ctx, hitlReq(p, a))
	wantCode(t, err, CodeLeaseNotHeld)
	f.must(f.s.ReleaseLease(ctx, "hitl", "exec-2"))
	if ok, _ := f.s.AcquireLease(ctx, "hitl", "exec-1", time.Minute); !ok {
		t.Fatal("released lease not acquirable")
	}
	if _, err := f.s.Claim(ctx, hitlReq(p, a)); err != nil {
		t.Fatalf("claim with the lease: %v", err)
	}
}

func TestPolicyRows(t *testing.T) {
	f := newFx(t)
	wantCode(t, f.s.InsertPolicy(ctx, PolicyRow{Digest: zeroHash, Name: "x", Document: `{"a":1}`, LoadedBy: "admin"}), CodeDigestMismatch)
	wantCode(t, f.s.InsertPolicy(ctx, PolicyRow{Digest: zeroHash, Name: "x", Document: `{ "a":1}`, LoadedBy: "admin"}), CodeNotCanonical)
	wantCode(t, f.s.ActivatePolicy(ctx, zeroHash, "admin"), CodeNotFound)
	if d, ok, err := f.s.ActivePolicy(ctx); err != nil || !ok || d != f.policy {
		t.Fatalf("active policy %s %v %v", d, ok, err)
	}
}

func TestProposalContentIsBoundToItsDigest(t *testing.T) {
	f := newFx(t)
	p := f.newProposal(web())
	p.Request = `{"patch":[{"op":"replace","path":"/spec/replicas","value":30}]}`
	wantCode(t, f.s.InsertProposal(ctx, p), CodeDigestMismatch)

	p = f.newProposal(web())
	p.ReviewArtifact = `{"summary":"something else"}`
	wantCode(t, f.s.InsertProposal(ctx, p), CodeDigestMismatch)

	p = f.newProposal(web(), func(p *Proposal) { p.Parameters = `{"replicas": 3}` })
	wantCode(t, f.s.InsertProposal(ctx, p), CodeNotCanonical)

	p = f.newProposal(web(), func(p *Proposal) { p.ClusterUID = "other" })
	wantCode(t, f.s.InsertProposal(ctx, p), CodeClusterMismatch)

	p = f.newProposal(web(), func(p *Proposal) { p.CanonicalizerVersion = "ok-jcs-v0" })
	wantCode(t, f.s.InsertProposal(ctx, p), CodeBadRequest)
}

func TestDecisionsBindTheDigestsTheHumanSaw(t *testing.T) {
	f := newFx(t)
	p := f.proposal(web())
	wantCode(t, f.decide("proposal", p.ID, zeroHash, p.ReviewDigest, "approve", "alice"), CodeDigestMismatch)
	wantCode(t, f.decide("proposal", p.ID, p.Digest, zeroHash, "approve", "alice"), CodeDigestMismatch)
	err := f.s.RecordDecision(ctx, Decision{ID: NewID(), SubjectType: "proposal", SubjectID: p.ID, SubjectDigest: p.Digest,
		ReviewDigest: p.ReviewDigest, Verdict: "approve", Actor: Principal{ISS: "i", SUB: "agent", AuthMethod: "service"}})
	wantCode(t, err, CodeBadRequest)
	wantCode(t, f.decide("proposal", NewID(), p.Digest, p.ReviewDigest, "approve", "alice"), CodeNotFound)

	f.must(f.decide("proposal", p.ID, p.Digest, p.ReviewDigest, "reject", "alice"))
	if got := f.q(`SELECT status FROM proposals WHERE id = ?`, p.ID); got != "REJECTED" {
		t.Fatalf("rejected proposal is %s", got)
	}
	wantCode(t, f.decide("proposal", p.ID, p.Digest, p.ReviewDigest, "approve", "bob"), CodeDecisionState)
}

func TestAuthorizationNeedsDistinctApprovals(t *testing.T) {
	f := newFx(t)
	p := f.proposal(web())
	_, err := f.s.IssueAuthorization(ctx, p.ID, 1, time.Hour)
	wantCode(t, err, CodeApprovalsMissing)
	f.must(f.decide("proposal", p.ID, p.Digest, p.ReviewDigest, "approve", "alice"))
	if err := f.decide("proposal", p.ID, p.Digest, p.ReviewDigest, "approve", "alice"); err == nil {
		t.Fatal("the same principal decided twice")
	}
	_, err = f.s.IssueAuthorization(ctx, p.ID, 2, time.Hour)
	wantCode(t, err, CodeApprovalsMissing)
	f.must(f.decide("proposal", p.ID, p.Digest, p.ReviewDigest, "approve", "bob"))
	a, err := f.s.IssueAuthorization(ctx, p.ID, 2, time.Hour)
	f.must(err)
	if a.ExpiresAt != p.ExpiresAt || a.ProposalDigest != p.Digest {
		t.Fatalf("authorization does not bind the proposal: %+v", a)
	}
	_, err = f.s.IssueAuthorization(ctx, p.ID, 1, time.Hour)
	wantCode(t, err, CodeProposalState)

	d := f.proposal(tgt("db"), func(p *Proposal) { p.Origin = "human" })
	f.must(f.decide("proposal", d.ID, d.Digest, d.ReviewDigest, "approve", "alice"))
	f.clk.Advance(2 * time.Hour)
	_, err = f.s.IssueAuthorization(ctx, d.ID, 1, time.Hour)
	wantCode(t, err, CodeProposalExpired)
}

func TestClaimConsumesAuthorityOnce(t *testing.T) {
	f := newFx(t)
	p, a := f.authorized(web())
	f.must(f.s.Preflight(ctx, hitlReq(p, a)))
	op, err := f.s.Claim(ctx, hitlReq(p, a))
	f.must(err)
	rd, _ := RequestDigest(p.Request)
	if op.Status != StatusExecuting || op.TransitionID != "ok-tx-"+p.ID || op.RequestDigest != rd || op.Target != p.Target {
		t.Fatalf("operation %+v", op)
	}
	for q, want := range map[string]string{
		`SELECT status FROM authorizations WHERE id = '` + a.ID + `'`:                             "CONSUMED",
		`SELECT status FROM proposals WHERE id = '` + p.ID + `'`:                                  "EXECUTED",
		`SELECT count(*) FROM blocks WHERE operation_id = '` + op.ID + `' AND cleared_at IS NULL`: "1",
	} {
		if got := f.q(q); got != want {
			t.Fatalf("%s = %s, want %s", q, got, want)
		}
	}
	_, err = f.s.Claim(ctx, hitlReq(p, a))
	if RefusalCode(err) == "" {
		t.Fatalf("second claim: %v", err)
	}
	if got := f.q(`SELECT count(*) FROM operations`); got != "1" {
		t.Fatalf("%s operations after a repeated claim", got)
	}
}

// Every refusal leaves the ledger exactly as it was: nothing consumed.
func TestClaimRefusals(t *testing.T) {
	type setup func(f *fx) ClaimRequest
	cases := map[string]struct {
		code  string
		setup setup
	}{
		"no authority": {CodeBadRequest, func(f *fx) ClaimRequest {
			p, a := f.authorized(web())
			r := hitlReq(p, a)
			r.AuthorizationID = ""
			return r
		}},
		"both authorities": {CodeBadRequest, func(f *fx) ClaimRequest {
			p, a := f.authorized(web())
			r := hitlReq(p, a)
			r.MandateID = NewID()
			return r
		}},
		"unknown proposal": {CodeNotFound, func(f *fx) ClaimRequest {
			p, a := f.authorized(web())
			p.ID = NewID()
			return hitlReq(p, a)
		}},
		"authorization of another proposal": {CodeAuthorityMismatch, func(f *fx) ClaimRequest {
			p, _ := f.authorized(web())
			_, other := f.authorized(tgt("api"))
			return hitlReq(p, other)
		}},
		"pending proposal": {CodeProposalState, func(f *fx) ClaimRequest {
			_, a := f.authorized(web())
			return hitlReq(f.proposal(tgt("api")), a)
		}},
		"revoked authorization": {CodeAuthorizationState, func(f *fx) ClaimRequest {
			p, a := f.authorized(web())
			f.must(f.s.RevokeAuthorization(ctx, a.ID, human("carol")))
			return hitlReq(p, a)
		}},
		"expired proposal": {CodeProposalExpired, func(f *fx) ClaimRequest {
			p, a := f.authorized(web())
			f.clk.Advance(time.Hour)
			f.must2(f.s.AcquireLease(ctx, "hitl", "exec-1", time.Hour))
			return hitlReq(p, a)
		}},
		"policy changed": {CodePolicyChanged, func(f *fx) ClaimRequest {
			p, a := f.authorized(web())
			f.must(f.s.ActivatePolicy(ctx, f.loadPolicy(`{"name":"lab","rev":2}`), "admin"))
			return hitlReq(p, a)
		}},
		"target blocked": {CodeTargetBlocked, func(f *fx) ClaimRequest {
			f.claimed(web())
			p, a := f.authorized(web())
			return hitlReq(p, a)
		}},
		"blocked by name even with a new UID": {CodeTargetBlocked, func(f *fx) ClaimRequest {
			f.claimed(web())
			recreated := web()
			recreated.UID = "uid-web-2"
			p, a := f.authorized(recreated)
			return hitlReq(p, a)
		}},
		"wrong lease holder": {CodeLeaseNotHeld, func(f *fx) ClaimRequest {
			p, a := f.authorized(web())
			r := hitlReq(p, a)
			r.Holder = "exec-2"
			return r
		}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFx(t)
			req := c.setup(f)
			before := f.snapshot()
			wantCode(t, f.s.Preflight(ctx, req), c.code)
			_, err := f.s.Claim(ctx, req)
			wantCode(t, err, c.code)
			if after := f.snapshot(); after != before {
				t.Fatalf("a refused claim changed the ledger:\n%s\n%s", before, after)
			}
		})
	}
}

func (f *fx) must2(_ bool, err error) { f.t.Helper(); f.must(err) }

// snapshot summarizes the state a claim could change.
func (f *fx) snapshot() string {
	return f.q(`SELECT (SELECT count(*) FROM operations) || '/' || (SELECT count(*) FROM blocks WHERE cleared_at IS NULL) || '/' ||
		(SELECT group_concat(status) FROM (SELECT status FROM authorizations ORDER BY id)) || '/' ||
		(SELECT group_concat(status) FROM (SELECT status FROM proposals ORDER BY id)) || '/' ||
		(SELECT coalesce(group_concat(uses || status), '') FROM (SELECT uses, status FROM mandates ORDER BY id)) || '/' ||
		(SELECT count(*) FROM events)`)
}

func TestMandateUsesIntervalAndExhaustion(t *testing.T) {
	f := newFx(t)
	m := f.activeMandate(web(), 2, 60)
	if m.Status != "ACTIVE" || m.ExpiresAt != Timestamp(f.clk.Now().Add(600*time.Second)) {
		t.Fatalf("activated mandate %+v", m)
	}
	op, err := f.s.Claim(ctx, hotlReq(f.detector(m), m))
	f.must(err)
	f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusRefused, Reason: "409"}))

	p2 := f.detector(m)
	_, err = f.s.Claim(ctx, hotlReq(p2, m))
	wantCode(t, err, CodeMandateInterval)
	f.clk.Advance(61 * time.Second)
	op2, err := f.s.Claim(ctx, hotlReq(p2, m))
	f.must(err)
	f.must(f.s.RecordResult(ctx, op2.ID, Result{Status: StatusRefused, Reason: "409"}))
	if got, _ := f.s.Mandate(ctx, m.ID); got.Status != "EXHAUSTED" || got.Uses != 2 {
		t.Fatalf("mandate after its last use: %s uses=%d", got.Status, got.Uses)
	}
	f.clk.Advance(61 * time.Second)
	_, err = f.s.Claim(ctx, hotlReq(f.detector(m), m))
	wantCode(t, err, CodeMandateState)
}

func TestMandateRefusals(t *testing.T) {
	t.Run("revoked", func(t *testing.T) {
		f := newFx(t)
		m := f.activeMandate(web(), 3, 60)
		p := f.detector(m)
		f.must(f.s.RevokeMandate(ctx, m.ID, human("carol"), "stop"))
		_, err := f.s.Claim(ctx, hotlReq(p, m))
		wantCode(t, err, CodeMandateState)
	})
	t.Run("expired", func(t *testing.T) {
		f := newFx(t)
		m := f.activeMandate(web(), 3, 60)
		p := f.proposal(m.Target, func(p *Proposal) {
			p.Origin, p.Tier, p.MandateID, p.RuleName, p.Action = "detector", "HOTL_ELIGIBLE", m.ID, m.RuleName, m.Action
			p.ExpiresAt = Timestamp(f.clk.Now().Add(2 * time.Hour))
		})
		f.clk.Advance(601 * time.Second)
		_, err := f.s.Claim(ctx, hotlReq(p, m))
		wantCode(t, err, CodeMandateExpired)
	})
	t.Run("other target", func(t *testing.T) {
		f := newFx(t)
		m := f.activeMandate(web(), 3, 60)
		p := f.proposal(tgt("api"), func(p *Proposal) {
			p.Origin, p.Tier, p.MandateID, p.RuleName, p.Action = "detector", "HOTL_ELIGIBLE", m.ID, m.RuleName, m.Action
		})
		_, err := f.s.Claim(ctx, hotlReq(p, m))
		wantCode(t, err, CodeAuthorityMismatch)
	})
	t.Run("not activated", func(t *testing.T) {
		f := newFx(t)
		m := f.newMandate(web(), 3, 60)
		f.must(f.s.InsertMandate(ctx, m))
		_, err := f.s.ActivateMandate(ctx, m.ID, 1)
		wantCode(t, err, CodeApprovalsMissing)
		_, err = f.s.Claim(ctx, hotlReq(f.detector(m), m))
		wantCode(t, err, CodeMandateState)
	})
	t.Run("one active mandate per target", func(t *testing.T) {
		f := newFx(t)
		f.activeMandate(web(), 3, 60)
		m := f.newMandate(web(), 3, 60)
		f.must(f.s.InsertMandate(ctx, m))
		f.must(f.decide("mandate", m.ID, m.Digest, "", "approve", "alice"))
		if _, err := f.s.ActivateMandate(ctx, m.ID, 1); err == nil {
			t.Fatal("a second mandate on the same target was activated")
		}
	})
	t.Run("tampered mandate", func(t *testing.T) {
		f := newFx(t)
		m := f.newMandate(web(), 3, 60)
		m.MaxUses = 10
		wantCode(t, f.s.InsertMandate(ctx, m), CodeDigestMismatch)
	})
}

func TestResultsAndBlocks(t *testing.T) {
	for status, open := range map[Status]bool{StatusRefused: false, StatusNotSubmitted: false, StatusUnknown: true, StatusAppliedUnverified: true} {
		t.Run(string(status), func(t *testing.T) {
			f := newFx(t)
			m := f.activeMandate(web(), 3, 60)
			op, err := f.s.Claim(ctx, hotlReq(f.detector(m), m))
			f.must(err)
			f.must(f.s.RecordResult(ctx, op.ID, Result{Status: status, Reason: "r"}))
			if got := f.q(`SELECT count(*) FROM blocks WHERE cleared_at IS NULL`) == "1"; got != open {
				t.Fatalf("block open = %v, want %v", got, open)
			}
			wantMandate := "ACTIVE"
			if status == StatusUnknown {
				wantMandate = "SUSPENDED"
			}
			if got, _ := f.s.Mandate(ctx, m.ID); got.Status != wantMandate {
				t.Fatalf("mandate %s, want %s", got.Status, wantMandate)
			}
			wantCode(t, f.s.RecordResult(ctx, op.ID, Result{Status: StatusRefused}), CodeOperationState)
		})
	}
	f := newFx(t)
	op := f.claimed(web())
	wantCode(t, f.s.RecordResult(ctx, op.ID, Result{Status: StatusVerified}), CodeBadRequest)
	wantCode(t, f.s.RecordResult(ctx, NewID(), Result{Status: StatusRefused}), CodeNotFound)
}

func TestVerification(t *testing.T) {
	f := newFx(t)
	m := f.activeMandate(web(), 3, 60)
	op, err := f.s.Claim(ctx, hotlReq(f.detector(m), m))
	f.must(err)
	f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusAppliedUnverified}))
	claimed, _ := ParseTimestamp(op.ClaimedAt)

	stale := f.attestation(op, "verification", "SATISFIED", claimed)
	wantCode(t, f.s.RecordAttestation(ctx, stale), CodeAttestation)
	elsewhere := f.attestation(op, "verification", "SATISFIED", claimed.Add(time.Second))
	elsewhere.Target.Name = "api"
	wantCode(t, f.s.RecordAttestation(ctx, elsewhere), CodeAttestation)

	f.clk.Advance(time.Second)
	notYet := f.attestation(op, "verification", "NOT_SATISFIED", f.clk.Now())
	f.must(f.s.RecordAttestation(ctx, notYet))
	wantCode(t, f.s.MarkVerified(ctx, op.ID, notYet.ID), CodeAttestation)
	evidence := f.attestation(op, "reconciliation", "SATISFIED", f.clk.Now())
	f.must(f.s.RecordAttestation(ctx, evidence))
	wantCode(t, f.s.MarkVerified(ctx, op.ID, evidence.ID), CodeAttestation)

	other := f.claimed(tgt("api"))
	f.clk.Advance(time.Second)
	foreign := f.attestation(other, "verification", "SATISFIED", f.clk.Now())
	f.must(f.s.RecordAttestation(ctx, foreign))
	wantCode(t, f.s.MarkVerified(ctx, op.ID, foreign.ID), CodeAttestation)

	ok := f.attestation(op, "verification", "SATISFIED", f.clk.Now())
	f.must(f.s.RecordAttestation(ctx, ok))
	f.must(f.s.MarkVerified(ctx, op.ID, ok.ID))
	if got := f.q(`SELECT cleared_by || ':' || clearing_ref FROM blocks WHERE operation_id = ?`, op.ID); got != "verification:"+ok.ID {
		t.Fatalf("block %s", got)
	}
	wantCode(t, f.s.MarkVerified(ctx, op.ID, ok.ID), CodeOperationState)
}

// A satisfied attestation must not clear the block of an operation that is not
// APPLIED_UNVERIFIED (an UNKNOWN one needs a human reconciliation).
func TestVerifyNeverClearsAnUnknownOperation(t *testing.T) {
	f := newFx(t)
	op := f.claimed(web())
	f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusUnknown, Reason: "timeout"}))
	f.clk.Advance(time.Second)
	a := f.attestation(op, "verification", "SATISFIED", f.clk.Now())
	f.must(f.s.RecordAttestation(ctx, a))
	wantCode(t, f.s.MarkVerified(ctx, op.ID, a.ID), CodeOperationState)
	if got := f.q(`SELECT count(*) FROM blocks WHERE cleared_at IS NULL`); got != "1" {
		t.Fatal("the block of an UNKNOWN operation was cleared by verification")
	}
}

func TestUnverifiedSuspendsTheMandate(t *testing.T) {
	f := newFx(t)
	m := f.activeMandate(web(), 3, 60)
	op, err := f.s.Claim(ctx, hotlReq(f.detector(m), m))
	f.must(err)
	wantCode(t, f.s.MarkUnverified(ctx, op.ID), CodeOperationState)
	f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusAppliedUnverified}))
	f.must(f.s.MarkUnverified(ctx, op.ID))
	if got, _ := f.s.Mandate(ctx, m.ID); got.Status != "SUSPENDED" {
		t.Fatalf("mandate %s", got.Status)
	}
	if blocks, _ := f.s.OpenBlocks(ctx); len(blocks) != 1 || blocks[0].OperationID != op.ID {
		t.Fatalf("open blocks %+v", blocks)
	}
}

func TestReconciliation(t *testing.T) {
	f := newFx(t)
	m := f.activeMandate(web(), 3, 60)
	op, err := f.s.Claim(ctx, hotlReq(f.detector(m), m))
	f.must(err)
	f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusUnknown, Reason: "timeout"}))
	f.clk.Advance(time.Second)
	verification := f.attestation(op, "verification", "NOT_EVALUATED", f.clk.Now())
	evidence := f.attestation(op, "reconciliation", "NOT_EVALUATED", f.clk.Now())
	f.must(f.s.RecordAttestation(ctx, verification))
	f.must(f.s.RecordAttestation(ctx, evidence))
	req := ReconciliationRequest{OperationID: op.ID, AttestationID: evidence.ID, Suggested: "MATCHES_INTENDED",
		Classification: "MATCHES_INTENDED", Note: "annotation carries ok-tx", RequestedBy: human("rita"), MaxAttestationAge: time.Minute}

	bad := req
	bad.AttestationID = verification.ID
	_, err = f.s.OpenReconciliation(ctx, bad)
	wantCode(t, err, CodeAttestation)
	bad = req
	bad.Note = ""
	_, err = f.s.OpenReconciliation(ctx, bad)
	wantCode(t, err, CodeBadRequest)

	rec, err := f.s.OpenReconciliation(ctx, req)
	f.must(err)
	want, _ := BindingDigest(op.ID, evidence.ID, evidence.PayloadDigest, req.Classification, req.Note)
	if rec.BindingDigest != want {
		t.Fatalf("binding digest %s, want %s", rec.BindingDigest, want)
	}
	_, err = f.s.OpenReconciliation(ctx, req)
	wantCode(t, err, CodeDecisionState) // the identical acknowledgement again
	got, err := f.s.Reconciliation(ctx, rec.ID)
	f.must(err)
	if got.Status != "PENDING_APPROVAL" || got.BindingDigest != want || got.AttestationID != evidence.ID || got.RequestedBy.SUB != "rita" ||
		got.Suggested != req.Suggested || got.Classification != req.Classification || got.Note != req.Note || got.OperationID != op.ID {
		t.Fatalf("reconciliation %+v", got)
	}
	_, err = f.s.Reconciliation(ctx, NewID())
	wantCode(t, err, CodeNotFound)
	att, err := f.s.Attestation(ctx, evidence.ID)
	f.must(err)
	if att.OperationID != op.ID || att.Purpose != "reconciliation" || att.PayloadDigest != evidence.PayloadDigest || att.Observed != evidence.Observed ||
		att.Signature != evidence.Signature || att.ObservedAt != evidence.ObservedAt {
		t.Fatalf("attestation %+v, want %+v", att, evidence)
	}
	_, err = f.s.Attestation(ctx, NewID())
	wantCode(t, err, CodeNotFound)
	wantCode(t, f.s.CompleteReconciliation(ctx, rec.ID, 1), CodeApprovalsMissing)
	wantCode(t, f.decide("reconciliation", rec.ID, zeroHash, "", "approve", "rita"), CodeDigestMismatch)
	f.must(f.decide("reconciliation", rec.ID, rec.BindingDigest, "", "approve", "rita"))
	wantCode(t, f.decide("reconciliation", rec.ID, rec.BindingDigest, "", "approve", "rita"), CodeDecisionState)
	wantCode(t, f.s.CompleteReconciliation(ctx, rec.ID, 2), CodeApprovalsMissing)
	if got := f.q(`SELECT count(*) FROM blocks WHERE cleared_at IS NULL`); got != "1" {
		t.Fatal("block cleared without enough approvals")
	}
	f.must(f.decide("reconciliation", rec.ID, rec.BindingDigest, "", "approve", "sam"))
	f.must(f.s.CompleteReconciliation(ctx, rec.ID, 2))
	if got, _ := f.s.Operation(ctx, op.ID); got.Status != StatusReconciled {
		t.Fatalf("operation %s", got.Status)
	}
	if got := f.q(`SELECT cleared_by FROM blocks WHERE operation_id = ?`, op.ID); got != "reconciliation" {
		t.Fatalf("block cleared by %q", got)
	}
	if got, _ := f.s.Mandate(ctx, m.ID); got.Status != "SUSPENDED" {
		t.Fatalf("reconciliation resumed the mandate: %s", got.Status)
	}
	wantCode(t, f.s.CompleteReconciliation(ctx, rec.ID, 1), CodeDecisionState)
	_, err = f.s.OpenReconciliation(ctx, req)
	wantCode(t, err, CodeOperationState)
}

func TestReconciliationRefusals(t *testing.T) {
	setup := func(t *testing.T) (*fx, Operation, Attestation) {
		f := newFx(t)
		op := f.claimed(web())
		f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusUnknown}))
		f.clk.Advance(time.Second)
		a := f.attestation(op, "reconciliation", "NOT_EVALUATED", f.clk.Now())
		f.must(f.s.RecordAttestation(ctx, a))
		return f, op, a
	}
	t.Run("stale evidence", func(t *testing.T) {
		f, op, a := setup(t)
		f.clk.Advance(2 * time.Minute)
		_, err := f.s.OpenReconciliation(ctx, ReconciliationRequest{OperationID: op.ID, AttestationID: a.ID, Suggested: "DIVERGED",
			Classification: "DIVERGED", Note: "n", RequestedBy: human("rita"), MaxAttestationAge: time.Minute})
		wantCode(t, err, CodeAttestation)
	})
	t.Run("rejected", func(t *testing.T) {
		f, op, a := setup(t)
		rec, err := f.s.OpenReconciliation(ctx, ReconciliationRequest{OperationID: op.ID, AttestationID: a.ID, Suggested: "DIVERGED",
			Classification: "DIVERGED", Note: "n", RequestedBy: human("rita")})
		f.must(err)
		f.must(f.decide("reconciliation", rec.ID, rec.BindingDigest, "", "approve", "rita"))
		f.must(f.decide("reconciliation", rec.ID, rec.BindingDigest, "", "reject", "sam"))
		wantCode(t, f.s.CompleteReconciliation(ctx, rec.ID, 1), CodeDecisionState)
		if got := f.q(`SELECT count(*) FROM blocks WHERE cleared_at IS NULL`); got != "1" {
			t.Fatal("a rejected reconciliation cleared the block")
		}
	})
	t.Run("verified operation", func(t *testing.T) {
		f := newFx(t)
		op := f.claimed(web())
		f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusRefused}))
		f.clk.Advance(time.Second)
		a := f.attestation(op, "reconciliation", "NOT_EVALUATED", f.clk.Now())
		f.must(f.s.RecordAttestation(ctx, a))
		_, err := f.s.OpenReconciliation(ctx, ReconciliationRequest{OperationID: op.ID, AttestationID: a.ID, Suggested: "DIVERGED",
			Classification: "DIVERGED", Note: "n", RequestedBy: human("rita")})
		wantCode(t, err, CodeOperationState)
	})
}

func TestRecoverCrashInProcess(t *testing.T) {
	f := newFx(t)
	m := f.activeMandate(web(), 3, 60)
	op, err := f.s.Claim(ctx, hotlReq(f.detector(m), m))
	f.must(err)
	done := f.claimed(tgt("api"))
	f.must(f.s.RecordResult(ctx, done.ID, Result{Status: StatusRefused}))
	ops, err := f.s.RecoverCrash(ctx)
	f.must(err)
	if len(ops) != 1 || ops[0].ID != op.ID || ops[0].Status != StatusUnknown {
		t.Fatalf("recovered %+v", ops)
	}
	if got, _ := f.s.Mandate(ctx, m.ID); got.Status != "SUSPENDED" {
		t.Fatalf("mandate %s", got.Status)
	}
	if got := f.q(`SELECT count(*) FROM blocks WHERE cleared_at IS NULL`); got != "1" {
		t.Fatal("crash recovery cleared the block")
	}
	if ops, _ := f.s.RecoverCrash(ctx); len(ops) != 0 {
		t.Fatal("recovery is not idempotent")
	}
}

func TestSweepExpired(t *testing.T) {
	f := newFx(t)
	f.authorized(web())
	f.proposal(tgt("api"))
	f.activeMandate(tgt("db"), 3, 60)
	f.clk.Advance(2 * time.Hour)
	n, err := f.s.SweepExpired(ctx)
	f.must(err)
	if n != 4 {
		t.Fatalf("swept %d, want 4 (1 authorization, 2 proposals, 1 mandate)", n)
	}
	if got := f.q(`SELECT group_concat(DISTINCT status) FROM proposals`); got != "EXPIRED" {
		t.Fatalf("proposals %s", got)
	}
}

// An authorization row with its own, earlier expiry (as another implementation
// or a later migration could write) is still refused once expired.
func TestClaimChecksAuthorizationExpiry(t *testing.T) {
	f := newFx(t)
	p := f.proposal(web())
	now := f.clk.Now()
	id := NewID()
	if _, err := f.s.db.ExecContext(ctx, `INSERT INTO authorizations (id, proposal_id, proposal_digest, review_digest, issued_at, expires_at, status, status_changed_at)
		VALUES (?, ?, ?, ?, ?, ?, 'ISSUED', ?)`, id, p.ID, p.Digest, p.ReviewDigest, Timestamp(now), Timestamp(now.Add(time.Minute)), Timestamp(now)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.db.ExecContext(ctx, `UPDATE proposals SET status = 'AUTHORIZED' WHERE id = ?`, p.ID); err != nil {
		t.Fatal(err)
	}
	f.clk.Advance(2 * time.Minute)
	_, err := f.s.Claim(ctx, hitlReq(p, Authorization{ID: id}))
	wantCode(t, err, CodeAuthorizationExpiry)
}

func TestAuthorizationTTLAndReads(t *testing.T) {
	f := newFx(t)
	p := f.proposal(web())
	f.must(f.decide("proposal", p.ID, p.Digest, p.ReviewDigest, "approve", "alice"))
	a, err := f.s.IssueAuthorization(ctx, p.ID, 1, 2*time.Minute)
	f.must(err)
	if a.ExpiresAt != Timestamp(f.clk.Now().Add(2*time.Minute)) {
		t.Fatalf("authorization expires %s, want issue time + ttl", a.ExpiresAt)
	}
	if got, err := f.s.Authorization(ctx, a.ID); err != nil || got != a {
		t.Fatalf("authorization read back %+v, %v; want %+v", got, err, a)
	}
	_, err = f.s.Authorization(ctx, NewID())
	wantCode(t, err, CodeNotFound)
	got, err := f.s.Proposal(ctx, p.ID)
	f.must(err)
	p.Status = "AUTHORIZED"
	if got.Digest != p.Digest || got.Request != p.Request || got.Target != p.Target || got.Status != "AUTHORIZED" || got.Proposer.SUB != p.Proposer.SUB {
		t.Fatalf("read back %+v", got)
	}
	f.clk.Advance(3 * time.Minute)
	_, err = f.s.Claim(ctx, hitlReq(p, a))
	wantCode(t, err, CodeAuthorizationExpiry)

	m := f.activeMandate(tgt("db"), 3, 60)
	f.must(f.s.RevokeMandate(ctx, f.activeMandate(tgt("api"), 3, 60).ID, human("carol"), "x"))
	ms, err := f.s.ActiveMandates(ctx)
	f.must(err)
	if len(ms) != 1 || ms[0].ID != m.ID {
		t.Fatalf("active mandates %+v", ms)
	}
	_, err = f.s.Proposal(ctx, NewID())
	wantCode(t, err, CodeNotFound)
}
