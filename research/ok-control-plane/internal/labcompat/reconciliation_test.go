package labcompat

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/store"
)

func TestHITLAdminReconciliationBindsSignedComparison(t *testing.T) {
	f := newFx(t)
	p := f.tool("propose_change", scale("web", "3"))
	g := f.approve(p)
	f.c.lost = &engine.APIError{Code: 500, Message: "lost response"}
	f.refused("execute_change", execArgs(p), "EXECUTION_UNKNOWN")
	l := f.state()
	if len(l.ReconciliationCases) != 1 {
		t.Fatalf("expected one blocked operation: %v", l.ReconciliationCases)
	}
	item := l.ReconciliationCases[0]
	collect := ReconciliationRequest{Action: "collect", OperationID: item.OperationID}
	if item.Status != store.StatusUnknown || item.ProposalID != p["id"] || item.Name != "web" {
		t.Fatalf("unexpected reconciliation scope: %+v", item)
	}
	if code, _ := post(t, f.admin.URL+ReconciliationPath, clientKey, collect); code != http.StatusUnauthorized {
		t.Fatal("agent credential accepted at reconciliation admin")
	}
	if code, _ := post(t, f.mcp.URL+ReconciliationPath, clientKey, collect); code != http.StatusNotFound {
		t.Fatal("reconciliation exposed on agent listener")
	}
	code, body := post(t, f.admin.URL+ReconciliationPath, operatorKey, collect)
	if code != http.StatusOK || body["witness_identity"] != witnessIdentity || body["observed_at"] == nil ||
		body["expires_at"] == nil || body["observed"] != nil || body["actual"] != nil {
		t.Fatalf("unexpected evidence response %d %v", code, body)
	}
	comparison := body["comparison"].(map[string]any)
	if comparison["suggested"] != engine.MatchesIntended {
		t.Fatalf("unexpected suggestion: %v", comparison)
	}
	found := false
	for _, row := range comparison["rows"].([]any) {
		r := row.(map[string]any)
		if r["field"] == "spec.replicas" {
			found = true
			if r["before"] != float64(2) || r["intended"] != float64(3) || r["actual"] != float64(3) {
				t.Fatalf("unexpected replica comparison: %v", r)
			}
		}
	}
	if !found {
		t.Fatal("replica comparison missing")
	}
	ack := ReconciliationRequest{Action: "acknowledge", OperationID: item.OperationID,
		AttestationID: body["attestation_id"].(string), PayloadDigest: strings.Repeat("0", 64),
		Classification: engine.MatchesIntended, Note: "Compared the signed replica count."}
	if code, _ := post(t, f.admin.URL+ReconciliationPath, operatorKey, ack); code != http.StatusConflict {
		t.Fatal("different payload accepted")
	}
	if len(f.state().ReconciliationCases) != 1 {
		t.Fatal("a rejected acknowledgement cleared the block")
	}
	ack.PayloadDigest = body["payload_digest"].(string)
	code, receipt := post(t, f.admin.URL+ReconciliationPath, operatorKey, ack)
	if code != http.StatusOK || receipt["status"] != "COMPLETED" || receipt["operation_id"] != item.OperationID ||
		receipt["attestation_id"] != ack.AttestationID {
		t.Fatalf("unexpected receipt %d %v", code, receipt)
	}
	if replay, _ := post(t, f.admin.URL+ReconciliationPath, operatorKey, ack); replay != http.StatusConflict {
		t.Fatal("acknowledgement replay accepted")
	}
	l = f.state()
	if len(l.ReconciliationCases) != 0 || l.Proposals[p["id"].(string)].Status != "RECONCILED" ||
		!l.Grants[g["id"].(string)].Consumed || f.c.writes != 1 {
		t.Fatal("reconciliation cleared authority or wrote to the cluster")
	}
}

func TestHOTLAdminReconciliationDoesNotResumeSuspendedMandate(t *testing.T) {
	f := newHOTL(t)
	f.repairable("repair-once", 2)
	mandate := f.granted("repair-once", 2)
	f.tick()
	f.fault("repair-once", "p1")
	f.clk.Advance(61 * time.Second)
	f.c.fail = &engine.APIError{Code: 500, Message: "uncertain eviction response"}
	f.tick()
	f.clk.Advance(time.Second)
	l := f.state()
	if len(l.ReconciliationCases) != 1 || l.Mandates[mandate].Status != "SUSPENDED" {
		t.Fatalf("expected blocked operation and suspended mandate: %v %v", l.ReconciliationCases, l.Mandates)
	}
	id := l.ReconciliationCases[0].OperationID
	collect := ReconciliationRequest{Action: "collect", OperationID: id}
	code, ev := post(t, f.admin.URL+ReconciliationPath, operatorKey, collect)
	if code != http.StatusOK || ev["witness_identity"] != RepairVerifierIdentity {
		t.Fatalf("unexpected repair evidence %d %v", code, ev)
	}
	ack := ReconciliationRequest{Action: "acknowledge", OperationID: id,
		AttestationID: ev["attestation_id"].(string), PayloadDigest: ev["payload_digest"].(string),
		Classification: engine.MatchesBefore, Note: "The original pod still exists in the signed readback."}
	f.clk.Advance(121 * time.Second)
	if code, _ := post(t, f.admin.URL+ReconciliationPath, operatorKey, ack); code != http.StatusConflict {
		t.Fatal("expired evidence was accepted")
	}
	code, ev = post(t, f.admin.URL+ReconciliationPath, operatorKey, collect)
	if code != http.StatusOK {
		t.Fatalf("fresh evidence unavailable %d %v", code, ev)
	}
	ack.AttestationID, ack.PayloadDigest = ev["attestation_id"].(string), ev["payload_digest"].(string)
	if code, receipt := post(t, f.admin.URL+ReconciliationPath, operatorKey, ack); code != http.StatusOK || receipt["status"] != "COMPLETED" {
		t.Fatalf("repair acknowledgement %d %v", code, receipt)
	}
	l = f.state()
	if len(l.ReconciliationCases) != 0 || l.Mandates[mandate].Status != "SUSPENDED" || l.Mandates[mandate].Uses != 1 || f.writes() != 1 {
		t.Fatal("reconciliation resumed mandate, consumed another use or wrote to Kubernetes")
	}
}
