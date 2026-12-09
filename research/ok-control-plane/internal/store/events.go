package store

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"

	"openkubes.org/research/ok-control-plane/internal/jcs"
)

// zeroHash is the prev_hash of the first event.
const zeroHash = "0000000000000000000000000000000000000000000000000000000000000000"

// eventRow is one events row as stored.
type eventRow struct {
	seq                                      int64
	at, kind, actor                          string
	proposalID, mandateID, authID, operation sql.NullString
	payload, prevHash, hash                  string
}

func nullJSON(n sql.NullString) any {
	if !n.Valid {
		return nil
	}
	return n.String
}

// hashInput is the canonical event without its hash; the chain covers seq, so
// reordering or renumbering breaks it.
func (e eventRow) hashInput() map[string]any {
	return map[string]any{
		"seq": e.seq, "at": e.at, "kind": e.kind, "actor": e.actor,
		"proposal_id": nullJSON(e.proposalID), "mandate_id": nullJSON(e.mandateID),
		"authorization_id": nullJSON(e.authID), "operation_id": nullJSON(e.operation),
		"payload": json.RawMessage(e.payload), "prev_hash": e.prevHash,
	}
}

// chainHash is sha256(prev_hash || JCS(row without hash)).
func chainHash(prevHash string, row map[string]any) (string, error) {
	raw, err := json.Marshal(row)
	if err != nil {
		return "", err
	}
	c, err := jcs.Canonicalize(raw)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(append([]byte(prevHash), c...))
	return hex.EncodeToString(sum[:]), nil
}

func ns(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// appendEvent appends one event inside tx. BEGIN IMMEDIATE serializes writers,
// so the chain tip read here cannot move before commit.
func (s *SQLite) appendEvent(ctx context.Context, tx *sql.Tx, e Event) (int64, error) {
	if e.Kind == "" || e.Actor == "" {
		return 0, refuse(CodeBadRequest, "an event needs a kind and an actor")
	}
	payload := e.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	canon, err := jcs.Canonicalize(raw)
	if err != nil {
		return 0, err
	}
	row := eventRow{seq: 1, at: s.ts(), kind: e.Kind, actor: e.Actor, proposalID: ns(e.ProposalID), mandateID: ns(e.MandateID),
		authID: ns(e.AuthorizationID), operation: ns(e.OperationID), payload: string(canon), prevHash: zeroHash}
	var last int64
	var lastHash string
	err = tx.QueryRowContext(ctx, `SELECT seq, hash FROM events ORDER BY seq DESC LIMIT 1`).Scan(&last, &lastHash)
	switch {
	case err == nil:
		row.seq, row.prevHash = last+1, lastHash
	case !errors.Is(err, sql.ErrNoRows):
		return 0, err
	}
	h, err := chainHash(row.prevHash, row.hashInput())
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO events (seq, at, kind, actor, proposal_id, mandate_id, authorization_id, operation_id, payload, prev_hash, hash)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, row.seq, row.at, row.kind, row.actor, row.proposalID, row.mandateID, row.authID, row.operation,
		row.payload, row.prevHash, h); err != nil {
		return 0, err
	}
	return row.seq, nil
}

// AppendEvent appends one event in its own transaction (for engine events that
// accompany no ledger change, such as a stop request).
func (s *SQLite) AppendEvent(ctx context.Context, e Event) (int64, error) {
	var seq int64
	err := s.write(ctx, func(tx *sql.Tx) error {
		var err error
		seq, err = s.appendEvent(ctx, tx, e)
		return err
	})
	return seq, err
}

