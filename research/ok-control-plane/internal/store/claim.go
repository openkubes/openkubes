package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// claimFacts is what checkClaim read; Claim writes from it.
type claimFacts struct {
	clusterUID string
	target     Target
	request    string
	mandate    *Mandate
}

// checkClaim runs every check of spec/engine.md §5 that the store can answer.
// Preflight runs it in a read snapshot; Claim runs it again inside the write
// transaction that consumes the authority, so nothing can change in between.
func (s *SQLite) checkClaim(ctx context.Context, tx *sql.Tx, req ClaimRequest) (claimFacts, error) {
	var f claimFacts
	if (req.AuthorizationID == "") == (req.MandateID == "") {
		return f, refuse(CodeBadRequest, "exactly one of authorization and mandate is required")
	}
	if req.ExecutorIdentity == "" {
		return f, refuse(CodeBadRequest, "executor identity is required")
	}
	now := s.now()
	nowTS := Timestamp(now)

	var holder, leaseExp string
	err := tx.QueryRowContext(ctx, `SELECT holder, expires_at FROM executor_lease WHERE profile = ?`, req.Profile).Scan(&holder, &leaseExp)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (holder != req.Holder || leaseExp <= nowTS)) {
		return f, refuse(CodeLeaseNotHeld, "%s does not hold the %q executor lease", req.Holder, req.Profile)
	}
	if err != nil {
		return f, err
	}

	uid, err := boundCluster(ctx, tx)
	if err != nil {
		return f, err
	}
	policy, err := activePolicy(ctx, tx)
	if err != nil {
		return f, err
	}

	var p struct {
		cluster, policy, rule, action, status, origin, expires, digest, review string
		mandateID                                                              sql.NullString
	}
	err = tx.QueryRowContext(ctx, `SELECT cluster_uid, policy_digest, rule_name, action, namespace, target_kind, target_name,
		target_uid, request, status, origin, mandate_id, expires_at, digest, review_digest FROM proposals WHERE id = ?`, req.ProposalID).
		Scan(&p.cluster, &p.policy, &p.rule, &p.action, &f.target.Namespace, &f.target.Kind, &f.target.Name, &f.target.UID,
			&f.request, &p.status, &p.origin, &p.mandateID, &p.expires, &p.digest, &p.review)
	if errors.Is(err, sql.ErrNoRows) {
		return f, refuse(CodeNotFound, "proposal %s does not exist", req.ProposalID)
	}
	if err != nil {
		return f, err
	}
	f.clusterUID = p.cluster
	switch {
	case p.cluster != uid:
		return f, refuse(CodeClusterMismatch, "proposal %s targets cluster %s, ledger bound to %s", req.ProposalID, p.cluster, uid)
	case p.policy != policy:
		return f, refuse(CodePolicyChanged, "proposal %s was made under policy %s; active is %s", req.ProposalID, p.policy, policy)
	case p.expires <= nowTS:
		return f, refuse(CodeProposalExpired, "proposal %s expired at %s", req.ProposalID, p.expires)
	}

	if req.AuthorizationID != "" {
		if p.status != "AUTHORIZED" || p.mandateID.Valid {
			return f, refuse(CodeProposalState, "proposal %s is %s, not an AUTHORIZED one-time proposal", req.ProposalID, p.status)
		}
		var a Authorization
		err := tx.QueryRowContext(ctx, `SELECT proposal_id, proposal_digest, review_digest, expires_at, status FROM authorizations WHERE id = ?`, req.AuthorizationID).
			Scan(&a.ProposalID, &a.ProposalDigest, &a.ReviewDigest, &a.ExpiresAt, &a.Status)
		if errors.Is(err, sql.ErrNoRows) {
			return f, refuse(CodeNotFound, "authorization %s does not exist", req.AuthorizationID)
		}
		if err != nil {
			return f, err
		}
		switch {
		case a.ProposalID != req.ProposalID || a.ProposalDigest != p.digest || a.ReviewDigest != p.review:
			return f, refuse(CodeAuthorityMismatch, "authorization %s does not bind proposal %s", req.AuthorizationID, req.ProposalID)
		case a.Status != "ISSUED":
			return f, refuse(CodeAuthorizationState, "authorization %s is %s", req.AuthorizationID, a.Status)
		case a.ExpiresAt <= nowTS:
			return f, refuse(CodeAuthorizationExpiry, "authorization %s expired at %s", req.AuthorizationID, a.ExpiresAt)
		}
	} else {
		if p.status != "PENDING" || p.origin != "detector" || p.mandateID.String != req.MandateID {
			return f, refuse(CodeProposalState, "proposal %s is not a PENDING detector proposal under mandate %s", req.ProposalID, req.MandateID)
		}
		m, err := mandateRow(ctx, tx, req.MandateID)
		if err != nil {
			return f, err
		}
		f.mandate = &m
		switch {
		case m.Target != f.target || m.Action != p.action || m.RuleName != p.rule || m.ClusterUID != p.cluster:
			return f, refuse(CodeAuthorityMismatch, "mandate %s does not cover proposal %s", m.ID, req.ProposalID)
		case m.PolicyDigest != policy:
			return f, refuse(CodePolicyChanged, "mandate %s was granted under another policy", m.ID)
		case m.Status != "ACTIVE":
			return f, refuse(CodeMandateState, "mandate %s is %s", m.ID, m.Status)
		case m.ExpiresAt <= nowTS:
			return f, refuse(CodeMandateExpired, "mandate %s expired at %s", m.ID, m.ExpiresAt)
		case m.Uses >= m.MaxUses:
			return f, refuse(CodeMandateState, "mandate %s has used all %d uses", m.ID, m.MaxUses)
		}
		if m.LastSubmissionAt != "" {
			last, err := ParseTimestamp(m.LastSubmissionAt)
			if err != nil {
				return f, err
			}
			if next := last.Add(time.Duration(m.MinIntervalSeconds) * time.Second); now.Before(next) {
				return f, refuse(CodeMandateInterval, "mandate %s may run again at %s", m.ID, Timestamp(next))
			}
		}
	}

	var blocked string
	err = tx.QueryRowContext(ctx, `SELECT operation_id FROM blocks WHERE cluster_uid = ? AND namespace = ? AND target_kind = ? AND target_name = ? AND cleared_at IS NULL`,
		f.clusterUID, f.target.Namespace, f.target.Kind, f.target.Name).Scan(&blocked)
	if err == nil {
		return f, refuse(CodeTargetBlocked, "%s %s/%s is blocked by operation %s", f.target.Kind, f.target.Namespace, f.target.Name, blocked)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return f, err
	}
	return f, nil
}

