package store

import (
	"context"
	"database/sql"
	"errors"
)

// RecordAttestation stores a witness observation bound to an operation: same
// cluster and target, observed strictly after the claim.
func (s *SQLite) RecordAttestation(ctx context.Context, a Attestation) error {
	if err := canonical("observed", a.Observed); err != nil {
		return err
	}
	if _, err := ParseTimestamp(a.ObservedAt); err != nil {
		return err
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		op, err := operationRow(ctx, tx, a.OperationID)
		if err != nil {
			return err
		}
		switch {
		case a.ClusterUID != op.ClusterUID || a.Target.Namespace != op.Target.Namespace || a.Target.Kind != op.Target.Kind || a.Target.Name != op.Target.Name:
			return refuse(CodeAttestation, "attestation %s observed another object than operation %s", a.ID, op.ID)
		case a.ObservedAt <= op.ClaimedAt:
			return refuse(CodeAttestation, "attestation %s was observed at %s, not after the claim at %s", a.ID, a.ObservedAt, op.ClaimedAt)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO attestations (id, operation_id, purpose, witness_identity, key_id, cluster_uid, namespace,
			target_kind, target_name, observed_at, observed, payload_digest, signature, received_at, verdict) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			a.ID, a.OperationID, a.Purpose, a.WitnessIdentity, a.KeyID, a.ClusterUID, a.Target.Namespace, a.Target.Kind, a.Target.Name,
			a.ObservedAt, a.Observed, a.PayloadDigest, a.Signature, s.ts(), a.Verdict); err != nil {
			return err
		}
		_, err = s.appendEvent(ctx, tx, Event{Kind: "ATTESTED", Actor: a.WitnessIdentity, OperationID: a.OperationID,
			Payload: map[string]any{"attestation_id": a.ID, "purpose": a.Purpose, "key_id": a.KeyID, "verdict": a.Verdict, "payload_digest": a.PayloadDigest}})
		return err
	})
}

// MarkVerified moves APPLIED_UNVERIFIED to VERIFIED on a SATISFIED verification
// attestation of the same operation, and clears the block.
func (s *SQLite) MarkVerified(ctx context.Context, operationID, attestationID string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var opOf, purpose, verdict string
		err := tx.QueryRowContext(ctx, `SELECT operation_id, purpose, verdict FROM attestations WHERE id = ?`, attestationID).Scan(&opOf, &purpose, &verdict)
		if errors.Is(err, sql.ErrNoRows) {
			return refuse(CodeNotFound, "attestation %s does not exist", attestationID)
		}
		if err != nil {
			return err
		}
		if opOf != operationID || purpose != "verification" || verdict != "SATISFIED" {
			return refuse(CodeAttestation, "attestation %s is not a SATISFIED verification of operation %s", attestationID, operationID)
		}
		var mandateID, proposalID sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT mandate_id, proposal_id FROM operations WHERE id = ?`, operationID).Scan(&mandateID, &proposalID); err != nil {
			return err
		}
		if err := exec1(ctx, tx, refuse(CodeOperationState, "operation %s is not APPLIED_UNVERIFIED", operationID), `UPDATE operations SET status = 'VERIFIED' WHERE id = ? AND status = 'APPLIED_UNVERIFIED'`, operationID); err != nil {
			return err
		}
		if err := exec1(ctx, tx, refuse(CodeOperationState, "operation %s has no open block", operationID), `UPDATE blocks SET cleared_at = ?, cleared_by = 'verification', clearing_ref = ? WHERE operation_id = ? AND cleared_at IS NULL`,
			s.ts(), attestationID, operationID); err != nil {
			return err
		}
		_, err = s.appendEvent(ctx, tx, Event{Kind: "VERIFIED", Actor: "system", ProposalID: proposalID.String, MandateID: mandateID.String,
			OperationID: operationID, Payload: map[string]any{"attestation_id": attestationID}})
		return err
	})
}

// MarkUnverified moves APPLIED_UNVERIFIED to UNVERIFIED at the verification
// deadline. The block stays open and the mandate is suspended.
func (s *SQLite) MarkUnverified(ctx context.Context, operationID string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var mandateID, proposalID sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT mandate_id, proposal_id FROM operations WHERE id = ?`, operationID).Scan(&mandateID, &proposalID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return refuse(CodeNotFound, "operation %s does not exist", operationID)
			}
			return err
		}
		if err := exec1(ctx, tx, refuse(CodeOperationState, "operation %s is not APPLIED_UNVERIFIED", operationID), `UPDATE operations SET status = 'UNVERIFIED' WHERE id = ? AND status = 'APPLIED_UNVERIFIED'`, operationID); err != nil {
			return err
		}
		if err := s.suspendMandate(ctx, tx, mandateID, operationID, "operation "+operationID+" is UNVERIFIED"); err != nil {
			return err
		}
		_, err := s.appendEvent(ctx, tx, Event{Kind: "UNVERIFIED", Actor: "system", ProposalID: proposalID.String, MandateID: mandateID.String,
			OperationID: operationID, Payload: map[string]any{}})
		return err
	})
}

