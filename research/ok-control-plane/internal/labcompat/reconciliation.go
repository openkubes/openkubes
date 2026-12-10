package labcompat

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/remote"
	"openkubes.org/research/ok-control-plane/internal/store"
)

const ReconciliationPath = "/reconciliation"

var payloadDigestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

// ReconciliationCase identifies a blocking operation independently of the
// recent-proposal compatibility view.
type ReconciliationCase struct {
	OperationID string       `json:"operation_id"`
	ProposalID  string       `json:"proposal_id"`
	Namespace   string       `json:"namespace"`
	Kind        string       `json:"kind"`
	Name        string       `json:"name"`
	Status      store.Status `json:"status"`
	Reason      string       `json:"reason,omitempty"`
	OpenedAt    string       `json:"opened_at"`
}

func reconciliationCase(op store.Operation, openedAt string) ReconciliationCase {
	return ReconciliationCase{
		OperationID: op.ID, ProposalID: op.ProposalID, Namespace: op.Target.Namespace,
		Kind: op.Target.Kind, Name: op.Target.Name, Status: op.Status, Reason: op.Reason, OpenedAt: openedAt,
	}
}

func reconciliationCases(ctx context.Context, s store.Store) ([]ReconciliationCase, error) {
	blocks, err := s.OpenBlocks(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ReconciliationCase, 0, len(blocks))
	for _, block := range blocks {
		op, err := s.Operation(ctx, block.OperationID)
		if err != nil {
			return nil, err
		}
		if op.Status == store.StatusUnknown || op.Status == store.StatusUnverified {
			out = append(out, reconciliationCase(op, block.OpenedAt))
		}
	}
	return out, nil
}

// ReconciliationEvidence exposes only the fields compared by the plugin, not
// the raw Kubernetes objects, plan or attestation payload.
type ReconciliationEvidence struct {
	Case          ReconciliationCase `json:"case"`
	AttestationID string             `json:"attestation_id"`
	PayloadDigest string             `json:"payload_digest"`
	Witness       string             `json:"witness_identity"`
	KeyID         string             `json:"key_id"`
	ObservedAt    string             `json:"observed_at"`
	ExpiresAt     string             `json:"expires_at"`
	Comparison    engine.Comparison  `json:"comparison"`
}

type ReconciliationRequest struct {
	Action         string `json:"action"`
	OperationID    string `json:"operation_id"`
	AttestationID  string `json:"attestation_id,omitempty"`
	PayloadDigest  string `json:"payload_digest,omitempty"`
	Classification string `json:"classification,omitempty"`
	Note           string `json:"note,omitempty"`
}

type ReconciliationReceipt struct {
	ID             string `json:"id"`
	OperationID    string `json:"operation_id"`
	AttestationID  string `json:"attestation_id"`
	Classification string `json:"classification"`
	Status         string `json:"status"`
	BindingDigest  string `json:"binding_digest"`
}

func serveReconciliation(w http.ResponseWriter, r *http.Request, e *engine.Engine, operator store.Principal) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req ReconciliationRequest
	if err := remote.DecodeStrict(r.Body, &req); err != nil || !idPattern.MatchString(req.OperationID) {
		respond(w, http.StatusBadRequest, map[string]string{"error": "Invalid reconciliation request."})
		return
	}
	switch req.Action {
	case "collect":
		if req.AttestationID != "" || req.PayloadDigest != "" || req.Classification != "" || req.Note != "" {
			respond(w, http.StatusBadRequest, map[string]string{"error": "Unexpected fields for collection."})
			return
		}
		ev, err := e.CollectEvidence(r.Context(), req.OperationID, operator)
		if err != nil {
			reconciliationRefusal(w, err)
			return
		}
		respond(w, http.StatusOK, ReconciliationEvidence{
			Case: reconciliationCase(ev.Operation, ev.Operation.ClaimedAt), AttestationID: ev.Attestation.ID,
			PayloadDigest: ev.Attestation.PayloadDigest, Witness: ev.Attestation.WitnessIdentity,
			KeyID: ev.Attestation.KeyID, ObservedAt: ev.Attestation.ObservedAt, ExpiresAt: ev.ExpiresAt, Comparison: ev.Comparison,
		})
	case "acknowledge":
		if !idPattern.MatchString(req.AttestationID) || !payloadDigestPattern.MatchString(req.PayloadDigest) ||
			strings.TrimSpace(req.Note) == "" || len(req.Note) > 2000 || strings.ContainsRune(req.Note, 0) {
			respond(w, http.StatusBadRequest, map[string]string{"error": "Invalid acknowledgement binding or note."})
			return
		}
		rec, err := e.Acknowledge(r.Context(), engine.Acknowledgement{
			OperationID: req.OperationID, AttestationID: req.AttestationID, PayloadDigest: req.PayloadDigest,
			Classification: req.Classification, Note: req.Note, By: operator,
		})
		if err != nil {
			reconciliationRefusal(w, err)
			return
		}
		respond(w, http.StatusOK, ReconciliationReceipt{
			ID: rec.ID, OperationID: rec.OperationID, AttestationID: rec.AttestationID,
			Classification: rec.Classification, Status: rec.Status, BindingDigest: rec.BindingDigest,
		})
	default:
		respond(w, http.StatusBadRequest, map[string]string{"error": "Unsupported reconciliation action."})
	}
}

// Only expected refusal codes cross the private API. Unexpected store or
// transport details stay out of the browser.
func reconciliationRefusal(w http.ResponseWriter, err error) {
	code := engine.Code(err)
	status := http.StatusConflict
	switch code {
	case engine.CodeUnauthenticated, engine.CodeRoleRequired:
		status = http.StatusForbidden
	case store.CodeNotFound:
		status = http.StatusNotFound
	case store.CodeBadRequest:
		status = http.StatusBadRequest
	}
	var er *engine.Refusal
	var sr *store.Refusal
	if !errors.As(err, &er) && !errors.As(err, &sr) {
		status, code = http.StatusServiceUnavailable, "RECONCILIATION_UNAVAILABLE"
	}
	respond(w, status, map[string]string{"error": code})
}
