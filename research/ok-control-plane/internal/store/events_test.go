package store

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"openkubes.org/research/ok-control-plane/internal/jcs"
)

func TestChainCoversEveryChange(t *testing.T) {
	f := newFx(t)
	op := f.claimed(web())
	f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusRefused}))
	f.must(f.s.VerifyChain(ctx, 0))
	kinds := f.q(`SELECT group_concat(kind, ',') FROM (SELECT kind FROM events ORDER BY seq)`)
	want := "CLUSTER_BOUND,POLICY_LOADED,POLICY_ACTIVATED,PROPOSED,DECIDED,AUTHORIZED,EXECUTING,RESULT"
	if kinds != want {
		t.Fatalf("events %s, want %s", kinds, want)
	}
	if got := f.q(`SELECT proposal_id || '/' || operation_id FROM events WHERE kind = 'EXECUTING'`); got != op.ProposalID+"/"+op.ID {
		t.Fatalf("EXECUTING event references %s", got)
	}
}

// tamper drops the append-only guard the way an attacker with file access could.
func tamper(t *testing.T, s *SQLite, stmts ...string) {
	t.Helper()
	for _, q := range append([]string{`DROP TRIGGER events_no_update`, `DROP TRIGGER events_no_delete`}, stmts...) {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// rehash rewrites one event and recomputes its own hash, as an attacker who
// knows the scheme would; only the next event's link can catch it.
func rehash(t *testing.T, s *SQLite, seq int64) {
	t.Helper()
	tamper(t, s)
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+` FROM events WHERE seq = ?`, seq)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := scanEvents(rows)
	if err != nil || len(evs) != 1 {
		t.Fatalf("event %d: %v", seq, err)
	}
	e := evs[0]
	e.actor = "someone-else"
	h, err := chainHash(e.prevHash, e.hashInput())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE events SET actor = ?, hash = ? WHERE seq = ?`, e.actor, h, seq); err != nil {
		t.Fatal(err)
	}
}

func TestChainDetectsARehashedEvent(t *testing.T) {
	f := newFx(t)
	f.claimed(web())
	rehash(t, f.s, 4)
	if err := f.s.VerifyChain(ctx, 0); !errors.Is(err, ErrChainBroken) {
		t.Fatalf("a rehashed event passed: %v", err)
	}
}

func TestChainDetectsTampering(t *testing.T) {
	for name, stmt := range map[string]string{
		"payload edited":   `UPDATE events SET payload = '{"status":"VERIFIED"}' WHERE kind = 'RESULT'`,
		"event removed":    `DELETE FROM events WHERE seq = 3`,
		"tail truncated":   `DELETE FROM events WHERE seq = (SELECT max(seq) FROM events)`,
		"events reordered": `UPDATE events SET seq = seq + 100 WHERE seq = 2`,
		"actor rewritten":  `UPDATE events SET actor = 'someone-else' WHERE seq = 4`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFx(t)
			op := f.claimed(web())
			f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusRefused}))
			tamper(t, f.s, stmt)
			if err := f.s.VerifyChain(ctx, 0); !errors.Is(err, ErrChainBroken) {
				t.Fatalf("VerifyChain: %v", err)
			}
			if err := f.s.ExportAudit(ctx, &bytes.Buffer{}, 1, 100); !errors.Is(err, ErrChainBroken) {
				t.Fatalf("export of a broken chain: %v", err)
			}
			f.s.Close()
			if _, err := Open(ctx, Options{Path: f.path, Now: f.clk.Now}); !errors.Is(err, ErrChainBroken) {
				t.Fatalf("a ledger with a broken chain opened: %v", err)
			}
		})
	}
}

// The lab disabled itself for good past 256 proposals or 4096 events (L-10,
// audit S8). Here a ledger far beyond both keeps working and reopens, and the
// windowed startup check links into the older part of the chain.
func TestNoCapacityCap(t *testing.T) {
	if testing.Short() {
		t.Skip("long")
	}
	f := newFx(t)
	for i := 0; i < 300; i++ {
		op := f.claimed(tgt(fmt.Sprintf("app-%d", i)))
		f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusRefused, Reason: "409"}))
	}
	f.must(f.s.write(ctx, func(tx *sql.Tx) error {
		for i := 0; i < startupChainWindow; i++ {
			if _, err := f.s.appendEvent(ctx, tx, Event{Kind: "NOTE", Actor: "test", Payload: map[string]any{"i": i}}); err != nil {
				return err
			}
		}
		return nil
	}))
	f.must(f.s.Close())
	s := open(t, f.path, f.clk)
	f.s = s
	var n int
	f.must(s.db.QueryRowContext(ctx, `SELECT count(*) FROM events`).Scan(&n))
	if n <= startupChainWindow {
		t.Fatalf("only %d events", n)
	}
	op := f.claimed(web())
	f.must(s.RecordResult(ctx, op.ID, Result{Status: StatusRefused}))
	f.must(s.VerifyChain(ctx, 0))

	// The window anchor matters: break an event just before the window and the
	// startup check (window only) still passes, but the full check fails.
	tamper(t, s, `UPDATE events SET actor = 'x' WHERE seq = 10`)
	f.must(s.VerifyChain(ctx, startupChainWindow))
	if err := s.VerifyChain(ctx, 0); !errors.Is(err, ErrChainBroken) {
		t.Fatalf("full verification missed an old modification: %v", err)
	}
}

func TestAuditExport(t *testing.T) {
	f := newFx(t)
	for i := 0; i < 3; i++ {
		op := f.claimed(tgt(fmt.Sprintf("app-%d", i)))
		f.must(f.s.RecordResult(ctx, op.ID, Result{Status: StatusRefused}))
	}
	total := f.q(`SELECT max(seq) FROM events`)
	var all bytes.Buffer
	f.must(f.s.ExportAudit(ctx, &all, 1, 1<<40))
	n, err := VerifyAuditExport(all.Bytes(), testKey.Public().(ed25519.PublicKey))
	f.must(err)
	if fmt.Sprint(n) != total {
		t.Fatalf("exported %d of %s events", n, total)
	}

	var part bytes.Buffer
	f.must(f.s.ExportAudit(ctx, &part, 5, 9))
	if n, err := VerifyAuditExport(part.Bytes(), testKey.Public().(ed25519.PublicKey)); err != nil || n != 5 {
		t.Fatalf("partial export: %d %v", n, err)
	}

	other := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, ed25519.SeedSize))
	if _, err := VerifyAuditExport(all.Bytes(), other.Public().(ed25519.PublicKey)); err == nil {
		t.Fatal("export verified with another key")
	}
	edited := bytes.Replace(all.Bytes(), []byte(`"REFUSED"`), []byte(`"VERIFIED"`), 1)
	if _, err := VerifyAuditExport(edited, testKey.Public().(ed25519.PublicKey)); err == nil {
		t.Fatal("edited export verified")
	}
	lines := strings.SplitAfter(all.String(), "\n")
	dropped := strings.Join(append(append([]string{}, lines[:3]...), lines[4:]...), "")
	if _, err := VerifyAuditExport([]byte(dropped), testKey.Public().(ed25519.PublicKey)); err == nil {
		t.Fatal("export with a dropped line verified")
	}

	// Re-signed with the right key after an edit: only the chain catches it.
	forged := []byte(strings.Join(lines[:len(lines)-2], ""))
	forged = bytes.Replace(forged, []byte(`"REFUSED"`), []byte(`"VERIFIED"`), 1)
	forged = append(forged, resign(t, forged, lines[len(lines)-2])...)
	if _, err := VerifyAuditExport(forged, testKey.Public().(ed25519.PublicKey)); err == nil {
		t.Fatal("re-signed edited export verified")
	}

	err = f.s.ExportAudit(ctx, &bytes.Buffer{}, 0, 3)
	wantCode(t, err, CodeBadRequest)
	nokey, err := Open(ctx, Options{Path: f.path, Now: f.clk.Now})
	f.must(err)
	defer nokey.Close()
	wantCode(t, nokey.ExportAudit(ctx, &bytes.Buffer{}, 1, 3), CodeNoAuditKey)
}

func TestEventsFromTwoHandlesStayChained(t *testing.T) {
	f := newFx(t)
	other := open(t, f.path, f.clk)
	errs := make(chan error, 400)
	for _, s := range []*SQLite{f.s, other} {
		for g := 0; g < 4; g++ {
			go func(s *SQLite) {
				for i := 0; i < 50; i++ {
					_, err := s.AppendEvent(ctx, Event{Kind: "NOTE", Actor: "test", Payload: map[string]any{"i": i}})
					errs <- err
				}
			}(s)
		}
	}
	for i := 0; i < 400; i++ {
		f.must(<-errs)
	}
	f.must(f.s.VerifyChain(ctx, 0))
	f.must(other.VerifyChain(ctx, 0))
}

// resign builds a valid trailer for body, copying count and last_hash from old.
func resign(t *testing.T, body []byte, old string) []byte {
	t.Helper()
	var tr map[string]any
	if err := json.Unmarshal([]byte(old), &tr); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	tr["signature"] = base64.StdEncoding.EncodeToString(ed25519.Sign(testKey, sum[:]))
	raw, _ := json.Marshal(tr)
	c, err := jcs.Canonicalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return append(c, '\n')
}