func scanEvents(rows *sql.Rows) ([]eventRow, error) {
	defer rows.Close()
	var out []eventRow
	for rows.Next() {
		var e eventRow
		if err := rows.Scan(&e.seq, &e.at, &e.kind, &e.actor, &e.proposalID, &e.mandateID, &e.authID, &e.operation, &e.payload, &e.prevHash, &e.hash); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

const eventColumns = `seq, at, kind, actor, proposal_id, mandate_id, authorization_id, operation_id, payload, prev_hash, hash`

// verifyChain checks the newest lastN events (all when lastN <= 0): every hash,
// every link, contiguous seq, the link into the window, and that the newest
// event is the newest one ever written (sqlite_sequence), so a truncated tail is
// detected too.
func verifyChain(ctx context.Context, tx *sql.Tx, lastN int) error {
	var maxSeq, count int64
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(seq), 0), count(*) FROM events`).Scan(&maxSeq, &count); err != nil {
		return err
	}
	var highWater int64
	err := tx.QueryRowContext(ctx, `SELECT seq FROM sqlite_sequence WHERE name = 'events'`).Scan(&highWater)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if highWater != maxSeq || count != maxSeq {
		return fmt.Errorf("%w: %d events, newest seq %d, highest seq ever written %d", ErrChainBroken, count, maxSeq, highWater)
	}
	from := int64(1)
	if lastN > 0 && maxSeq > int64(lastN) {
		from = maxSeq - int64(lastN) + 1
	}
	prev := zeroHash
	if from > 1 {
		if err := tx.QueryRowContext(ctx, `SELECT hash FROM events WHERE seq = ?`, from-1).Scan(&prev); err != nil {
			return fmt.Errorf("%w: event %d before the verified window: %v", ErrChainBroken, from-1, err)
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+eventColumns+` FROM events WHERE seq >= ? ORDER BY seq`, from)
	if err != nil {
		return err
	}
	events, err := scanEvents(rows)
	if err != nil {
		return err
	}
	want := from
	for _, e := range events {
		if e.seq != want {
			return fmt.Errorf("%w: expected seq %d, found %d", ErrChainBroken, want, e.seq)
		}
		if e.prevHash != prev {
			return fmt.Errorf("%w: event %d does not link to its predecessor", ErrChainBroken, e.seq)
		}
		h, err := chainHash(e.prevHash, e.hashInput())
		if err != nil {
			return fmt.Errorf("%w: event %d: %v", ErrChainBroken, e.seq, err)
		}
		if h != e.hash {
			return fmt.Errorf("%w: event %d was modified", ErrChainBroken, e.seq)
		}
		prev, want = e.hash, want+1
	}
	return nil
}

// VerifyChain verifies the newest lastN events, or all when lastN <= 0.
func (s *SQLite) VerifyChain(ctx context.Context, lastN int) error {
	return s.read(ctx, func(tx *sql.Tx) error { return verifyChain(ctx, tx, lastN) })
}

// signer writes canonical JSONL lines and signs everything before the trailer.
type signer struct {
	w      io.Writer
	body   hash.Hash // covers header and body lines: what the trailer signs
	all    hash.Hash // covers every byte: the export digest
	key    ed25519.PrivateKey
	keyID  string
	failed error
}

func newSigner(w io.Writer, key ed25519.PrivateKey, keyID string) *signer {
	return &signer{w: w, body: sha256.New(), all: sha256.New(), key: key, keyID: keyID}
}

func (g *signer) line(v map[string]any) error {
	if g.failed != nil {
		return g.failed
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c, err := jcs.Canonicalize(raw)
	if err != nil {
		return err
	}
	c = append(c, '\n')
	g.body.Write(c)
	g.all.Write(c)
	if _, err := g.w.Write(c); err != nil {
		g.failed = fmt.Errorf("store: write export: %w", err)
	}
	return g.failed
}

func (g *signer) trailer(fields map[string]any) (string, error) {
	sig := ed25519.Sign(g.key, g.body.Sum(nil))
	fields["type"] = "trailer"
	fields["key_id"] = g.keyID
	fields["signature"] = base64.StdEncoding.EncodeToString(sig)
	raw, err := json.Marshal(fields)
	if err != nil {
		return "", err
	}
	c, err := jcs.Canonicalize(raw)
	if err != nil {
		return "", err
	}
	c = append(c, '\n')
	g.all.Write(c)
	if _, err := g.w.Write(c); err != nil {
		return "", fmt.Errorf("store: write export: %w", err)
	}
	if f, ok := g.w.(interface{ Sync() error }); ok {
		if err := f.Sync(); err != nil {
			return "", fmt.Errorf("store: sync export: %w", err)
		}
	}
	return hex.EncodeToString(g.all.Sum(nil)), nil
}

// ExportAudit writes events fromSeq..toSeq (clamped to the newest) as signed
// JSONL: a header, one canonical line per event, and a trailer whose Ed25519
// signature covers sha256 of every byte before it. The whole chain is verified
// first; a broken chain is never exported as if it were sound.
func (s *SQLite) ExportAudit(ctx context.Context, w io.Writer, fromSeq, toSeq int64) error {
	if s.key == nil {
		return refuse(CodeNoAuditKey, "no audit signing key is configured")
	}
	if fromSeq < 1 || toSeq < fromSeq {
		return refuse(CodeBadRequest, "invalid range %d..%d", fromSeq, toSeq)
	}
	return s.read(ctx, func(tx *sql.Tx) error {
		if err := verifyChain(ctx, tx, 0); err != nil {
			return err
		}
		var cluster sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT cluster_uid FROM cluster_binding`).Scan(&cluster); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		first := zeroHash
		if fromSeq > 1 {
			err := tx.QueryRowContext(ctx, `SELECT hash FROM events WHERE seq = ?`, fromSeq-1).Scan(&first)
			if errors.Is(err, sql.ErrNoRows) {
				return refuse(CodeBadRequest, "no event %d", fromSeq-1)
			}
			if err != nil {
				return err
			}
		}
		rows, err := tx.QueryContext(ctx, `SELECT `+eventColumns+` FROM events WHERE seq BETWEEN ? AND ? ORDER BY seq`, fromSeq, toSeq)
		if err != nil {
			return err
		}
		events, err := scanEvents(rows)
		if err != nil {
			return err
		}
		g := newSigner(w, s.key, s.keyID)
		if err := g.line(map[string]any{"type": "header", "schema": "ok.audit-export/v1", "cluster_uid": nullJSON(cluster),
			"from_seq": fromSeq, "to_seq": toSeq, "first_prev_hash": first, "key_id": s.keyID, "exported_at": s.ts()}); err != nil {
			return err
		}
		last := first
		for _, e := range events {
			row := e.hashInput()
			row["type"], row["hash"] = "event", e.hash
			if err := g.line(row); err != nil {
				return err
			}
			last = e.hash
		}
		_, err = g.trailer(map[string]any{"count": len(events), "last_hash": last})
		return err
	})
}

