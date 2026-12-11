package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
)

// Coordinated keeps authority, events and attestations in the tier's ledger.
// A small shared SQLite database serializes claims against both ledgers. It
// must be the same file on a local filesystem mounted by both executors.
type Coordinated struct {
	*SQLite
	coord   *sql.DB
	profile string
}

var _ Store = (*Coordinated)(nil)

// Coordinate imports existing blocks and enrolls this ledger for cross-tier
// claims. Neither tier can claim until both ledgers have enrolled.
func (s *SQLite) Coordinate(ctx context.Context, path, clusterUID, profile string) (*Coordinated, error) {
	if path == "" || clusterUID == "" || (profile != "hitl" && profile != "hotl") {
		return nil, fmt.Errorf("target coordination requires a database path, cluster UID and HITL or HOTL profile")
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	opts := url.Values{"_txlock": {"immediate"}, "_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(FULL)"}}
	db, err := sql.Open("sqlite", "file:"+path+"?"+opts.Encode())
	if err != nil {
		return nil, err
	}
	c := &Coordinated{SQLite: s, coord: db, profile: profile}
	if err := c.coordinate(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			CREATE TABLE IF NOT EXISTS configuration (id INTEGER PRIMARY KEY CHECK (id = 1), cluster_uid TEXT NOT NULL);
			CREATE TABLE IF NOT EXISTS enrolled (profile TEXT PRIMARY KEY CHECK (profile IN ('hitl', 'hotl')));
			CREATE TABLE IF NOT EXISTS held_targets (
				namespace TEXT NOT NULL, kind TEXT NOT NULL, name TEXT NOT NULL,
				profile TEXT NOT NULL, proposal_id TEXT NOT NULL,
				PRIMARY KEY (namespace, kind, name, profile, proposal_id)
			);
		`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO configuration VALUES (1, ?)`, clusterUID); err != nil {
			return err
		}
		var bound string
		if err := tx.QueryRowContext(ctx, `SELECT cluster_uid FROM configuration WHERE id = 1`).Scan(&bound); err != nil {
			return err
		}
		if bound != clusterUID {
			return refuse(CodeClusterMismatch, "target coordination belongs to cluster %s", bound)
		}
		if err := c.refresh(ctx, tx); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO enrolled VALUES (?)`, profile)
		return err
	}); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("target coordination: %w", err)
	}
	return c, nil
}

func (c *Coordinated) Close() error { return errors.Join(c.coord.Close(), c.SQLite.Close()) }

func (c *Coordinated) coordinate(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := c.coord.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// refresh replaces only this tier's reservations with its current open
// blocks. Every local claim goes through the coordinator transaction, so the
// snapshot cannot miss a concurrently committed claim. A reservation without
// a local operation is safe to remove: the second claim phase checks it again.
func (c *Coordinated) refresh(ctx context.Context, tx *sql.Tx) error {
	var held []struct{ namespace, kind, name, proposal string }
	if err := c.SQLite.read(ctx, func(local *sql.Tx) error {
		rows, err := local.QueryContext(ctx, `
			SELECT b.namespace, b.target_kind, b.target_name, o.proposal_id
			FROM blocks b JOIN operations o ON o.id = b.operation_id
			WHERE b.cleared_at IS NULL`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r struct{ namespace, kind, name, proposal string }
			if err := rows.Scan(&r.namespace, &r.kind, &r.name, &r.proposal); err != nil {
				return err
			}
			held = append(held, r)
		}
		return rows.Err()
	}); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM held_targets WHERE profile = ?`, c.profile); err != nil {
		return err
	}
	for _, r := range held {
		if _, err := tx.ExecContext(ctx, `INSERT INTO held_targets VALUES (?, ?, ?, ?, ?)`, r.namespace, r.kind, r.name, c.profile, r.proposal); err != nil {
			return err
		}
	}
	return nil
}

// Claim persists a shared reservation before the private claim can commit.
// A crash in between can leave a reservation, which refresh can safely repair.
// A crash after the private claim retains its block, including during recovery.
func (c *Coordinated) Claim(ctx context.Context, req ClaimRequest) (Operation, error) {
	if req.Profile != c.profile {
		return Operation{}, refuse(CodeBadRequest, "claim profile does not match coordinated ledger")
	}
	if err := c.SQLite.Preflight(ctx, req); err != nil {
		return Operation{}, err
	}
	p, err := c.SQLite.Proposal(ctx, req.ProposalID)
	if err != nil {
		return Operation{}, err
	}
	ns, kind, name := p.Target.Namespace, p.Target.Kind, p.Target.Name
	err = c.coordinate(ctx, func(tx *sql.Tx) error {
		var enrolled int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM enrolled`).Scan(&enrolled); err != nil {
			return err
		}
		if enrolled != 2 {
			return refuse(CodeTargetBlocked, "both tier ledgers must enroll before mutations")
		}
		var owner string
		err := tx.QueryRowContext(ctx, `SELECT profile FROM held_targets WHERE namespace = ? AND kind = ? AND name = ? LIMIT 1`, ns, kind, name).Scan(&owner)
		if err == nil {
			return refuse(CodeTargetBlocked, "%s %s/%s is held by %s", kind, ns, name, owner)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO held_targets VALUES (?, ?, ?, ?, ?)`, ns, kind, name, c.profile, req.ProposalID)
		return err
	})
	if err != nil {
		return Operation{}, err
	}

	var op Operation
	err = c.coordinate(ctx, func(tx *sql.Tx) error {
		var count int
		err := tx.QueryRowContext(ctx, `SELECT count(*) FROM held_targets
			WHERE namespace = ? AND kind = ? AND name = ? AND profile = ? AND proposal_id = ?`,
			ns, kind, name, c.profile, req.ProposalID).Scan(&count)
		if err != nil {
			return err
		}
		if count != 1 {
			return refuse(CodeTargetBlocked, "the reservation for %s %s/%s is no longer held", kind, ns, name)
		}
		op, err = c.SQLite.Claim(ctx, req)
		return err
	})
	if err != nil {
		return Operation{}, err
	}
	return op, nil
}

// SweepExpired publishes local block clearance after the owning ledger has
// durably recorded verification, a known non-write, or reconciliation.
func (c *Coordinated) SweepExpired(ctx context.Context) (int, error) {
	n, err := c.SQLite.SweepExpired(ctx)
	if err != nil {
		return n, err
	}
	return n, c.coordinate(ctx, func(tx *sql.Tx) error { return c.refresh(ctx, tx) })
}
