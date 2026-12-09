package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"openkubes.org/research/ok-control-plane/internal/jcs"
)

func jsonRaw(s string) json.RawMessage { return json.RawMessage(s) }

func stringsJSON(v []string) string {
	if v == nil {
		v = []string{}
	}
	b, _ := json.Marshal(v)
	c, _ := jcs.Canonicalize(b)
	return string(c)
}

// InsertProposal stores a proposal as PENDING after recomputing its digests.
func (s *SQLite) InsertProposal(ctx context.Context, p Proposal) error {
	if p.CanonicalizerVersion != jcs.Profile {
		return refuse(CodeBadRequest, "canonicalizer %q is not %s", p.CanonicalizerVersion, jcs.Profile)
	}
	for name, v := range map[string]string{"parameters": p.Parameters, "before": p.Before, "request": p.Request, "expected": p.Expected, "review_artifact": p.ReviewArtifact} {
		if err := canonical(name, v); err != nil {
			return err
		}
	}
	if _, err := ParseTimestamp(p.CreatedAt); err != nil {
		return err
	}
	if _, err := ParseTimestamp(p.ExpiresAt); err != nil {
		return err
	}
	d, err := ProposalDigest(p)
	if err != nil {
		return err
	}
	rd, err := ReviewDigest(p.ReviewArtifact)
	if err != nil {
		return err
	}
	if d != p.Digest || rd != p.ReviewDigest {
		return refuse(CodeDigestMismatch, "proposal %s: digest or review digest does not match its content", p.ID)
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		uid, err := boundCluster(ctx, tx)
		if err != nil {
			return err
		}
		if uid != p.ClusterUID {
			return refuse(CodeClusterMismatch, "proposal for cluster %s, ledger bound to %s", p.ClusterUID, uid)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO proposals (id, cluster_uid, policy_digest, rule_name, action, namespace,
			target_kind, target_name, target_uid, tier, origin, proposer_iss, proposer_sub, auth_method, mandate_id, intent_ref,
			parameters, before_state, request, expected, review_artifact, canonicalizer_version, renderer_version, review_digest,
			digest, created_at, expires_at, status) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,'PENDING')`,
			p.ID, p.ClusterUID, p.PolicyDigest, p.RuleName, p.Action, p.Target.Namespace, p.Target.Kind, p.Target.Name, p.Target.UID,
			p.Tier, p.Origin, p.Proposer.ISS, p.Proposer.SUB, p.Proposer.AuthMethod, nullable(p.MandateID), nullable(p.IntentRef),
			p.Parameters, p.Before, p.Request, p.Expected, p.ReviewArtifact, p.CanonicalizerVersion, p.RendererVersion,
			p.ReviewDigest, p.Digest, p.CreatedAt, p.ExpiresAt); err != nil {
			return err
		}
		_, err = s.appendEvent(ctx, tx, Event{Kind: "PROPOSED", Actor: p.Proposer.SUB, ProposalID: p.ID, MandateID: p.MandateID,
			Payload: map[string]any{"digest": p.Digest, "action": p.Action, "origin": p.Origin, "rule": p.RuleName}})
		return err
	})
}

// subjectDigest returns the digest a decision on the subject must bind, and
// whether the subject is still open for decisions.
func subjectDigest(ctx context.Context, tx *sql.Tx, typ, id string) (digest, review string, open bool, err error) {
	var status string
	switch typ {
	case "proposal":
		err = tx.QueryRowContext(ctx, `SELECT digest, review_digest, status FROM proposals WHERE id = ?`, id).Scan(&digest, &review, &status)
		open = status == "PENDING"
	case "mandate":
		err = tx.QueryRowContext(ctx, `SELECT digest, status FROM mandates WHERE id = ?`, id).Scan(&digest, &status)
		open = status == "PENDING_APPROVAL"
	case "reconciliation":
		err = tx.QueryRowContext(ctx, `SELECT binding_digest, status FROM reconciliations WHERE id = ?`, id).Scan(&digest, &status)
		open = status == "PENDING_APPROVAL"
	default:
		return "", "", false, refuse(CodeBadRequest, "unknown decision subject %q", typ)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, refuse(CodeNotFound, "%s %s does not exist", typ, id)
	}
	return digest, review, open, err
}

// RecordDecision stores a human verdict. It must bind the subject's current
// digest (and, for proposals, the review digest the human saw). A reject closes
// the subject. Agents and services cannot decide: auth_method is oidc or dev.
func (s *SQLite) RecordDecision(ctx context.Context, d Decision) error {
	if d.Actor.AuthMethod != "oidc" && d.Actor.AuthMethod != "dev" {
		return refuse(CodeBadRequest, "decisions need an oidc or dev principal, not %q", d.Actor.AuthMethod)
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		digest, review, open, err := subjectDigest(ctx, tx, d.SubjectType, d.SubjectID)
		if err != nil {
			return err
		}
		if !open {
			return refuse(CodeDecisionState, "%s %s is no longer open for decisions", d.SubjectType, d.SubjectID)
		}
		if d.SubjectDigest != digest || (d.SubjectType == "proposal" && d.ReviewDigest != review) {
			return refuse(CodeDigestMismatch, "decision does not bind the current %s digest", d.SubjectType)
		}
		var earlier int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM decisions WHERE subject_type = ? AND subject_id = ? AND actor_iss = ? AND actor_sub = ?`,
			d.SubjectType, d.SubjectID, d.Actor.ISS, d.Actor.SUB).Scan(&earlier); err != nil {
			return err
		}
		if earlier > 0 {
			return refuse(CodeDecisionState, "%s already decided %s %s", d.Actor.SUB, d.SubjectType, d.SubjectID)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO decisions (id, subject_type, subject_id, subject_digest, review_digest, verdict,
			reason, actor_iss, actor_sub, actor_display, actor_groups, actor_roles, auth_method, created_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			d.ID, d.SubjectType, d.SubjectID, d.SubjectDigest, nullable(d.ReviewDigest), d.Verdict, nullable(d.Reason),
			d.Actor.ISS, d.Actor.SUB, nullable(d.Actor.Display), stringsJSON(d.Actor.Groups), stringsJSON(d.Actor.Roles),
			d.Actor.AuthMethod, s.ts()); err != nil {
			return err
		}
		if d.Verdict == "reject" {
			now := s.ts()
			var err error
			switch d.SubjectType {
			case "proposal":
				_, err = tx.ExecContext(ctx, `UPDATE proposals SET status = 'REJECTED', status_reason = ? WHERE id = ?`, d.Reason, d.SubjectID)
			case "mandate":
				_, err = tx.ExecContext(ctx, `UPDATE mandates SET status = 'REJECTED', status_reason = ?, status_changed_at = ? WHERE id = ?`, d.Reason, now, d.SubjectID)
			case "reconciliation":
				_, err = tx.ExecContext(ctx, `UPDATE reconciliations SET status = 'REJECTED', status_changed_at = ? WHERE id = ?`, now, d.SubjectID)
			}
			if err != nil {
				return err
			}
		}
		ev := Event{Kind: "DECIDED", Actor: d.Actor.SUB, Payload: map[string]any{
			"decision_id": d.ID, "subject_type": d.SubjectType, "subject_id": d.SubjectID, "verdict": d.Verdict}}
		switch d.SubjectType {
		case "proposal":
			ev.ProposalID = d.SubjectID
		case "mandate":
			ev.MandateID = d.SubjectID
		}
		_, err = s.appendEvent(ctx, tx, ev)
		return err
	})
}