// OpenBlocks lists the blocks that are not cleared.
func (s *SQLite) OpenBlocks(ctx context.Context) ([]Block, error) {
	var out []Block
	err := s.read(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id, cluster_uid, namespace, target_kind, target_name, target_uid, operation_id, opened_at
			FROM blocks WHERE cleared_at IS NULL ORDER BY opened_at, id`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var b Block
			if err := rows.Scan(&b.ID, &b.ClusterUID, &b.Target.Namespace, &b.Target.Kind, &b.Target.Name, &b.Target.UID, &b.OperationID, &b.OpenedAt); err != nil {
				return err
			}
			out = append(out, b)
		}
		return rows.Err()
	})
	return out, err
}

// Attestation reads one attestation. Target.UID is not stored and stays empty.
func (s *SQLite) Attestation(ctx context.Context, id string) (Attestation, error) {
	var a Attestation
	err := s.read(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT id, operation_id, purpose, witness_identity, key_id, cluster_uid, namespace, target_kind,
			target_name, observed_at, observed, payload_digest, signature, verdict FROM attestations WHERE id = ?`, id).Scan(
			&a.ID, &a.OperationID, &a.Purpose, &a.WitnessIdentity, &a.KeyID, &a.ClusterUID, &a.Target.Namespace, &a.Target.Kind,
			&a.Target.Name, &a.ObservedAt, &a.Observed, &a.PayloadDigest, &a.Signature, &a.Verdict)
		if errors.Is(err, sql.ErrNoRows) {
			return refuse(CodeNotFound, "attestation %s does not exist", id)
		}
		return err
	})
	return a, err
}

// Reconciliation reads one reconciliation.
func (s *SQLite) Reconciliation(ctx context.Context, id string) (Reconciliation, error) {
	var r Reconciliation
	err := s.read(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT id, operation_id, attestation_id, suggested, classification, note, requested_by_iss,
			requested_by_sub, created_at, binding_digest, status FROM reconciliations WHERE id = ?`, id).Scan(
			&r.ID, &r.OperationID, &r.AttestationID, &r.Suggested, &r.Classification, &r.Note, &r.RequestedBy.ISS, &r.RequestedBy.SUB,
			&r.CreatedAt, &r.BindingDigest, &r.Status)
		if errors.Is(err, sql.ErrNoRows) {
			return refuse(CodeNotFound, "reconciliation %s does not exist", id)
		}
		return err
	})
	return r, err
}

var classifications = map[string]bool{"MATCHES_INTENDED": true, "MATCHES_BEFORE": true, "DIVERGED": true, "TARGET_GONE": true}

// OpenReconciliation records a reconciler's classification of an UNKNOWN or
// UNVERIFIED operation against a fresh reconciliation attestation. The store
// computes the binding digest that deciders must approve.
func (s *SQLite) OpenReconciliation(ctx context.Context, r ReconciliationRequest) (Reconciliation, error) {
	if !classifications[r.Suggested] || !classifications[r.Classification] {
		return Reconciliation{}, refuse(CodeBadRequest, "unknown classification")
	}
	if r.Note == "" {
		return Reconciliation{}, refuse(CodeBadRequest, "a reconciliation needs a note")
	}
	var rec Reconciliation
	err := s.write(ctx, func(tx *sql.Tx) error {
		op, err := operationRow(ctx, tx, r.OperationID)
		if err != nil {
			return err
		}
		if op.Status != StatusUnknown && op.Status != StatusUnverified {
			return refuse(CodeOperationState, "operation %s is %s; only UNKNOWN and UNVERIFIED are reconciled", op.ID, op.Status)
		}
		var opOf, purpose, observedAt, payloadDigest string
		err = tx.QueryRowContext(ctx, `SELECT operation_id, purpose, observed_at, payload_digest FROM attestations WHERE id = ?`, r.AttestationID).
			Scan(&opOf, &purpose, &observedAt, &payloadDigest)
		if errors.Is(err, sql.ErrNoRows) {
			return refuse(CodeNotFound, "attestation %s does not exist", r.AttestationID)
		}
		if err != nil {
			return err
		}
		if opOf != op.ID || purpose != "reconciliation" {
			return refuse(CodeAttestation, "attestation %s is not reconciliation evidence for operation %s", r.AttestationID, op.ID)
		}
		if r.MaxAttestationAge > 0 {
			observed, err := ParseTimestamp(observedAt)
			if err != nil {
				return err
			}
			if s.now().Sub(observed) > r.MaxAttestationAge {
				return refuse(CodeAttestation, "attestation %s is older than %s", r.AttestationID, r.MaxAttestationAge)
			}
		}
		binding, err := BindingDigest(op.ID, r.AttestationID, payloadDigest, r.Classification, r.Note)
		if err != nil {
			return err
		}
		var dup int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM reconciliations WHERE binding_digest = ?`, binding).Scan(&dup); err != nil {
			return err
		}
		if dup > 0 {
			return refuse(CodeDecisionState, "an identical reconciliation of operation %s already exists", op.ID)
		}
		now := s.ts()
		rec = Reconciliation{ID: NewID(), OperationID: op.ID, BindingDigest: binding, Status: "PENDING_APPROVAL"}
		if _, err := tx.ExecContext(ctx, `INSERT INTO reconciliations (id, operation_id, attestation_id, suggested, classification, note, binding_digest,
			requested_by_iss, requested_by_sub, created_at, status, status_changed_at) VALUES (?,?,?,?,?,?,?,?,?,?,'PENDING_APPROVAL',?)`,
			rec.ID, op.ID, r.AttestationID, r.Suggested, r.Classification, r.Note, binding, r.RequestedBy.ISS, r.RequestedBy.SUB, now, now); err != nil {
			return err
		}
		_, err = s.appendEvent(ctx, tx, Event{Kind: "RECONCILIATION_OPENED", Actor: r.RequestedBy.SUB, OperationID: op.ID,
			Payload: map[string]any{"reconciliation_id": rec.ID, "classification": r.Classification, "suggested": r.Suggested, "binding_digest": binding}})
		return err
	})
	return rec, err
}

