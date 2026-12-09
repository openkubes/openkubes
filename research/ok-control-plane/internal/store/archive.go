package store

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"errors"
	"io"
	"time"
)

// Archival sets, in export and deletion order (children before parents).
// ap/am are the eligible proposal and mandate ids chosen in the same transaction.
var archiveSets = []struct{ table, where string }{
	{"decisions", `subject_type = 'reconciliation' AND subject_id IN (SELECT id FROM reconciliations WHERE operation_id IN (SELECT id FROM operations WHERE proposal_id IN (SELECT id FROM temp.archive_proposals)))`},
	{"reconciliations", `operation_id IN (SELECT id FROM operations WHERE proposal_id IN (SELECT id FROM temp.archive_proposals))`},
	{"attestations", `operation_id IN (SELECT id FROM operations WHERE proposal_id IN (SELECT id FROM temp.archive_proposals))`},
	{"blocks", `operation_id IN (SELECT id FROM operations WHERE proposal_id IN (SELECT id FROM temp.archive_proposals))`},
	{"operations", `proposal_id IN (SELECT id FROM temp.archive_proposals)`},
	{"authorizations", `proposal_id IN (SELECT id FROM temp.archive_proposals)`},
	{"decisions", `subject_type = 'proposal' AND subject_id IN (SELECT id FROM temp.archive_proposals)`},
	{"proposals", `id IN (SELECT id FROM temp.archive_proposals)`},
	{"decisions", `subject_type = 'mandate' AND subject_id IN (SELECT id FROM temp.archive_mandates)`},
	{"mandates", `id IN (SELECT id FROM temp.archive_mandates)`},
}

// ArchiveTerminal moves finished records created before cutoff out of the
// ledger. In one transaction it selects what is eligible, writes every row to w
// as a signed export (and syncs w if it can), and only then deletes the rows and
// appends an ARCHIVED event naming the export digest. A failed write rolls
// everything back. Events are never deleted.
//
// Eligible: proposals that ended without an operation (REJECTED, EXPIRED,
// SUPERSEDED), or EXECUTED with an operation that is NOT_SUBMITTED, REFUSED,
// VERIFIED or RECONCILED and has no open block; and terminal mandates no
// remaining proposal refers to. Anything UNKNOWN, UNVERIFIED, APPLIED_UNVERIFIED,
// EXECUTING, blocked, pending or active stays.
func (s *SQLite) ArchiveTerminal(ctx context.Context, w io.Writer, cutoff time.Time) (ArchiveResult, error) {
	if s.key == nil {
		return ArchiveResult{}, refuse(CodeNoAuditKey, "no audit signing key is configured")
	}
	res := ArchiveResult{Rows: map[string]int{}}
	err := s.write(ctx, func(tx *sql.Tx) error {
		res.Rows = map[string]int{}
		cut := Timestamp(cutoff)
		for _, q := range []string{
			`DROP TABLE IF EXISTS temp.archive_proposals`, `DROP TABLE IF EXISTS temp.archive_mandates`,
			`CREATE TEMP TABLE archive_proposals (id TEXT PRIMARY KEY)`, `CREATE TEMP TABLE archive_mandates (id TEXT PRIMARY KEY)`,
		} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
		defer func() {
			_, _ = tx.ExecContext(ctx, `DROP TABLE IF EXISTS temp.archive_proposals`)
			_, _ = tx.ExecContext(ctx, `DROP TABLE IF EXISTS temp.archive_mandates`)
		}()
		if _, err := tx.ExecContext(ctx, `INSERT INTO temp.archive_proposals (id)
			SELECT p.id FROM proposals p LEFT JOIN operations o ON o.proposal_id = p.id
			WHERE p.created_at < ? AND (
			  (o.id IS NULL AND p.status IN ('REJECTED', 'EXPIRED', 'SUPERSEDED'))
			  OR (p.status = 'EXECUTED' AND o.status IN ('NOT_SUBMITTED', 'REFUSED', 'VERIFIED', 'RECONCILED')
			      AND NOT EXISTS (SELECT 1 FROM blocks b WHERE b.operation_id = o.id AND b.cleared_at IS NULL)))`, cut); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO temp.archive_mandates (id)
			SELECT m.id FROM mandates m
			WHERE m.created_at < ? AND m.status IN ('REJECTED', 'REVOKED', 'SUSPENDED', 'EXPIRED', 'EXHAUSTED')
			  AND NOT EXISTS (SELECT 1 FROM proposals p WHERE p.mandate_id = m.id AND p.id NOT IN (SELECT id FROM temp.archive_proposals))`, cut); err != nil {
			return err
		}

		var cluster sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT cluster_uid FROM cluster_binding`).Scan(&cluster); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		g := newSigner(w, s.key, s.keyID)
		if err := g.line(map[string]any{"type": "header", "schema": "ok.archive-export/v1", "cluster_uid": nullJSON(cluster),
			"cutoff": cut, "key_id": s.keyID, "exported_at": s.ts()}); err != nil {
			return err
		}
		count := 0
		for _, set := range archiveSets {
			n, err := exportRows(ctx, tx, g, set.table, set.where)
			if err != nil {
				return err
			}
			res.Rows[set.table] += n
			count += n
		}
		digest, err := g.trailer(map[string]any{"count": count})
		if err != nil {
			return err
		}
		res.ExportDigest = digest

		if _, err := tx.ExecContext(ctx, `UPDATE maintenance SET archive_in_progress = 1`); err != nil {
			return err
		}
		for _, set := range archiveSets {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+set.table+` WHERE `+set.where); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE maintenance SET archive_in_progress = 0`); err != nil {
			return err
		}
		counts := map[string]any{}
		for t, n := range res.Rows {
			counts[t] = n
		}
		_, err = s.appendEvent(ctx, tx, Event{Kind: "ARCHIVED", Actor: "system", Payload: map[string]any{
			"cutoff": cut, "export_digest": digest, "rows": counts}})
		return err
	})
	if err != nil {
		return ArchiveResult{}, err
	}
	return res, nil
}

// exportRows writes every row of table matching where as {"type":"row",...}.
func exportRows(ctx context.Context, tx *sql.Tx, g *signer, table, where string) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT * FROM `+table+` WHERE `+where+` ORDER BY rowid`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return 0, err
	}
	n := 0
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return n, err
		}
		row := map[string]any{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			row[c] = vals[i]
		}
		if err := g.line(map[string]any{"type": "row", "table": table, "row": row}); err != nil {
			return n, err
		}
		n++
	}
	return n, rows.Err()
}

// VerifyArchiveExport checks an archive export offline (canonical lines,
// signature, row count) and returns the rows per table.
func VerifyArchiveExport(data []byte, pub ed25519.PublicKey) (map[string]int, error) {
	_, body, _, err := readSigned(data, pub, "ok.archive-export/v1")
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, r := range body {
		t, ok := r["table"].(string)
		if r["type"] != "row" || !ok {
			return nil, errors.New("store: export invalid: body line is not a table row")
		}
		out[t]++
	}
	return out, nil
}