// approvals counts distinct approving principals bound to digest and refuses if
// anyone rejected or fewer than required (at least one) approved.
func approvals(ctx context.Context, tx *sql.Tx, typ, id, digest string, required int) error {
	if required < 1 {
		required = 1
	}
	var approve, reject int
	if err := tx.QueryRowContext(ctx, `SELECT
		count(DISTINCT CASE WHEN verdict = 'approve' AND subject_digest = ? THEN actor_iss || ' ' || actor_sub END),
		count(CASE WHEN verdict = 'reject' THEN 1 END)
		FROM decisions WHERE subject_type = ? AND subject_id = ?`, digest, typ, id).Scan(&approve, &reject); err != nil {
		return err
	}
	if reject > 0 {
		return refuse(CodeApprovalsMissing, "%s %s was rejected", typ, id)
	}
	if approve < required {
		return refuse(CodeApprovalsMissing, "%s %s has %d of %d required approvals", typ, id, approve, required)
	}
	return nil
}

// IssueAuthorization turns enough approvals of a PENDING, unexpired, non-detector
// proposal into one-time authority. It expires after ttl, or with the proposal
// if that is sooner.
func (s *SQLite) IssueAuthorization(ctx context.Context, proposalID string, approvalsRequired int, ttl time.Duration) (Authorization, error) {
	if ttl <= 0 {
		return Authorization{}, refuse(CodeBadRequest, "authorization ttl must be positive")
	}
	var a Authorization
	err := s.write(ctx, func(tx *sql.Tx) error {
		var digest, review, status, origin, expires string
		err := tx.QueryRowContext(ctx, `SELECT digest, review_digest, status, origin, expires_at FROM proposals WHERE id = ?`, proposalID).
			Scan(&digest, &review, &status, &origin, &expires)
		if errors.Is(err, sql.ErrNoRows) {
			return refuse(CodeNotFound, "proposal %s does not exist", proposalID)
		}
		if err != nil {
			return err
		}
		now := s.ts()
		switch {
		case status != "PENDING":
			return refuse(CodeProposalState, "proposal %s is %s, not PENDING", proposalID, status)
		case origin == "detector":
			return refuse(CodeProposalState, "detector proposals run under a mandate, not an authorization")
		case expires <= now:
			return refuse(CodeProposalExpired, "proposal %s expired at %s", proposalID, expires)
		}
		if err := approvals(ctx, tx, "proposal", proposalID, digest, approvalsRequired); err != nil {
			return err
		}
		if until := Timestamp(s.now().Add(ttl)); until < expires {
			expires = until
		}
		a = Authorization{ID: NewID(), ProposalID: proposalID, ProposalDigest: digest, ReviewDigest: review, IssuedAt: now, ExpiresAt: expires, Status: "ISSUED"}
		if _, err := tx.ExecContext(ctx, `INSERT INTO authorizations (id, proposal_id, proposal_digest, review_digest, issued_at, expires_at, status, status_changed_at)
			VALUES (?,?,?,?,?,?,'ISSUED',?)`, a.ID, a.ProposalID, a.ProposalDigest, a.ReviewDigest, a.IssuedAt, a.ExpiresAt, now); err != nil {
			return err
		}
		if err := exec1(ctx, tx, refuse(CodeProposalState, "proposal %s changed concurrently", proposalID), `UPDATE proposals SET status = 'AUTHORIZED' WHERE id = ? AND status = 'PENDING'`, proposalID); err != nil {
			return err
		}
		_, err = s.appendEvent(ctx, tx, Event{Kind: "AUTHORIZED", Actor: "system", ProposalID: proposalID, AuthorizationID: a.ID,
			Payload: map[string]any{"proposal_digest": digest, "review_digest": review, "expires_at": expires}})
		return err
	})
	return a, err
}

