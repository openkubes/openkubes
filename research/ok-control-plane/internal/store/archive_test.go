package store

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"testing"
	"time"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// archiveFixture builds one record of every kind; it returns ids that must stay.
func archiveFixture(f *fx) (keep []string) {
	verified := f.claimed(tgt("verified"))
	f.must(f.s.RecordResult(ctx, verified.ID, Result{Status: StatusAppliedUnverified}))
	f.clk.Advance(time.Second)
	a := f.attestation(verified, "verification", "SATISFIED", f.clk.Now())
	f.must(f.s.RecordAttestation(ctx, a))
	f.must(f.s.MarkVerified(ctx, verified.ID, a.ID))

	refused := f.claimed(tgt("refused"))
	f.must(f.s.RecordResult(ctx, refused.ID, Result{Status: StatusRefused}))

	rejected := f.proposal(tgt("rejected"))
	f.must(f.decide("proposal", rejected.ID, rejected.Digest, rejected.ReviewDigest, "reject", "alice"))

	// A finished mandate whose only operation was refused.
	done := f.activeMandate(tgt("mandated"), 1, 60)
	op, err := f.s.Claim(ctx, hotlReq(f.detector(done), done))
	f.must(err)
	f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusRefused}))

	// Must stay: UNKNOWN (blocked) under a now SUSPENDED mandate, applied but
	// unverified, pending, and executing.
	suspended := f.activeMandate(tgt("unknown"), 3, 60)
	unknown, err := f.s.Claim(ctx, hotlReq(f.detector(suspended), suspended))
	f.must(err)
	f.must(f.s.RecordResult(ctx, unknown.ID, Result{Status: StatusUnknown}))
	applied := f.claimed(tgt("applied"))
	f.must(f.s.RecordResult(ctx, applied.ID, Result{Status: StatusAppliedUnverified}))
	pending := f.proposal(tgt("pending"))
	executing := f.claimed(tgt("executing"))
	return []string{unknown.ID, unknown.ProposalID, suspended.ID, applied.ID, pending.ID, executing.ID}
}

func TestArchiveTerminal(t *testing.T) {
	f := newFx(t)
	keep := archiveFixture(f)
	f.clk.Advance(100 * 24 * time.Hour)

	var out bytes.Buffer
	res, err := f.s.ArchiveTerminal(ctx, &out, f.clk.Now().Add(-90*24*time.Hour))
	f.must(err)
	want := map[string]int{"proposals": 4, "operations": 3, "authorizations": 2, "blocks": 3, "attestations": 1, "decisions": 4, "mandates": 1, "reconciliations": 0}
	for table, n := range want {
		if res.Rows[table] != n {
			t.Fatalf("archived %d %s, want %d (all: %v)", res.Rows[table], table, n, res.Rows)
		}
	}
	got, err := VerifyArchiveExport(out.Bytes(), testKey.Public().(ed25519.PublicKey))
	f.must(err)
	for table, n := range want {
		if got[table] != n {
			t.Fatalf("export holds %d %s rows, want %d", got[table], table, n)
		}
	}
	for _, id := range keep {
		if f.q(`SELECT (SELECT count(*) FROM proposals WHERE id = ?1) + (SELECT count(*) FROM operations WHERE id = ?1) + (SELECT count(*) FROM mandates WHERE id = ?1)`, id) != "1" {
			t.Fatalf("%s was archived but must stay", id)
		}
	}
	if f.q(`SELECT count(*) FROM blocks WHERE cleared_at IS NULL`) != "3" {
		t.Fatal("open blocks changed")
	}
	if f.q(`SELECT archive_in_progress FROM maintenance`) != "0" {
		t.Fatal("archive flag left set")
	}
	if f.q(`SELECT count(*) FROM pragma_foreign_key_check`) != "0" {
		t.Fatal("archival left dangling references")
	}
	if f.q(`SELECT count(*) FROM events WHERE kind = 'ARCHIVED'`) != "1" {
		t.Fatal("no ARCHIVED event")
	}
	if f.q(`SELECT json_extract(payload, '$.export_digest') FROM events WHERE kind = 'ARCHIVED'`) != res.ExportDigest {
		t.Fatal("ARCHIVED event does not name the export digest")
	}
	f.must(f.s.VerifyChain(ctx, 0))

	// The ledger keeps working: the archived target can be changed again.
	f.must2(f.s.AcquireLease(ctx, "hitl", "exec-1", time.Hour))
	f.claimed(tgt("verified"))
}

func TestArchiveKeepsRecentRecords(t *testing.T) {
	f := newFx(t)
	archiveFixture(f)
	res, err := f.s.ArchiveTerminal(ctx, &bytes.Buffer{}, f.clk.Now().Add(-90*24*time.Hour))
	f.must(err)
	for table, n := range res.Rows {
		if n != 0 {
			t.Fatalf("archived %d recent %s", n, table)
		}
	}
}

func TestArchiveRollsBackWhenTheExportFails(t *testing.T) {
	f := newFx(t)
	archiveFixture(f)
	f.clk.Advance(100 * 24 * time.Hour)
	before := f.snapshot()
	if _, err := f.s.ArchiveTerminal(ctx, failingWriter{}, f.clk.Now()); err == nil {
		t.Fatal("archival succeeded without an export")
	}
	if after := f.snapshot(); after != before {
		t.Fatalf("failed archival changed the ledger:\n%s\n%s", before, after)
	}
	nokey, err := Open(ctx, Options{Path: f.path, Now: f.clk.Now})
	f.must(err)
	defer nokey.Close()
	_, err = nokey.ArchiveTerminal(ctx, &bytes.Buffer{}, f.clk.Now())
	wantCode(t, err, CodeNoAuditKey)
}

// A finished-looking operation whose block is still open (a state the store
// itself never writes) stays, and archival of everything else still succeeds.
func TestArchiveKeepsAnythingStillBlocked(t *testing.T) {
	f := newFx(t)
	op := f.claimed(web())
	f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusAppliedUnverified}))
	if _, err := f.s.db.ExecContext(ctx, `UPDATE operations SET status = 'VERIFIED' WHERE id = ?`, op.ID); err != nil {
		t.Fatal(err)
	}
	f.clk.Advance(100 * 24 * time.Hour)
	res, err := f.s.ArchiveTerminal(ctx, &bytes.Buffer{}, f.clk.Now())
	f.must(err)
	if res.Rows["operations"] != 0 || f.q(`SELECT count(*) FROM blocks WHERE cleared_at IS NULL`) != "1" {
		t.Fatalf("archived a blocked operation: %v", res.Rows)
	}
}
