package engine

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"openkubes.org/research/ok-control-plane/internal/store"
)

// Reconciliation of UNKNOWN and UNVERIFIED operations (spec/reconciliation.md):
// fresh signed evidence, a side-by-side comparison, and a human
// acknowledgement that clears the block. Nothing here ever re-submits,
// compensates, restores authority or resumes a mandate.

// RoleReconciler may collect evidence, acknowledge and approve (spec/identity.md).
const RoleReconciler = "reconciler"

// Refusal codes of the reconciliation API.
const (
	CodeUnauthenticated    = "UNAUTHENTICATED"
	CodeRoleRequired       = "ROLE_REQUIRED"
	CodeWitnessUnavailable = "WITNESS_UNAVAILABLE"
)

// maxNote bounds a reconciliation note and a decision reason (api.openapi.yaml).
const maxNote = 2000

// reconciler checks that p may act on reconciliations: an OIDC principal (a dev
// principal only under a lab policy) holding the reconciler role. Roles are
// set by the caller after authentication (Step 16 maps OIDC groups to roles).
func (e *Engine) reconciler(p store.Principal) error {
	switch {
	case p.ISS == "" || p.SUB == "":
		return refuse(CodeUnauthenticated, "reconciliation needs an authenticated principal")
	case p.AuthMethod != "oidc" && (p.AuthMethod != "dev" || e.cfg.Policy.Spec.Environment != "lab"):
		return refuse(CodeUnauthenticated, "reconciliation needs an OIDC principal (dev only under a lab policy), not %q", p.AuthMethod)
	case !slices.Contains(p.Roles, RoleReconciler):
		return refuse(CodeRoleRequired, "%s does not hold the %s role", p.SUB, RoleReconciler)
	}
	return nil
}

// Evidence is what a reconciler compares: the pinned before-state, the intended
// post-state and the witnessed actual state, with the plugin's suggestion.
type Evidence struct {
	Operation   store.Operation
	Attestation store.Attestation
	Before      any
	Intended    any
	Actual      [][]Object
	Comparison  Comparison
	ExpiresAt   string // acknowledge before this time
}

// operationPlan returns the plugin and the stored plan of an operation.
func (e *Engine) operationPlan(ctx context.Context, op store.Operation) (Plugin, Plan, error) {
	p, err := e.cfg.Store.Proposal(ctx, op.ProposalID)
	if err != nil {
		return nil, Plan{}, err
	}
	pl, err := e.plugin(p.Action)
	if err != nil {
		return nil, Plan{}, err
	}
	plan, err := planOf(p)
	return pl, plan, err
}

func reconcilable(op store.Operation) error {
	if op.Status != store.StatusUnknown && op.Status != store.StatusUnverified {
		return refuse(store.CodeOperationState, "operation %s is %s; only UNKNOWN and UNVERIFIED are reconciled", op.ID, op.Status)
	}
	return nil
}

// CollectEvidence asks the witness for a fresh signed observation of an
// UNKNOWN or UNVERIFIED operation, records it (purpose reconciliation) and
// returns the comparison. It mutates nothing in the cluster.
func (e *Engine) CollectEvidence(ctx context.Context, operationID string, by store.Principal) (Evidence, error) {
	if err := e.reconciler(by); err != nil {
		return Evidence{}, err
	}
	st := e.cfg.Store
	op, err := st.Operation(ctx, operationID)
	if err != nil {
		return Evidence{}, err
	}
	if err := reconcilable(op); err != nil {
		return Evidence{}, err
	}
	if e.cfg.Witness == nil {
		return Evidence{}, refuse(CodeNotVerifiable, "no witness configured")
	}
	pl, plan, err := e.operationPlan(ctx, op)
	if err != nil {
		return Evidence{}, err
	}
	req := ObservationRequest{OperationID: op.ID, Purpose: "reconciliation", ClusterUID: op.ClusterUID,
		Target: TargetRef{Namespace: op.Target.Namespace, Kind: op.Target.Kind, Name: op.Target.Name}, Objects: pl.Observe(plan)}
	signed, err := e.cfg.Witness.Observe(ctx, req)
	if err != nil {
		return Evidence{}, refuse(CodeWitnessUnavailable, "witness: %v", err)
	}
	att, obs, err := e.accept(signed, req, op)
	if err != nil {
		_, _ = st.AppendEvent(ctx, store.Event{Kind: "WITNESS_REJECTED", Actor: by.SUB, OperationID: op.ID,
			Payload: map[string]any{"code": Code(err), "detail": err.Error()}})
		return Evidence{}, err
	}
	att.Verdict = "NOT_EVALUATED"
	if err := st.RecordAttestation(ctx, att); err != nil {
		return Evidence{}, err
	}
	cmp := pl.Suggest(plan, op.TransitionID, obs.Observed)
	if _, err := st.AppendEvent(ctx, store.Event{Kind: "RECONCILIATION_EVIDENCE", Actor: by.SUB, OperationID: op.ID,
		Payload: map[string]any{"attestation_id": att.ID, "suggested": cmp.Suggested}}); err != nil {
		return Evidence{}, err
	}
	observedAt, err := store.ParseTimestamp(att.ObservedAt)
	if err != nil {
		return Evidence{}, err
	}
	maxAge := time.Duration(e.cfg.Policy.Spec.Witness.ReconciliationMaxAgeSeconds) * time.Second
	return Evidence{Operation: op, Attestation: att, Before: plan.Before, Intended: plan.Expected, Actual: obs.Observed,
		Comparison: cmp, ExpiresAt: store.Timestamp(observedAt.Add(maxAge))}, nil
}