// Preflight answers whether Claim would succeed now, without changing anything.
func (s *SQLite) Preflight(ctx context.Context, req ClaimRequest) error {
	return s.read(ctx, func(tx *sql.Tx) error {
		_, err := s.checkClaim(ctx, tx, req)
		return err
	})
}

// Claim re-checks everything and then, in the same transaction, consumes the
// authority (authorization CONSUMED, or one mandate use), marks the proposal
// EXECUTED, inserts the operation as EXECUTING, opens the block on the target and
// appends the events. Only an operation returned from Claim may be submitted.
func (s *SQLite) Claim(ctx context.Context, req ClaimRequest) (Operation, error) {
	var op Operation
	err := s.write(ctx, func(tx *sql.Tx) error {
		f, err := s.checkClaim(ctx, tx, req)
		if err != nil {
			return err
		}
		rd, err := RequestDigest(f.request)
		if err != nil {
			return err
		}
		now := s.ts()
		op = Operation{ID: NewID(), ProposalID: req.ProposalID, AuthorizationID: req.AuthorizationID, MandateID: req.MandateID,
			TransitionID: "ok-tx-" + req.ProposalID, ExecutorIdentity: req.ExecutorIdentity, ClusterUID: f.clusterUID,
			Target: f.target, Request: f.request, RequestDigest: rd, ClaimedAt: now, Status: StatusExecuting}

		if req.AuthorizationID != "" {
			err = exec1(ctx, tx, refuse(CodeAuthorizationState, "authorization %s was consumed concurrently", req.AuthorizationID), `UPDATE authorizations SET status = 'CONSUMED', status_changed_at = ? WHERE id = ? AND status = 'ISSUED'`,
				now, req.AuthorizationID)
		} else {
			status := "ACTIVE"
			if f.mandate.Uses+1 >= f.mandate.MaxUses {
				status = "EXHAUSTED"
			}
			err = exec1(ctx, tx, refuse(CodeMandateState, "mandate %s changed concurrently", req.MandateID), `UPDATE mandates SET uses = uses + 1, last_submission_at = ?, status = ?,
				status_changed_at = CASE WHEN ? = 'ACTIVE' THEN status_changed_at ELSE ? END WHERE id = ? AND status = 'ACTIVE' AND uses = ?`,
				now, status, status, now, req.MandateID, f.mandate.Uses)
		}
		if err != nil {
			return err
		}
		if err := exec1(ctx, tx, refuse(CodeProposalState, "proposal %s changed concurrently", req.ProposalID), `UPDATE proposals SET status = 'EXECUTED' WHERE id = ? AND status IN ('AUTHORIZED', 'PENDING')`, req.ProposalID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO operations (id, proposal_id, authorization_id, mandate_id, transition_id,
			executor_identity, cluster_uid, namespace, target_kind, target_name, target_uid, request, request_digest, claimed_at, status)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,'EXECUTING')`,
			op.ID, op.ProposalID, nullable(op.AuthorizationID), nullable(op.MandateID), op.TransitionID, op.ExecutorIdentity,
			op.ClusterUID, op.Target.Namespace, op.Target.Kind, op.Target.Name, op.Target.UID, op.Request, op.RequestDigest, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO blocks (id, cluster_uid, namespace, target_kind, target_name, target_uid, operation_id, opened_at)
			VALUES (?,?,?,?,?,?,?,?)`, NewID(), op.ClusterUID, op.Target.Namespace, op.Target.Kind, op.Target.Name, op.Target.UID, op.ID, now); err != nil {
			return err
		}
		if _, err := s.appendEvent(ctx, tx, Event{Kind: "EXECUTING", Actor: req.ExecutorIdentity, ProposalID: op.ProposalID,
			AuthorizationID: op.AuthorizationID, MandateID: op.MandateID, OperationID: op.ID,
			Payload: map[string]any{"transition_id": op.TransitionID, "request_digest": rd}}); err != nil {
			return err
		}
		s.hook("claim")
		return nil
	})
	if err != nil {
		return Operation{}, err
	}
	return op, nil
}