// RevokeAuthorization revokes an ISSUED authorization. It takes the same write
// lock as Claim, so a revocation committed first always wins.
func (s *SQLite) RevokeAuthorization(ctx context.Context, id string, by Principal) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var proposalID string
		if err := tx.QueryRowContext(ctx, `SELECT proposal_id FROM authorizations WHERE id = ?`, id).Scan(&proposalID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return refuse(CodeNotFound, "authorization %s does not exist", id)
			}
			return err
		}
		if err := exec1(ctx, tx, refuse(CodeAuthorizationState, "authorization %s is not ISSUED", id), `UPDATE authorizations SET status = 'REVOKED', status_changed_at = ?, revoked_by_iss = ?, revoked_by_sub = ?
			WHERE id = ? AND status = 'ISSUED'`, s.ts(), by.ISS, by.SUB, id); err != nil {
			return err
		}
		_, err := s.appendEvent(ctx, tx, Event{Kind: "AUTHORIZATION_REVOKED", Actor: by.SUB, ProposalID: proposalID, AuthorizationID: id, Payload: map[string]any{}})
		return err
	})
}

// InsertMandate stores a standing mandate request as PENDING_APPROVAL.
func (s *SQLite) InsertMandate(ctx context.Context, m Mandate) error {
	if m.CanonicalizerVersion != jcs.Profile {
		return refuse(CodeBadRequest, "canonicalizer %q is not %s", m.CanonicalizerVersion, jcs.Profile)
	}
	if err := canonical("pins", m.Pins); err != nil {
		return err
	}
	if err := canonical("options", m.Options); err != nil {
		return err
	}
	if _, err := ParseTimestamp(m.CreatedAt); err != nil {
		return err
	}
	d, err := MandateDigest(m)
	if err != nil {
		return err
	}
	if d != m.Digest {
		return refuse(CodeDigestMismatch, "mandate %s: digest does not match its content", m.ID)
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		uid, err := boundCluster(ctx, tx)
		if err != nil {
			return err
		}
		if uid != m.ClusterUID {
			return refuse(CodeClusterMismatch, "mandate for cluster %s, ledger bound to %s", m.ClusterUID, uid)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO mandates (id, cluster_uid, policy_digest, rule_name, action, namespace, target_kind,
			target_name, target_uid, pins, options, digest, requested_by_iss, requested_by_sub, auth_method, created_at, ttl_seconds,
			max_uses, uses, min_interval_seconds, status, status_changed_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0,?,'PENDING_APPROVAL',?)`,
			m.ID, m.ClusterUID, m.PolicyDigest, m.RuleName, m.Action, m.Target.Namespace, m.Target.Kind, m.Target.Name, m.Target.UID,
			m.Pins, m.Options, m.Digest, m.RequestedBy.ISS, m.RequestedBy.SUB, m.RequestedBy.AuthMethod, m.CreatedAt, m.TTLSeconds,
			m.MaxUses, m.MinIntervalSeconds, s.ts()); err != nil {
			return err
		}
		_, err = s.appendEvent(ctx, tx, Event{Kind: "MANDATE_REQUESTED", Actor: m.RequestedBy.SUB, MandateID: m.ID,
			Payload: map[string]any{"digest": m.Digest, "action": m.Action, "rule": m.RuleName}})
		return err
	})
}

// ActivateMandate activates an approved mandate under the active policy. Its TTL
// starts now. At most one mandate per target is ACTIVE (unique index).
func (s *SQLite) ActivateMandate(ctx context.Context, id string, approvalsRequired int) (Mandate, error) {
	err := s.write(ctx, func(tx *sql.Tx) error {
		m, err := mandateRow(ctx, tx, id)
		if err != nil {
			return err
		}
		if m.Status != "PENDING_APPROVAL" {
			return refuse(CodeMandateState, "mandate %s is %s, not PENDING_APPROVAL", id, m.Status)
		}
		active, err := activePolicy(ctx, tx)
		if err != nil {
			return err
		}
		if active != m.PolicyDigest {
			return refuse(CodePolicyChanged, "mandate %s was requested under another policy", id)
		}
		if err := approvals(ctx, tx, "mandate", id, m.Digest, approvalsRequired); err != nil {
			return err
		}
		now := s.now()
		if err := exec1(ctx, tx, refuse(CodeMandateState, "mandate %s changed concurrently", id), `UPDATE mandates SET status = 'ACTIVE', activated_at = ?, expires_at = ?, status_changed_at = ?
			WHERE id = ? AND status = 'PENDING_APPROVAL'`, Timestamp(now), Timestamp(now.Add(time.Duration(m.TTLSeconds)*time.Second)), Timestamp(now), id); err != nil {
			return err
		}
		_, err = s.appendEvent(ctx, tx, Event{Kind: "MANDATE_ACTIVATED", Actor: "system", MandateID: id, Payload: map[string]any{"digest": m.Digest}})
		return err
	})
	if err != nil {
		return Mandate{}, err
	}
	return s.Mandate(ctx, id)
}

// RevokeMandate ends an ACTIVE or PENDING_APPROVAL mandate. Like
// RevokeAuthorization it serializes with Claim.
func (s *SQLite) RevokeMandate(ctx context.Context, id string, by Principal, reason string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if err := exec1(ctx, tx, refuse(CodeMandateState, "mandate %s is not ACTIVE or PENDING_APPROVAL", id), `UPDATE mandates SET status = 'REVOKED', status_reason = ?, status_changed_at = ?
			WHERE id = ? AND status IN ('ACTIVE', 'PENDING_APPROVAL')`, nullable(reason), s.ts(), id); err != nil {
			return err
		}
		_, err := s.appendEvent(ctx, tx, Event{Kind: "MANDATE_REVOKED", Actor: by.SUB, MandateID: id, Payload: map[string]any{"reason": reason}})
		return err
	})
}

// Mandate reads one mandate.
func (s *SQLite) Mandate(ctx context.Context, id string) (Mandate, error) {
	var m Mandate
	err := s.read(ctx, func(tx *sql.Tx) error {
		var err error
		m, err = mandateRow(ctx, tx, id)
		return err
	})
	return m, err
}

func mandateRow(ctx context.Context, tx *sql.Tx, id string) (Mandate, error) {
	var m Mandate
	var activated, expires, last, reason sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT id, cluster_uid, policy_digest, rule_name, action, namespace, target_kind, target_name,
		target_uid, pins, options, digest, requested_by_iss, requested_by_sub, auth_method, created_at, ttl_seconds, max_uses,
		min_interval_seconds, activated_at, expires_at, uses, last_submission_at, status, status_reason FROM mandates WHERE id = ?`, id).
		Scan(&m.ID, &m.ClusterUID, &m.PolicyDigest, &m.RuleName, &m.Action, &m.Target.Namespace, &m.Target.Kind, &m.Target.Name,
			&m.Target.UID, &m.Pins, &m.Options, &m.Digest, &m.RequestedBy.ISS, &m.RequestedBy.SUB, &m.RequestedBy.AuthMethod,
			&m.CreatedAt, &m.TTLSeconds, &m.MaxUses, &m.MinIntervalSeconds, &activated, &expires, &m.Uses, &last, &m.Status, &reason)
	if errors.Is(err, sql.ErrNoRows) {
		return m, refuse(CodeNotFound, "mandate %s does not exist", id)
	}
	m.CanonicalizerVersion = jcs.Profile // v1 schema has no column; only one profile exists
	m.ActivatedAt, m.ExpiresAt, m.LastSubmissionAt, m.StatusReason = activated.String, expires.String, last.String, reason.String
	return m, err
}

// Proposal reads one proposal.
func (s *SQLite) Proposal(ctx context.Context, id string) (Proposal, error) {
	var p Proposal
	err := s.read(ctx, func(tx *sql.Tx) error {
		var err error
		p, err = proposalRow(ctx, tx, id)
		return err
	})
	return p, err
}

func proposalRow(ctx context.Context, tx *sql.Tx, id string) (Proposal, error) {
	var p Proposal
	var mandate, intent sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT id, cluster_uid, policy_digest, rule_name, action, namespace, target_kind, target_name,
		target_uid, tier, origin, proposer_iss, proposer_sub, auth_method, mandate_id, intent_ref, parameters, before_state, request,
		expected, review_artifact, canonicalizer_version, renderer_version, review_digest, digest, created_at, expires_at, status
		FROM proposals WHERE id = ?`, id).Scan(&p.ID, &p.ClusterUID, &p.PolicyDigest, &p.RuleName, &p.Action, &p.Target.Namespace,
		&p.Target.Kind, &p.Target.Name, &p.Target.UID, &p.Tier, &p.Origin, &p.Proposer.ISS, &p.Proposer.SUB, &p.Proposer.AuthMethod,
		&mandate, &intent, &p.Parameters, &p.Before, &p.Request, &p.Expected, &p.ReviewArtifact, &p.CanonicalizerVersion,
		&p.RendererVersion, &p.ReviewDigest, &p.Digest, &p.CreatedAt, &p.ExpiresAt, &p.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return p, refuse(CodeNotFound, "proposal %s does not exist", id)
	}
	p.MandateID, p.IntentRef = mandate.String, intent.String
	return p, err
}

// ActiveMandates lists the ACTIVE mandates, oldest first.
func (s *SQLite) ActiveMandates(ctx context.Context) ([]Mandate, error) {
	var out []Mandate
	err := s.read(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id FROM mandates WHERE status = 'ACTIVE' ORDER BY activated_at, id`)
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
			m, err := mandateRow(ctx, tx, id)
			if err != nil {
				return err
			}
			out = append(out, m)
		}
		return nil
	})
	return out, err
}

// Authorization reads one authorization.
func (s *SQLite) Authorization(ctx context.Context, id string) (Authorization, error) {
	var a Authorization
	err := s.read(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT id, proposal_id, proposal_digest, review_digest, issued_at, expires_at, status
			FROM authorizations WHERE id = ?`, id).Scan(&a.ID, &a.ProposalID, &a.ProposalDigest, &a.ReviewDigest, &a.IssuedAt, &a.ExpiresAt, &a.Status)
		if errors.Is(err, sql.ErrNoRows) {
			return refuse(CodeNotFound, "authorization %s does not exist", id)
		}
		return err
	})
	return a, err
}
