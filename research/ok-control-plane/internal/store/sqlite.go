package store

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver (decision D4)

	"openkubes.org/research/ok-control-plane/spec"
)

// schemaVersion is the version of spec/store/0001_init.sqlite.sql.
const schemaVersion = 1

// startupChainWindow is how many recent events Open verifies (spec/store.md).
const startupChainWindow = 10000

// Options configures a SQLite store.
type Options struct {
	// Path of the database file. It is created with mode 0600 if missing.
	Path string
	// AuditKey signs audit and archive exports. Without it both refuse to run
	// (NO_AUDIT_KEY); everything else works.
	AuditKey   ed25519.PrivateKey
	AuditKeyID string
	// Now is the clock; time.Now when nil. Tests inject a fake clock.
	Now func() time.Time
}

// SQLite is the SQLite Store.
type SQLite struct {
	db     *sql.DB
	key    ed25519.PrivateKey
	keyID  string
	now    func() time.Time
	hookFn func(string) // test hook, called inside write transactions before commit
}

var _ Store = (*SQLite)(nil)

// Open opens (creating if needed) the ledger, applies or checks the migration,
// and verifies the most recent audit events. It fails closed: a schema whose
// checksum differs from the reviewed file, or a broken event chain, refuses to open.
func Open(ctx context.Context, opts Options) (*SQLite, error) {
	if opts.Path == "" {
		return nil, errors.New("store: no database path")
	}
	f, err := os.OpenFile(opts.Path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("store: create database file: %w", err)
	}
	_ = f.Close()

	// Every pooled connection gets the same settings through the DSN; a PRAGMA
	// executed once on *sql.DB would only reach one connection.
	q := url.Values{}
	q.Set("_txlock", "immediate") // writers serialize at BEGIN, never on lock upgrade
	q.Add("_pragma", "busy_timeout(30000)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(FULL)")
	db, err := sql.Open("sqlite", "file:"+opts.Path+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("store: open: %w", err)
	}
	s := &SQLite{db: db, key: opts.AuditKey, keyID: opts.AuditKeyID, now: opts.Now}
	if s.now == nil {
		s.now = time.Now
	}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.VerifyChain(ctx, startupChainWindow); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *SQLite) Close() error { return s.db.Close() }

func (s *SQLite) ts() string { return Timestamp(s.now()) }

// migrate applies the reviewed schema file once, in one transaction, and
// afterwards refuses to open a database whose recorded checksum differs.
func (s *SQLite) migrate(ctx context.Context) error {
	sum := sha256.Sum256([]byte(spec.StoreSchema))
	checksum := hex.EncodeToString(sum[:])
	return s.write(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := tx.ExecContext(ctx, spec.StoreSchema); err != nil {
				return fmt.Errorf("store: apply migration %d: %w", schemaVersion, err)
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, checksum, applied_at) VALUES (?, ?, ?)`,
				schemaVersion, checksum, s.ts())
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT version, checksum FROM schema_migrations ORDER BY version`)
		if err != nil {
			return err
		}
		defer rows.Close()
		seen := 0
		for rows.Next() {
			var v int
			var c string
			if err := rows.Scan(&v, &c); err != nil {
				return err
			}
			seen++
			if v != schemaVersion || c != checksum {
				return fmt.Errorf("store: migration %d recorded with checksum %s, this binary has version %d checksum %s; refusing to open", v, c, schemaVersion, checksum)
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if seen != 1 {
			return fmt.Errorf("store: schema_migrations has %d rows, want 1; refusing to open", seen)
		}
		return nil
	})
}

// write runs fn in one BEGIN IMMEDIATE transaction.
func (s *SQLite) write(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// read runs fn in one read-only transaction (a consistent WAL snapshot).
func (s *SQLite) read(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return fmt.Errorf("store: begin read: %w", err)
	}
	defer tx.Rollback()
	return fn(tx)
}

func (s *SQLite) hook(point string) {
	if s.hookFn != nil {
		s.hookFn(point)
	}
}

// exec1 runs an UPDATE that must change exactly one row; otherwise it returns
// refusal. Guarded updates (WHERE status = ...) use it so a concurrent or
// illegal state never passes silently.
func exec1(ctx context.Context, tx *sql.Tx, refusal error, query string, args ...any) error {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return refusal
	}
	return nil
}

// BindCluster records the one cluster this ledger serves. It can never change.
func (s *SQLite) BindCluster(ctx context.Context, name, uid string) error {
	if name == "" || uid == "" {
		return refuse(CodeBadRequest, "cluster name and uid are required")
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM cluster_binding`).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			return refuse(CodeAlreadyBound, "the ledger is already bound to a cluster")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO cluster_binding (singleton, cluster_name, cluster_uid, bound_at) VALUES (1, ?, ?, ?)`, name, uid, s.ts()); err != nil {
			return err
		}
		_, err := s.appendEvent(ctx, tx, Event{Kind: "CLUSTER_BOUND", Actor: "system", Payload: map[string]any{"cluster_name": name, "cluster_uid": uid}})
		return err
	})
}

