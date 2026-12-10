package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// View is a consistent read of the recent authority records of one origin set,
// for compatibility projections such as the lab's ledger shape. It grants
// nothing and is never an input to an authorization decision.
type View struct {
	Proposals      []ProposalRecord
	Decisions      []DecisionRecord
	Authorizations []Authorization
	Operations     []Operation
	Attestations   []Attestation
	Events         []EventRecord
	Mandates       []Mandate // with ViewQuery.Mandates
}

// ProposalRecord is a proposal with its status reason.
type ProposalRecord struct {
	Proposal
	StatusReason string
}

// DecisionRecord is a recorded decision with its time.
type DecisionRecord struct {
	Decision
	CreatedAt string
}

// EventRecord is one audit event as stored.
type EventRecord struct {
	Seq     int64
	At      string
	Event   Event
	RawJSON string // the payload as stored
}

// ViewQuery selects the records of View.
type ViewQuery struct {
	ProposerSUB string // only proposals of this proposer
	Limit       int    // most recent proposals (and their records), 1..1000
	// Mandates adds the most recent Limit mandates and their own events
	// (those not tied to a proposal or operation, at most 500 per mandate).
	Mandates bool
}

// View reads the most recent proposals of q.ProposerSUB with their decisions,
// authorizations, operations, verification attestations and events, in one
// read transaction.
func (s *SQLite) View(ctx context.Context, q ViewQuery) (View, error) {
	var v View
	if q.Limit < 1 || q.Limit > 1000 || q.ProposerSUB == "" {
		return v, refuse(CodeBadRequest, "a view needs a proposer and a limit of 1 to 1000")
	}
	err := s.read(ctx, func(tx *sql.Tx) error {
		ids, err := column(ctx, tx, `SELECT id FROM proposals WHERE proposer_sub = ? ORDER BY created_at DESC, id LIMIT ?`, q.ProposerSUB, q.Limit)
		if err != nil {
			return err
		}
		for _, id := range ids {
			p, err := proposalRow(ctx, tx, id)
			if err != nil {
				return err
			}
			var reason sql.NullString
			if err := tx.QueryRowContext(ctx, `SELECT status_reason FROM proposals WHERE id = ?`, id).Scan(&reason); err != nil {
				return err
			}
			v.Proposals = append(v.Proposals, ProposalRecord{Proposal: p, StatusReason: reason.String})
			if err := v.decisions(ctx, tx, id); err != nil {
				return err
			}
			if err := v.authorization(ctx, tx, id); err != nil {
				return err
			}
			opIDs, err := column(ctx, tx, `SELECT id FROM operations WHERE proposal_id = ?`, id)
			if err != nil {
				return err
			}
			for _, opID := range opIDs {
				op, err := operationRow(ctx, tx, opID)
				if err != nil {
					return err
				}
				v.Operations = append(v.Operations, op)
				if err := v.attestations(ctx, tx, opID); err != nil {
					return err
				}
			}
			if err := v.events(ctx, tx, id); err != nil {
				return err
			}
		}
		if q.Mandates {
			return v.mandates(ctx, tx, q.Limit)
		}
		return nil
	})
	return v, err
}

func (v *View) mandates(ctx context.Context, tx *sql.Tx, limit int) error {
	ids, err := column(ctx, tx, `SELECT id FROM mandates ORDER BY created_at DESC, id LIMIT ?`, limit)
	if err != nil {
		return err
	}
	for _, id := range ids {
		m, err := mandateRow(ctx, tx, id)
		if err != nil {
			return err
		}
		v.Mandates = append(v.Mandates, m)
		if err := v.scan(tx.QueryContext(ctx, `SELECT * FROM (SELECT `+eventColumns+` FROM events WHERE mandate_id = ?
			AND proposal_id IS NULL AND operation_id IS NULL ORDER BY seq DESC LIMIT 500) ORDER BY seq`, id)); err != nil {
			return err
		}
	}
	return nil
}

