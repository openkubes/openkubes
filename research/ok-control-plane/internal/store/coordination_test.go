package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCoordinationImportsOpenBlocksAndRequiresBothTiers(t *testing.T) {
	hitl, hotl := newFx(t), newFx(t)
	// This block predates the cut-over. The target name remains blocked across
	// replacement because the private ledger uses name, not UID, to key blocks.
	old := hitl.claimed(web())
	hitl.must(hitl.s.RecordResult(ctx, old.ID, Result{Status: StatusUnknown}))
	replacement := web()
	replacement.UID = "replacement"
	m := hotl.activeMandate(replacement, 2, 60)
	req := hotlReq(hotl.detector(m), m)
	path := filepath.Join(t.TempDir(), "targets.db")
	b, err := hotl.s.Coordinate(ctx, path, clusterUID, "hotl")
	hotl.must(err)
	defer b.Close()
	_, err = b.Claim(ctx, req)
	wantCode(t, err, CodeTargetBlocked)

	a, err := hitl.s.Coordinate(ctx, path, clusterUID, "hitl")
	hitl.must(err)
	defer a.Close()
	_, err = b.Claim(ctx, req)
	wantCode(t, err, CodeTargetBlocked)
	_, err = a.SweepExpired(ctx)
	hitl.must(err)
	_, err = b.Claim(ctx, req)
	wantCode(t, err, CodeTargetBlocked)
	if got, err := hotl.s.Mandate(ctx, m.ID); err != nil || got.Uses != 0 {
		t.Fatalf("blocked claim consumed mandate: %+v, %v", got, err)
	}
	_, err = hotl.s.Coordinate(ctx, path, "other-cluster", "hotl")
	wantCode(t, err, CodeClusterMismatch)
}

func TestCoordinatedClaimsSerializeAndReleaseAfterVerification(t *testing.T) {
	hitl, hotl := newFx(t), newFx(t)
	path := filepath.Join(t.TempDir(), "targets.db")
	a, err := hitl.s.Coordinate(ctx, path, clusterUID, "hitl")
	hitl.must(err)
	defer a.Close()
	b, err := hotl.s.Coordinate(ctx, path, clusterUID, "hotl")
	hotl.must(err)
	defer b.Close()
	p, auth := hitl.authorized(web())
	m := hotl.activeMandate(web(), 2, 60)
	type request struct {
		s *Coordinated
		f *fx
		r ClaimRequest
	}
	type answer struct {
		request
		op  Operation
		err error
	}
	start := make(chan struct{})
	results := make(chan answer, 2)
	for _, v := range []request{{a, hitl, hitlReq(p, auth)}, {b, hotl, hotlReq(hotl.detector(m), m)}} {
		go func(v request) {
			<-start
			op, err := v.s.Claim(ctx, v.r)
			results <- answer{v, op, err}
		}(v)
	}
	close(start)
	winner, loser := <-results, <-results
	if winner.err != nil {
		winner, loser = loser, winner
	}
	winner.f.must(winner.err)
	wantCode(t, loser.err, CodeTargetBlocked)

	winner.f.must(winner.s.RecordResult(ctx, winner.op.ID, Result{Status: StatusAppliedUnverified}))
	_, err = winner.s.SweepExpired(ctx)
	winner.f.must(err)
	_, err = loser.s.Claim(ctx, loser.r)
	wantCode(t, err, CodeTargetBlocked)

	winner.f.clk.Advance(time.Second)
	evidence := winner.f.attestation(winner.op, "verification", "SATISFIED", winner.f.clk.Now())
	winner.f.must(winner.s.RecordAttestation(ctx, evidence))
	winner.f.must(winner.s.MarkVerified(ctx, winner.op.ID, evidence.ID))
	_, err = winner.s.SweepExpired(ctx)
	winner.f.must(err)
	_, err = loser.s.Claim(ctx, loser.r)
	loser.f.must(err)
}