// Cluster returns the bound cluster.
func (s *SQLite) Cluster(ctx context.Context) (ClusterBinding, bool, error) {
	var b ClusterBinding
	found := false
	err := s.read(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT cluster_name, cluster_uid, bound_at FROM cluster_binding`).Scan(&b.Name, &b.UID, &b.BoundAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		found = err == nil
		return err
	})
	return b, found, err
}

// AcquireLease makes holder the lease holder of profile unless another holder's
// lease is unexpired. Re-acquiring one's own lease renews it.
func (s *SQLite) AcquireLease(ctx context.Context, profile, holder string, ttl time.Duration) (bool, error) {
	if profile == "" || holder == "" || ttl <= 0 {
		return false, refuse(CodeBadRequest, "profile, holder and a positive ttl are required")
	}
	got := false
	err := s.write(ctx, func(tx *sql.Tx) error {
		now := s.now()
		var cur, exp string
		err := tx.QueryRowContext(ctx, `SELECT holder, expires_at FROM executor_lease WHERE profile = ?`, profile).Scan(&cur, &exp)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			_, err = tx.ExecContext(ctx, `INSERT INTO executor_lease (profile, holder, acquired_at, renewed_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
				profile, holder, Timestamp(now), Timestamp(now), Timestamp(now.Add(ttl)))
		case err != nil:
			return err
		case cur != holder && exp > Timestamp(now):
			return nil
		default:
			_, err = tx.ExecContext(ctx, `UPDATE executor_lease SET holder = ?, acquired_at = CASE WHEN holder = ? THEN acquired_at ELSE ? END, renewed_at = ?, expires_at = ? WHERE profile = ?`,
				holder, holder, Timestamp(now), Timestamp(now), Timestamp(now.Add(ttl)), profile)
		}
		if err != nil {
			return err
		}
		got = true
		return nil
	})
	return got, err
}

// RenewLease extends holder's unexpired lease. An expired lease is not renewed:
// the holder has to acquire it again, because another replica may have run.
func (s *SQLite) RenewLease(ctx context.Context, profile, holder string, ttl time.Duration) (bool, error) {
	if ttl <= 0 {
		return false, refuse(CodeBadRequest, "ttl must be positive")
	}
	renewed := false
	err := s.write(ctx, func(tx *sql.Tx) error {
		now := s.now()
		res, err := tx.ExecContext(ctx, `UPDATE executor_lease SET renewed_at = ?, expires_at = ? WHERE profile = ? AND holder = ? AND expires_at > ?`,
			Timestamp(now), Timestamp(now.Add(ttl)), profile, holder, Timestamp(now))
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		renewed = n == 1
		return err
	})
	return renewed, err
}

// ReleaseLease gives up holder's lease.
func (s *SQLite) ReleaseLease(ctx context.Context, profile, holder string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM executor_lease WHERE profile = ? AND holder = ?`, profile, holder)
		return err
	})
}

// InsertPolicy stores a policy document. Policies are immutable.
func (s *SQLite) InsertPolicy(ctx context.Context, p PolicyRow) error {
	if err := canonical("policy document", p.Document); err != nil {
		return err
	}
	d, err := digestOf(jsonRaw(p.Document))
	if err != nil {
		return err
	}
	if d != p.Digest {
		return refuse(CodeDigestMismatch, "policy digest %s does not match its document (%s)", p.Digest, d)
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO policies (digest, name, document, loaded_at, loaded_by) VALUES (?, ?, ?, ?, ?)`,
			p.Digest, p.Name, p.Document, s.ts(), p.LoadedBy); err != nil {
			return err
		}
		_, err := s.appendEvent(ctx, tx, Event{Kind: "POLICY_LOADED", Actor: p.LoadedBy, Payload: map[string]any{"digest": p.Digest, "name": p.Name}})
		return err
	})
}

// ActivatePolicy makes a stored policy the active one. Proposals and mandates
// bound to another digest can no longer be claimed (POLICY_CHANGED).
func (s *SQLite) ActivatePolicy(ctx context.Context, digest, actor string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM policies WHERE digest = ?`, digest).Scan(&n); err != nil {
			return err
		}
		if n != 1 {
			return refuse(CodeNotFound, "policy %s is not loaded", digest)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO active_policy (singleton, digest, activated_at) VALUES (1, ?, ?)
			ON CONFLICT (singleton) DO UPDATE SET digest = excluded.digest, activated_at = excluded.activated_at`, digest, s.ts()); err != nil {
			return err
		}
		_, err := s.appendEvent(ctx, tx, Event{Kind: "POLICY_ACTIVATED", Actor: actor, Payload: map[string]any{"digest": digest}})
		return err
	})
}

// ActivePolicy returns the active policy digest.
func (s *SQLite) ActivePolicy(ctx context.Context) (string, bool, error) {
	var d string
	found := false
	err := s.read(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT digest FROM active_policy`).Scan(&d)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		found = err == nil
		return err
	})
	return d, found, err
}

// boundCluster returns the bound cluster UID or refuses.
func boundCluster(ctx context.Context, tx *sql.Tx) (string, error) {
	var uid string
	err := tx.QueryRowContext(ctx, `SELECT cluster_uid FROM cluster_binding`).Scan(&uid)
	if errors.Is(err, sql.ErrNoRows) {
		return "", refuse(CodeNotBound, "the ledger is not bound to a cluster")
	}
	return uid, err
}

func activePolicy(ctx context.Context, tx *sql.Tx) (string, error) {
	var d string
	err := tx.QueryRowContext(ctx, `SELECT digest FROM active_policy`).Scan(&d)
	if errors.Is(err, sql.ErrNoRows) {
		return "", refuse(CodeNoActivePolicy, "no policy is active")
	}
	return d, err
}