func column(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (v *View) decisions(ctx context.Context, tx *sql.Tx, proposalID string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, subject_digest, review_digest, verdict, reason, actor_iss, actor_sub, auth_method, created_at
		FROM decisions WHERE subject_type = 'proposal' AND subject_id = ? ORDER BY created_at, id`, proposalID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		d := DecisionRecord{Decision: Decision{SubjectType: "proposal", SubjectID: proposalID}}
		var review, reason sql.NullString
		if err := rows.Scan(&d.ID, &d.SubjectDigest, &review, &d.Verdict, &reason, &d.Actor.ISS, &d.Actor.SUB, &d.Actor.AuthMethod, &d.CreatedAt); err != nil {
			return err
		}
		d.ReviewDigest, d.Reason = review.String, reason.String
		v.Decisions = append(v.Decisions, d)
	}
	return rows.Err()
}

func (v *View) authorization(ctx context.Context, tx *sql.Tx, proposalID string) error {
	var a Authorization
	err := tx.QueryRowContext(ctx, `SELECT id, proposal_id, proposal_digest, review_digest, issued_at, expires_at, status
		FROM authorizations WHERE proposal_id = ?`, proposalID).Scan(&a.ID, &a.ProposalID, &a.ProposalDigest, &a.ReviewDigest,
		&a.IssuedAt, &a.ExpiresAt, &a.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err == nil {
		v.Authorizations = append(v.Authorizations, a)
	}
	return err
}

func (v *View) attestations(ctx context.Context, tx *sql.Tx, operationID string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, operation_id, purpose, witness_identity, key_id, cluster_uid, namespace, target_kind,
		target_name, observed_at, observed, payload_digest, signature, verdict FROM attestations WHERE operation_id = ? ORDER BY observed_at, id`, operationID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var a Attestation
		if err := rows.Scan(&a.ID, &a.OperationID, &a.Purpose, &a.WitnessIdentity, &a.KeyID, &a.ClusterUID, &a.Target.Namespace, &a.Target.Kind,
			&a.Target.Name, &a.ObservedAt, &a.Observed, &a.PayloadDigest, &a.Signature, &a.Verdict); err != nil {
			return err
		}
		v.Attestations = append(v.Attestations, a)
	}
	return rows.Err()
}

func (v *View) events(ctx context.Context, tx *sql.Tx, proposalID string) error {
	return v.scan(tx.QueryContext(ctx, `SELECT `+eventColumns+` FROM events WHERE proposal_id = ?
		OR operation_id IN (SELECT id FROM operations WHERE proposal_id = ?) ORDER BY seq`, proposalID, proposalID))
}

func (v *View) scan(rows *sql.Rows, err error) error {
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var e eventRow
		if err := rows.Scan(&e.seq, &e.at, &e.kind, &e.actor, &e.proposalID, &e.mandateID, &e.authID, &e.operation, &e.payload, &e.prevHash, &e.hash); err != nil {
			return err
		}
		r := EventRecord{Seq: e.seq, At: e.at, RawJSON: e.payload, Event: Event{Kind: e.kind, Actor: e.actor, ProposalID: e.proposalID.String,
			MandateID: e.mandateID.String, AuthorizationID: e.authID.String, OperationID: e.operation.String}}
		if err := json.Unmarshal([]byte(e.payload), &r.Event.Payload); err != nil {
			return err
		}
		v.Events = append(v.Events, r)
	}
	return rows.Err()
}

// ProposalAuthorization returns the authorization issued for a proposal, if any.
func (s *SQLite) ProposalAuthorization(ctx context.Context, proposalID string) (Authorization, bool, error) {
	var v View
	err := s.read(ctx, func(tx *sql.Tx) error { return v.authorization(ctx, tx, proposalID) })
	if err != nil || len(v.Authorizations) == 0 {
		return Authorization{}, false, err
	}
	return v.Authorizations[0], true, nil
}
