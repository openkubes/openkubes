package labconsole

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/labcompat"
	"openkubes.org/research/ok-control-plane/internal/store"
	"openkubes.org/research/ok236/executor/operatorui"
)

func (b *Backend) reconcile(ctx context.Context, c operatorui.Command) (json.RawMessage, error) {
	var target destination
	var key string
	switch c.Tier {
	case "hitl":
		target, key = hitlAdmin, b.client.hitlKey
	case "hotl":
		target, key = hotlAdmin, b.client.hotlKey
	default:
		return nil, errors.New("invalid reconciliation tier")
	}
	if err := requireID(c.OperationID); err != nil {
		return nil, err
	}
	req := labcompat.ReconciliationRequest{Action: "collect", OperationID: c.OperationID}
	if c.Action == "collect_reconciliation" {
		var evidence labcompat.ReconciliationEvidence
		if err := b.client.exchange(ctx, target, http.MethodPost, labcompat.ReconciliationPath, key, req, &evidence); err != nil {
			return nil, reconciliationError(err)
		}
		wantWitness, wantKey := witnessIdentity, "lab-verifier-1"
		if c.Tier == "hotl" {
			wantWitness, wantKey = repairWitnessIdentity, "lab-repair-verifier-1"
		}
		if evidence.Case.OperationID != req.OperationID || evidence.Witness != wantWitness || evidence.KeyID != wantKey ||
			!idPattern.MatchString(evidence.AttestationID) || !hexKey.MatchString(evidence.PayloadDigest) ||
			len(evidence.Comparison.Rows) == 0 ||
			(evidence.Case.Status != store.StatusUnknown && evidence.Case.Status != store.StatusUnverified) {
			return nil, errors.New("unexpected reconciliation evidence")
		}
		return json.Marshal(evidence)
	}
	req.Action, req.AttestationID, req.PayloadDigest = "acknowledge", c.AttestationID, c.PayloadDigest
	req.Classification, req.Note = c.Classification, c.Note
	var receipt labcompat.ReconciliationReceipt
	if err := b.client.exchange(ctx, target, http.MethodPost, labcompat.ReconciliationPath, key, req, &receipt); err != nil {
		return nil, reconciliationError(err)
	}
	if receipt.OperationID != req.OperationID || receipt.AttestationID != req.AttestationID || receipt.Classification != req.Classification ||
		!idPattern.MatchString(receipt.ID) || !hexKey.MatchString(receipt.BindingDigest) ||
		(receipt.Status != "COMPLETED" && receipt.Status != "PENDING_APPROVAL") {
		return nil, errors.New("unexpected reconciliation receipt")
	}
	return json.Marshal(receipt)
}

func reconciliationError(err error) error {
	var rejected *refusal
	if errors.As(err, &rejected) {
		switch rejected.message {
		case store.CodeAttestation, store.CodeDigestMismatch:
			return operatorui.ReconciliationRefusal("The witness evidence is stale or does not match. Collect fresh evidence before acknowledging.")
		case store.CodeNotFound, store.CodeOperationState, store.CodeDecisionState:
			return operatorui.ReconciliationRefusal("The operation or its review status changed. Refresh the reconciliation list.")
		case engine.CodeWitnessUnavailable:
			return operatorui.ReconciliationRefusal("The signing witness is unavailable. The target remains blocked.")
		}
	}
	return err
}