// readSigned parses a signed JSONL export: every line canonical, header first,
// trailer last, and a valid signature over the bytes before the trailer.
func readSigned(data []byte, pub ed25519.PublicKey, schema string) (header map[string]any, body []map[string]any, trailer map[string]any, err error) {
	bad := func(format string, args ...any) error {
		return fmt.Errorf("store: export invalid: "+format, args...)
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		return nil, nil, nil, bad("does not end with a newline")
	}
	lines := bytes.SplitAfter(data, []byte("\n"))
	lines = lines[:len(lines)-1] // SplitAfter leaves an empty tail
	if len(lines) < 2 {
		return nil, nil, nil, bad("needs a header and a trailer")
	}
	parsed := make([]map[string]any, len(lines))
	for i, l := range lines {
		c, err := jcs.Canonicalize(l[:len(l)-1])
		if err != nil || !bytes.Equal(c, l[:len(l)-1]) {
			return nil, nil, nil, bad("line %d is not canonical JSON", i+1)
		}
		dec := json.NewDecoder(bytes.NewReader(c))
		dec.UseNumber()
		if err := dec.Decode(&parsed[i]); err != nil {
			return nil, nil, nil, bad("line %d: %v", i+1, err)
		}
	}
	header, trailer = parsed[0], parsed[len(parsed)-1]
	if header["type"] != "header" || header["schema"] != schema {
		return nil, nil, nil, bad("first line is not a %s header", schema)
	}
	if trailer["type"] != "trailer" {
		return nil, nil, nil, bad("last line is not a trailer")
	}
	sig, err := base64.StdEncoding.DecodeString(fmt.Sprint(trailer["signature"]))
	if err != nil {
		return nil, nil, nil, bad("signature: %v", err)
	}
	signed := sha256.Sum256(data[:len(data)-len(lines[len(lines)-1])])
	if !ed25519.Verify(pub, signed[:], sig) {
		return nil, nil, nil, bad("signature does not verify")
	}
	if trailer["key_id"] != header["key_id"] {
		return nil, nil, nil, bad("header and trailer name different keys")
	}
	body = parsed[1 : len(parsed)-1]
	if n, err := trailer["count"].(json.Number).Int64(); err != nil || n != int64(len(body)) {
		return nil, nil, nil, bad("trailer count does not match %d lines", len(body))
	}
	return header, body, trailer, nil
}

// VerifyAuditExport checks an audit export offline: canonical lines, the
// signature, contiguous seq from from_seq, and every chain hash and link starting
// at first_prev_hash. It returns the number of events.
func VerifyAuditExport(data []byte, pub ed25519.PublicKey) (int, error) {
	header, body, trailer, err := readSigned(data, pub, "ok.audit-export/v1")
	if err != nil {
		return 0, err
	}
	seq, err := header["from_seq"].(json.Number).Int64()
	if err != nil {
		return 0, fmt.Errorf("store: export invalid: from_seq: %v", err)
	}
	prev, _ := header["first_prev_hash"].(string)
	for _, e := range body {
		if e["type"] != "event" {
			return 0, fmt.Errorf("store: export invalid: body line of type %v", e["type"])
		}
		if n, err := e["seq"].(json.Number).Int64(); err != nil || n != seq {
			return 0, fmt.Errorf("store: export invalid: expected seq %d", seq)
		}
		if e["prev_hash"] != prev {
			return 0, fmt.Errorf("store: export invalid: event %d does not link to its predecessor", seq)
		}
		stored, _ := e["hash"].(string)
		delete(e, "type")
		delete(e, "hash")
		h, err := chainHash(prev, e)
		if err != nil {
			return 0, err
		}
		if h != stored {
			return 0, fmt.Errorf("store: export invalid: event %d hash does not match its content", seq)
		}
		prev, seq = stored, seq+1
	}
	if trailer["last_hash"] != prev {
		return 0, errors.New("store: export invalid: trailer last_hash does not match")
	}
	return len(body), nil
}
