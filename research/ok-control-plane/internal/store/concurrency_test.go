package store

import (
	"sync"
	"testing"
	"time"
)

// race runs fns at the same time, each on its own store handle (separate
// connection pools on one file, like separate processes), and returns errors.
func race(fns ...func() error) []error {
	errs := make([]error, len(fns))
	var start, done sync.WaitGroup
	start.Add(1)
	for i, fn := range fns {
		done.Add(1)
		go func(i int, fn func() error) {
			defer done.Done()
			start.Wait()
			errs[i] = fn()
		}(i, fn)
	}
	start.Done()
	done.Wait()
	return errs
}

func handles(t *testing.T, f *fx, n int) []*SQLite {
	hs := []*SQLite{f.s}
	for len(hs) < n {
		hs = append(hs, open(t, f.path, f.clk))
	}
	return hs
}

func successes(t *testing.T, errs []error) int {
	t.Helper()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case RefusalCode(err) == "":
			t.Fatalf("infrastructure error under contention: %v", err)
		}
	}
	return ok
}

func TestConcurrentClaimsOfOneAuthorization(t *testing.T) {
	f := newFx(t)
	p, a := f.authorized(web())
	hs := handles(t, f, 4)
	var fns []func() error
	for i := 0; i < 16; i++ {
		s := hs[i%len(hs)]
		fns = append(fns, func() error { _, err := s.Claim(ctx, hitlReq(p, a)); return err })
	}
	if n := successes(t, race(fns...)); n != 1 {
		t.Fatalf("%d claims succeeded, want exactly 1", n)
	}
	if got := f.q(`SELECT count(*) FROM operations`); got != "1" {
		t.Fatalf("%s operations", got)
	}
}

func TestConcurrentClaimsOnOneTarget(t *testing.T) {
	f := newFx(t)
	hs := handles(t, f, 4)
	var fns []func() error
	for i := 0; i < 8; i++ {
		p, a := f.authorized(web())
		s := hs[i%len(hs)]
		fns = append(fns, func() error { _, err := s.Claim(ctx, hitlReq(p, a)); return err })
	}
	errs := race(fns...)
	if n := successes(t, errs); n != 1 {
		t.Fatalf("%d claims on one target succeeded, want exactly 1", n)
	}
	for _, err := range errs {
		if err != nil && RefusalCode(err) != CodeTargetBlocked {
			t.Fatalf("losing claim refused with %v, want TARGET_BLOCKED", err)
		}
	}
}

// A revocation and a claim racing: exactly one of them wins, never both.
func TestRevocationRacesClaim(t *testing.T) {
	f := newFx(t)
	hs := handles(t, f, 2)
	wins := map[string]int{}
	for i := 0; i < 40; i++ {
		p, a := f.authorized(tgt("app-" + NewID()[:8]))
		// Stagger by up to 2 ms in alternating directions so both orders occur,
		// with true contention in between.
		lag := time.Duration(i%5) * 500 * time.Microsecond
		claimLag, revokeLag := lag, time.Duration(0)
		if i%2 == 1 {
			claimLag, revokeLag = 0, lag
		}
		errs := race(
			func() error { time.Sleep(claimLag); _, err := hs[0].Claim(ctx, hitlReq(p, a)); return err },
			func() error { time.Sleep(revokeLag); return hs[1].RevokeAuthorization(ctx, a.ID, human("carol")) },
		)
		claimed, revoked := errs[0] == nil, errs[1] == nil
		if claimed == revoked {
			t.Fatalf("round %d: claim=%v revoke=%v (%v, %v)", i, errs[0], errs[1], errs[0], errs[1])
		}
		if claimed {
			wins["claim"]++
			if got := f.q(`SELECT status FROM authorizations WHERE id = ?`, a.ID); got != "CONSUMED" {
				t.Fatalf("claimed authorization is %s", got)
			}
		} else {
			wins["revoke"]++
			wantCode(t, errs[0], CodeAuthorizationState)
			if got := f.q(`SELECT count(*) FROM operations WHERE proposal_id = ?`, p.ID); got != "0" {
				t.Fatal("an operation exists for a revoked authorization")
			}
		}
	}
	if wins["claim"] == 0 || wins["revoke"] == 0 {
		t.Fatalf("only one order was exercised: %v", wins)
	}
	t.Logf("wins: %v", wins)
}

func TestConcurrentMandateClaims(t *testing.T) {
	f := newFx(t)
	m := f.activeMandate(web(), 10, 60)
	hs := handles(t, f, 4)
	var fns []func() error
	for i := 0; i < 8; i++ {
		p := f.detector(m)
		s := hs[i%len(hs)]
		fns = append(fns, func() error { _, err := s.Claim(ctx, hotlReq(p, m)); return err })
	}
	if n := successes(t, race(fns...)); n != 1 {
		t.Fatalf("%d mandate claims succeeded, want 1", n)
	}
	if got, _ := f.s.Mandate(ctx, m.ID); got.Uses != 1 {
		t.Fatalf("mandate counted %d uses", got.Uses)
	}
}
