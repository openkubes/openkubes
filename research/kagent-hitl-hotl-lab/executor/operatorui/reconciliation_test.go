package operatorui

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestReconciliationRequiresOperatorAndExactTypedBinding(t *testing.T) {
	u := newTestUI(t)
	u.connect(t)
	origin := "http://127.0.0.1:8086"
	ack := map[string]string{"action": "acknowledge_reconciliation", "tier": "hitl", "operation_id": strings.Repeat("a", 32),
		"attestation_id": strings.Repeat("b", 32), "payload_digest": strings.Repeat("c", 64),
		"classification": "MATCHES_INTENDED", "note": "The signed replica count matches."}
	body, _ := json.Marshal(ack)
	for _, c := range []struct {
		origin, csrf string
		auth         bool
		status       int
	}{
		{origin, u.csrf, false, http.StatusUnauthorized},
		{"http://localhost:40821", u.csrf, true, http.StatusForbidden},
		{origin, "", true, http.StatusForbidden},
	} {
		if r := u.do("POST", "/api/action", string(body), c.origin, c.csrf, c.auth); r.Code != c.status {
			t.Fatalf("unauthorized acknowledgement returned %d, want %d", r.Code, c.status)
		}
	}
	for field, value := range map[string]string{
		"operation_id": "", "attestation_id": "", "payload_digest": "forged",
		"note": "  ", "classification": "APPROVED", "tier": "other", "principal": "reconciler",
	} {
		bad := make(map[string]string, len(ack))
		for k, v := range ack {
			bad[k] = v
		}
		bad[field] = value
		data, _ := json.Marshal(bad)
		if r := u.do("POST", "/api/action", string(data), origin, u.csrf, true); r.Code != http.StatusBadRequest {
			t.Fatalf("invalid %s accepted: %d", field, r.Code)
		}
	}
	if len(u.b.calls) != 0 {
		t.Fatal("invalid acknowledgement reached the backend")
	}
	if r := u.do("POST", "/api/action", string(body), origin, u.csrf, true); r.Code != http.StatusOK {
		t.Fatalf("valid acknowledgement refused: %s", r.Body.String())
	}
	if len(u.b.calls) != 1 || u.b.calls[0].AttestationID != ack["attestation_id"] || u.b.calls[0].PayloadDigest != ack["payload_digest"] ||
		u.b.calls[0].Classification != ack["classification"] || u.b.calls[0].Note != ack["note"] {
		t.Fatal("browser evidence binding changed in transit")
	}
}