// Acknowledgement is a reconciler's classification of an operation against the
// evidence they saw, identified by attestation ID and payload digest.
type Acknowledgement struct {
	OperationID    string
	AttestationID  string
	PayloadDigest  string
	Classification string
	Note           string
	By             store.Principal
}

// Acknowledge opens a reconciliation bound to the evidence, counts it as the
// requester's approval, and completes it when the policy needs no further
// approval: the operation becomes RECONCILED and its block is cleared. The
// suggestion is recomputed from the recorded attestation, never taken from
// the caller.
func (e *Engine) Acknowledge(ctx context.Context, a Acknowledgement) (store.Reconciliation, error) {
	if err := e.reconciler(a.By); err != nil {
		return store.Reconciliation{}, err
	}
	if a.Note == "" || len(a.Note) > maxNote {
		return store.Reconciliation{}, refuse(store.CodeBadRequest, "a note of 1 to %d bytes is required", maxNote)
	}
	st := e.cfg.Store
	op, err := st.Operation(ctx, a.OperationID)
	if err != nil {
		return store.Reconciliation{}, err
	}
	if err := reconcilable(op); err != nil {
		return store.Reconciliation{}, err
	}
	att, err := st.Attestation(ctx, a.AttestationID)
	if err != nil {
		return store.Reconciliation{}, err
	}
	switch {
	case att.OperationID != op.ID || att.Purpose != "reconciliation":
		return store.Reconciliation{}, refuse(store.CodeAttestation, "attestation %s is not reconciliation evidence for operation %s", att.ID, op.ID)
	case att.PayloadDigest != a.PayloadDigest:
		return store.Reconciliation{}, refuse(store.CodeDigestMismatch, "attestation %s has another payload than the one acknowledged", att.ID)
	}
	pl, plan, err := e.operationPlan(ctx, op)
	if err != nil {
		return store.Reconciliation{}, err
	}
	var observed [][]Object
	if err := json.Unmarshal([]byte(att.Observed), &observed); err != nil {
		return store.Reconciliation{}, refuse(store.CodeAttestation, "attestation %s: %v", att.ID, err)
	}
	cmp := pl.Suggest(plan, op.TransitionID, observed)
	rec, err := st.OpenReconciliation(ctx, store.ReconciliationRequest{OperationID: op.ID, AttestationID: att.ID,
		Suggested: cmp.Suggested, Classification: a.Classification, Note: a.Note, RequestedBy: a.By,
		MaxAttestationAge: time.Duration(e.cfg.Policy.Spec.Witness.ReconciliationMaxAgeSeconds) * time.Second})
	if err != nil {
		return store.Reconciliation{}, err
	}
	// The request counts as the requester's approval (spec/identity.md).
	if err := st.RecordDecision(ctx, store.Decision{ID: store.NewID(), SubjectType: "reconciliation", SubjectID: rec.ID,
		SubjectDigest: rec.BindingDigest, Verdict: "approve", Actor: a.By}); err != nil {
		return store.Reconciliation{}, err
	}
	if err := e.complete(ctx, rec.ID); err != nil {
		return store.Reconciliation{}, err
	}
	return st.Reconciliation(ctx, rec.ID)
}

// ReconciliationDecision is a further reconciler's verdict on the binding
// digest of a pending reconciliation (production needs a second reconciler).
type ReconciliationDecision struct {
	ReconciliationID string
	SubjectDigest    string
	Verdict          string // approve | reject
	Reason           string
	By               store.Principal
}

// DecideReconciliation records a decision and completes the reconciliation once
// enough distinct reconcilers approved. A reject closes it; the operation stays
// blocked until a new acknowledgement completes.
func (e *Engine) DecideReconciliation(ctx context.Context, d ReconciliationDecision) (store.Reconciliation, error) {
	if err := e.reconciler(d.By); err != nil {
		return store.Reconciliation{}, err
	}
	if (d.Verdict != "approve" && d.Verdict != "reject") || (d.Verdict == "reject" && d.Reason == "") || len(d.Reason) > maxNote {
		return store.Reconciliation{}, refuse(store.CodeBadRequest, "verdict approve, or reject with a reason of at most %d bytes", maxNote)
	}
	st := e.cfg.Store
	if err := st.RecordDecision(ctx, store.Decision{ID: store.NewID(), SubjectType: "reconciliation", SubjectID: d.ReconciliationID,
		SubjectDigest: d.SubjectDigest, Verdict: d.Verdict, Reason: d.Reason, Actor: d.By}); err != nil {
		return store.Reconciliation{}, err
	}
	if d.Verdict == "approve" {
		if err := e.complete(ctx, d.ReconciliationID); err != nil {
			return store.Reconciliation{}, err
		}
	}
	return st.Reconciliation(ctx, d.ReconciliationID)
}

// complete closes a reconciliation if it has the policy's approvals; missing
// approvals leave it PENDING_APPROVAL.
func (e *Engine) complete(ctx context.Context, id string) error {
	err := e.cfg.Store.CompleteReconciliation(ctx, id, e.cfg.Policy.Spec.Approvals.Reconciliation.Required)
	if Code(err) == store.CodeApprovalsMissing {
		return nil
	}
	return err
}