// suspendMandate suspends the operation's mandate if it is still ACTIVE
// (spec/reconciliation.md: UNKNOWN and UNVERIFIED suspend the mandate).
func (s *SQLite) suspendMandate(ctx context.Context, tx *sql.Tx, mandateID sql.NullString, opID, reason string) error {
	if !mandateID.Valid {
		return nil
	}
	res, err := tx.ExecContext(ctx, `UPDATE mandates SET status = 'SUSPENDED', status_reason = ?, status_changed_at = ? WHERE id = ? AND status = 'ACTIVE'`,
		reason, s.ts(), mandateID.String)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		_, err = s.appendEvent(ctx, tx, Event{Kind: "MANDATE_SUSPENDED", Actor: "system", MandateID: mandateID.String, OperationID: opID,
			Payload: map[string]any{"reason": reason}})
	}
	return err
}

// RecordResult records what Submit observed. Only an EXECUTING operation takes a
// result, once. NOT_SUBMITTED and REFUSED clear the block (nothing was applied);
// UNKNOWN keeps it and suspends the mandate; APPLIED_UNVERIFIED keeps it until
// verification.
func (s *SQLite) RecordResult(ctx context.Context, operationID string, r Result) error {
	switch r.Status {
	case StatusNotSubmitted, StatusRefused, StatusUnknown, StatusAppliedUnverified:
	default:
		return refuse(CodeBadRequest, "%s is not a submit result", r.Status)
	}
	if r.APIResult != "" {
		if err := canonical("api_result", r.APIResult); err != nil {
			return err
		}
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		var mandateID, proposalID sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT mandate_id, proposal_id FROM operations WHERE id = ?`, operationID).Scan(&mandateID, &proposalID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return refuse(CodeNotFound, "operation %s does not exist", operationID)
			}
			return err
		}
		now := s.ts()
		submitted := any(now)
		if r.Status == StatusNotSubmitted {
			submitted = nil
		}
		if err := exec1(ctx, tx, refuse(CodeOperationState, "operation %s is not EXECUTING", operationID), `UPDATE operations SET status = ?, submitted_at = ?, result_at = ?, api_result = ?, reason = ?
			WHERE id = ? AND status = 'EXECUTING'`, string(r.Status), submitted, now, nullable(r.APIResult), nullable(r.Reason), operationID); err != nil {
			return err
		}
		if r.Status == StatusNotSubmitted || r.Status == StatusRefused {
			if err := exec1(ctx, tx, refuse(CodeOperationState, "operation %s has no open block", operationID), `UPDATE blocks SET cleared_at = ?, cleared_by = 'outcome', clearing_ref = ? WHERE operation_id = ? AND cleared_at IS NULL`,
				now, operationID, operationID); err != nil {
				return err
			}
		}
		if r.Status == StatusUnknown {
			if err := s.suspendMandate(ctx, tx, mandateID, operationID, "operation "+operationID+" is UNKNOWN"); err != nil {
				return err
			}
		}
		_, err := s.appendEvent(ctx, tx, Event{Kind: "RESULT", Actor: "system", ProposalID: proposalID.String, MandateID: mandateID.String,
			OperationID: operationID, Payload: map[string]any{"status": string(r.Status), "reason": r.Reason}})
		return err
	})
}

// RecoverCrash turns every EXECUTING operation into UNKNOWN: a crash between
// claim and result may or may not have submitted. The block stays open and the
// mandate is suspended. The engine calls it before serving.
func (s *SQLite) RecoverCrash(ctx context.Context) ([]Operation, error) {
	var ops []Operation
	err := s.write(ctx, func(tx *sql.Tx) error {
		ops = nil
		rows, err := tx.QueryContext(ctx, `SELECT id FROM operations WHERE status = 'EXECUTING' ORDER BY claimed_at, id`)
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			var mandateID, proposalID sql.NullString
			if err := tx.QueryRowContext(ctx, `SELECT mandate_id, proposal_id FROM operations WHERE id = ?`, id).Scan(&mandateID, &proposalID); err != nil {
				return err
			}
			if err := exec1(ctx, tx, refuse(CodeOperationState, "operation %s changed concurrently", id), `UPDATE operations SET status = 'UNKNOWN', result_at = ?, reason = 'crash between claim and result'
				WHERE id = ? AND status = 'EXECUTING'`, s.ts(), id); err != nil {
				return err
			}
			if err := s.suspendMandate(ctx, tx, mandateID, id, "operation "+id+" is UNKNOWN after a crash"); err != nil {
				return err
			}
			if _, err := s.appendEvent(ctx, tx, Event{Kind: "CRASH_RECOVERY", Actor: "system", ProposalID: proposalID.String,
				MandateID: mandateID.String, OperationID: id, Payload: map[string]any{"from": "EXECUTING", "to": "UNKNOWN"}}); err != nil {
				return err
			}
			op, err := operationRow(ctx, tx, id)
			if err != nil {
				return err
			}
			ops = append(ops, op)
		}
		return nil
	})
	return ops, err
}

// Operation reads one operation.
func (s *SQLite) Operation(ctx context.Context, id string) (Operation, error) {
	var op Operation
	err := s.read(ctx, func(tx *sql.Tx) error {
		var err error
		op, err = operationRow(ctx, tx, id)
		return err
	})
	return op, err
}

func operationRow(ctx context.Context, tx *sql.Tx, id string) (Operation, error) {
	var op Operation
	var auth, mandate, submitted, result, api, reason sql.NullString
	var status string
	err := tx.QueryRowContext(ctx, `SELECT id, proposal_id, authorization_id, mandate_id, transition_id, executor_identity, cluster_uid,
		namespace, target_kind, target_name, target_uid, request, request_digest, claimed_at, submitted_at, result_at, status, api_result, reason
		FROM operations WHERE id = ?`, id).Scan(&op.ID, &op.ProposalID, &auth, &mandate, &op.TransitionID, &op.ExecutorIdentity,
		&op.ClusterUID, &op.Target.Namespace, &op.Target.Kind, &op.Target.Name, &op.Target.UID, &op.Request, &op.RequestDigest,
		&op.ClaimedAt, &submitted, &result, &status, &api, &reason)
	if errors.Is(err, sql.ErrNoRows) {
		return op, refuse(CodeNotFound, "operation %s does not exist", id)
	}
	op.AuthorizationID, op.MandateID, op.SubmittedAt, op.ResultAt = auth.String, mandate.String, submitted.String, result.String
	op.Status, op.APIResult, op.Reason = Status(status), api.String, reason.String
	return op, err
}
