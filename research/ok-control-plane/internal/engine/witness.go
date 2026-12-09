package engine

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"time"

	"openkubes.org/research/ok-control-plane/internal/jcs"
	"openkubes.org/research/ok-control-plane/internal/store"
)

// ObservationSchema identifies the witness payload format.
const ObservationSchema = "ok.attestation/v1"

// ObservationRequest asks the witness to read objects for one operation.
type ObservationRequest struct {
	OperationID string      `json:"operation_id"`
	Purpose     string      `json:"purpose"` // verification | reconciliation
	ClusterUID  string      `json:"cluster_uid"`
	Target      TargetRef   `json:"target"`
	Objects     []ObjectRef `json:"objects"`
}

// TargetRef is a target without its UID; the witness reports the UID it found.
type TargetRef struct {
	Namespace string `json:"namespace"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
}

// Observation is the signed payload: what the witness found, when, for which
// operation. It is canonical JSON (ok-jcs-v1).
type Observation struct {
	Schema      string      `json:"schema"`
	Witness     string      `json:"witness"`
	OperationID string      `json:"operation_id"`
	Purpose     string      `json:"purpose"`
	ClusterUID  string      `json:"cluster_uid"`
	Target      TargetRef   `json:"target"`
	TargetUID   string      `json:"target_uid"` // "" when the target is gone
	ObservedAt  string      `json:"observed_at"`
	Objects     []ObjectRef `json:"objects"`
	Observed    [][]Object  `json:"observed"`
}

// SignedObservation is what a Witness returns.
type SignedObservation struct {
	Payload   []byte // canonical JSON of an Observation
	KeyID     string
	Signature []byte // Ed25519 over Payload
}

// Witness observes live state with its own read-only identity and signs what it
// saw. The engine never trusts the observation without checking the signature.
type Witness interface {
	Observe(ctx context.Context, req ObservationRequest) (SignedObservation, error)
}

// WitnessKey is a trusted witness public key and the identity it signs for.
type WitnessKey struct {
	Identity string
	Key      ed25519.PublicKey
}

// SignObservation canonicalizes and signs an observation (witness side).
func SignObservation(key ed25519.PrivateKey, keyID string, o Observation) (SignedObservation, error) {
	raw, err := json.Marshal(o)
	if err != nil {
		return SignedObservation{}, err
	}
	payload, err := jcs.Canonicalize(raw)
	if err != nil {
		return SignedObservation{}, err
	}
	return SignedObservation{Payload: payload, KeyID: keyID, Signature: ed25519.Sign(key, payload)}, nil
}

// accept checks a signed observation against the request it answers and
// returns the attestation to record. Anything unexpected is refused.
func (e *Engine) accept(s SignedObservation, req ObservationRequest, op store.Operation) (store.Attestation, Observation, error) {
	var o Observation
	key, ok := e.cfg.WitnessKeys[s.KeyID]
	if !ok || len(key.Key) != ed25519.PublicKeySize {
		return store.Attestation{}, o, refuse(CodeWitness, "unknown witness key %q", s.KeyID)
	}
	if !ed25519.Verify(key.Key, s.Payload, s.Signature) {
		return store.Attestation{}, o, refuse(CodeWitness, "bad signature from witness key %q", s.KeyID)
	}
	canonical, err := jcs.Canonicalize(s.Payload)
	if err != nil || !bytes.Equal(canonical, s.Payload) {
		return store.Attestation{}, o, refuse(CodeWitness, "observation payload is not canonical JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(s.Payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&o); err != nil {
		return store.Attestation{}, o, refuse(CodeWitness, "observation payload: %v", err)
	}
	observedAt, err := store.ParseTimestamp(o.ObservedAt)
	if err != nil {
		return store.Attestation{}, o, refuse(CodeWitness, "observation time: %v", err)
	}
	claimed, err := store.ParseTimestamp(op.ClaimedAt)
	if err != nil {
		return store.Attestation{}, o, err
	}
	now := e.now()
	switch {
	case o.Schema != ObservationSchema || o.Witness != key.Identity:
		return store.Attestation{}, o, refuse(CodeWitness, "observation schema or witness identity does not match key %q", s.KeyID)
	case o.OperationID != req.OperationID || o.Purpose != req.Purpose || o.ClusterUID != req.ClusterUID || o.Target != req.Target ||
		digest(o.Objects) != digest(req.Objects) || len(o.Observed) != len(req.Objects):
		return store.Attestation{}, o, refuse(CodeWitness, "observation does not answer the request")
	case !observedAt.After(claimed) || observedAt.After(now.Add(maxClockSkew)) || now.Sub(observedAt) > maxObservationAge:
		return store.Attestation{}, o, refuse(CodeWitness, "observation at %s is not fresh", o.ObservedAt)
	}
	observed, err := canonicalJSON(o.Observed)
	if err != nil {
		return store.Attestation{}, o, err
	}
	sum := sha256.Sum256(s.Payload)
	return store.Attestation{
		ID:              store.NewID(),
		OperationID:     op.ID,
		Purpose:         req.Purpose,
		WitnessIdentity: key.Identity,
		KeyID:           s.KeyID,
		ClusterUID:      o.ClusterUID,
		Target:          store.Target{Namespace: o.Target.Namespace, Kind: o.Target.Kind, Name: o.Target.Name, UID: o.TargetUID},
		ObservedAt:      o.ObservedAt,
		Observed:        observed,
		PayloadDigest:   hex.EncodeToString(sum[:]),
		Signature:       base64.StdEncoding.EncodeToString(s.Signature),
	}, o, nil
}

const (
	maxClockSkew      = 5 * time.Second
	maxObservationAge = 60 * time.Second
)
