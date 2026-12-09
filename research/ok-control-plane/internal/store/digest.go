package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"openkubes.org/research/ok-control-plane/internal/jcs"
)

// TimeFormat is the fixed-width UTC store timestamp (sortable as text).
const TimeFormat = "2006-01-02T15:04:05.000000Z"

// Timestamp renders t in TimeFormat.
func Timestamp(t time.Time) string { return t.UTC().Format(TimeFormat) }

// ParseTimestamp parses a TimeFormat timestamp strictly.
func ParseTimestamp(s string) (time.Time, error) {
	t, err := time.Parse(TimeFormat, s)
	if err != nil || Timestamp(t) != s {
		return time.Time{}, refuse(CodeBadRequest, "timestamp %q is not %s", s, TimeFormat)
	}
	return t, nil
}

// NewID returns a 128-bit random id as 32 lowercase hex chars.
func NewID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("store: random id: %v", err))
	}
	return hex.EncodeToString(b)
}

// canonical refuses text that is not already ok-jcs-v1 canonical JSON, so the
// stored text is exactly what every digest covers.
func canonical(field, text string) error {
	c, err := jcs.Canonicalize([]byte(text))
	if err != nil {
		return refuse(CodeNotCanonical, "%s: %v", field, err)
	}
	if string(c) != text {
		return refuse(CodeNotCanonical, "%s is not canonical JSON", field)
	}
	return nil
}

// digestOf is sha256(JCS(v)) in lowercase hex.
func digestOf(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	c, err := jcs.Canonicalize(raw)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(c)
	return hex.EncodeToString(sum[:]), nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func target(t Target) map[string]any {
	return map[string]any{"namespace": t.Namespace, "kind": t.Kind, "name": t.Name, "uid": t.UID}
}

// ProposalDigest computes proposal.digest (spec/engine.md §3). JSON fields must
// already be canonical.
func ProposalDigest(p Proposal) (string, error) {
	return digestOf(map[string]any{
		"schema":        "ok.proposal/v1",
		"canonicalizer": p.CanonicalizerVersion,
		"cluster_uid":   p.ClusterUID,
		"policy_digest": p.PolicyDigest,
		"rule_name":     p.RuleName,
		"action":        p.Action,
		"target":        target(p.Target),
		"parameters":    json.RawMessage(p.Parameters),
		"before":        json.RawMessage(p.Before),
		"request":       json.RawMessage(p.Request),
		"expected":      json.RawMessage(p.Expected),
		"origin":        p.Origin,
		"mandate_id":    nullable(p.MandateID),
		"created_at":    p.CreatedAt,
		"expires_at":    p.ExpiresAt,
	})
}

// ReviewDigest computes review_digest = sha256(JCS(review_artifact)).
func ReviewDigest(reviewArtifact string) (string, error) {
	return digestOf(json.RawMessage(reviewArtifact))
}

// MandateDigest computes mandate.digest (spec/engine.md §3).
func MandateDigest(m Mandate) (string, error) {
	return digestOf(map[string]any{
		"schema":               "ok.mandate/v1",
		"canonicalizer":        m.CanonicalizerVersion,
		"cluster_uid":          m.ClusterUID,
		"policy_digest":        m.PolicyDigest,
		"rule_name":            m.RuleName,
		"action":               m.Action,
		"target":               target(m.Target),
		"pins":                 json.RawMessage(m.Pins),
		"options":              json.RawMessage(m.Options),
		"ttl_seconds":          m.TTLSeconds,
		"max_uses":             m.MaxUses,
		"min_interval_seconds": m.MinIntervalSeconds,
		"created_at":           m.CreatedAt,
	})
}

// BindingDigest computes reconciliation.binding_digest (spec/engine.md §3).
func BindingDigest(operationID, attestationID, attestationPayloadDigest, classification, note string) (string, error) {
	return digestOf(map[string]any{
		"schema":                     "ok.reconciliation/v1",
		"operation_id":               operationID,
		"attestation_id":             attestationID,
		"attestation_payload_digest": attestationPayloadDigest,
		"classification":             classification,
		"note":                       note,
	})
}

// RequestDigest computes request_digest = sha256(JCS(request)).
func RequestDigest(request string) (string, error) {
	return digestOf(json.RawMessage(request))
}