// CompleteReconciliation closes a reconciliation once enough distinct humans
// approved its binding digest: reconciliation COMPLETED, operation RECONCILED,
// block cleared. A suspended mandate stays suspended.
func (s *SQLite) CompleteReconciliation(ctx context.Context, id string, approvalsRequired int) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var opID, binding, status string
		err := tx.QueryRowContext(ctx, `SELECT operation_id, binding_digest, status FROM reconciliations WHERE id = ?`, id).Scan(&opID, &binding, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return refuse(CodeNotFound, "reconciliation %s does not exist", id)
		}
		if err != nil {
			return err
		}
		if status != "PENDING_APPROVAL" {
			return refuse(CodeDecisionState, "reconciliation %s is %s", id, status)
		}
		if err := approvals(ctx, tx, "reconciliation", id, binding, approvalsRequired); err != nil {
			return err
		}
		now := s.ts()
		if err := exec1(ctx, tx, refuse(CodeOperationState, "operation %s is not UNKNOWN or UNVERIFIED", opID), `UPDATE operations SET status = 'RECONCILED' WHERE id = ? AND status IN ('UNKNOWN', 'UNVERIFIED')`, opID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE reconciliations SET status = 'COMPLETED', status_changed_at = ? WHERE id = ?`, now, id); err != nil {
			return err
		}
		if err := exec1(ctx, tx, refuse(CodeOperationState, "operation %s has no open block", opID), `UPDATE blocks SET cleared_at = ?, cleared_by = 'reconciliation', clearing_ref = ? WHERE operation_id = ? AND cleared_at IS NULL`,
			now, id, opID); err != nil {
			return err
		}
		_, err = s.appendEvent(ctx, tx, Event{Kind: "RECONCILED", Actor: "system", OperationID: opID, Payload: map[string]any{"reconciliation_id": id}})
		return err
	})
}

// SweepExpired marks proposals, authorizations and mandates whose time is up as
// EXPIRED, so retention can archive them. Claim never depends on it: it checks
// expiry itself.
func (s *SQLite) SweepExpired(ctx context.Context) (int, error) {
	total := 0
	err := s.write(ctx, func(tx *sql.Tx) error {
		total = 0
		now := s.ts()
		for _, q := range []struct {
			kind, sql string
			args      []any
		}{
			{"authorization", `UPDATE authorizations SET status = 'EXPIRED', status_changed_at = ? WHERE status = 'ISSUED' AND expires_at <= ?`, []any{now, now}},
			{"proposal", `UPDATE proposals SET status = 'EXPIRED' WHERE status IN ('PENDING', 'AUTHORIZED') AND expires_at <= ?`, []any{now}},
			{"mandate", `UPDATE mandates SET status = 'EXPIRED', status_changed_at = ? WHERE status = 'ACTIVE' AND expires_at <= ?`, []any{now, now}},
		} {
			res, err := tx.ExecContext(ctx, q.sql, q.args...)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if n > 0 {
				if _, err := s.appendEvent(ctx, tx, Event{Kind: "EXPIRED", Actor: "system", Payload: map[string]any{"kind": q.kind, "count": n}}); err != nil {
					return err
				}
			}
			total += int(n)
		}
		return nil
	})
	return total, err
}
