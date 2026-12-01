package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProposalFinalReportRequiresActualStatusRead(t *testing.T) {
	e, f := testEngine(t)
	r := httptest.NewRequest("POST", "/mcp", nil)
	v, err := e.call(r, "propose_change", json.RawMessage(`{"action":"set_ingress_backend","namespace":"kagent-lab","name":"lab-ingress","value":"healthy-alt"}`))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(v)
	var proposed map[string]any
	_ = json.Unmarshal(data, &proposed)
	if proposed["final_report"] != nil {
		t.Fatal("proposal supplied a final decision report")
	}
	p := e.state.Proposals[proposed["id"].(string)]
	reason := "Keep current traffic."
	if _, err = e.decision(p.ID, p.Digest, "test-human", "one-time", "reject", reason, 0); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"proposal_id": p.ID})
	v, err = e.call(r, "get_proposal", args)
	if err != nil {
		t.Fatal(err)
	}
	data, _ = json.Marshal(v)
	var got map[string]any
	_ = json.Unmarshal(data, &got)
	final, _ := got["final_report"].(string)
	if got["status"] != "REJECTED" || got["terminal"] != true || !strings.Contains(final, "Proposal status: REJECTED.") || !strings.Contains(final, reason) || f.writes != 0 {
		t.Fatalf("missing durable rejection report: %s", data)
	}
}

func TestRepairReportsActualCountsAndIndependentReplacement(t *testing.T) {
	e, f, _ := repairTestEngine(t)
	f.state.DeploymentReplicas = 2
	repairGrant(t, e)
	p := repairProposal(t, e)
	got, err := e.execute(context.Background(), p.ID, p.Digest)
	if err != nil {
		t.Fatal(err)
	}
	report := repairModelReport(got, got.Before, "")
	o := report.Outcome
	if !o.Verified || o.Status != "VERIFIED" || o.DeploymentReplicas == nil || *o.DeploymentReplicas != 2 || o.ReadyPods != 2 || o.PDBRequiredHealthy != 1 || o.PreservedPods == nil || *o.PreservedPods != 1 || o.ReplacementPods == nil || *o.ReplacementPods != 1 {
		t.Fatalf("conflated deployment/PDB or replacement counts: %+v", o)
	}
	for _, which := range []string{"no-witness", "self", "old-target", "api-ack", "replay", "unknown-replicas"} {
		t.Run(which, func(t *testing.T) {
			copy := *got
			w := *got.Witness
			w.Observed.Pods = append([]RepairPod(nil), w.Observed.Pods...)
			copy.Witness = &w
			failure := ""
			switch which {
			case "no-witness":
				copy.Witness = nil
			case "self":
				w.Identity = repairIdentity
			case "old-target":
				w.Observed.Pods[1].UID = p.Pod.UID
			case "api-ack":
				copy.Status = "APPLIED_UNVERIFIED"
			case "replay":
				failure = "REPAIR_NOT_PENDING_OR_EXPIRED"
			case "unknown-replicas":
				w.Observed.DeploymentReplicas = 0
			}
			report := repairModelReport(&copy, copy.Before, failure)
			if report.Outcome.Verified || report.Outcome.ReplacementPods != nil || report.Outcome.ObservationSource == "independent_readback" {
				t.Fatalf("report invented independent verification: %s %+v", which, report)
			}
		})
	}
}

func TestRepairMCPErrorRetainsDurableDenialAndErrorFlag(t *testing.T) {
	e, f, _ := repairTestEngine(t)
	f.state.DeploymentReplicas = 2
	p := repairProposal(t, e)
	request, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": "denial", "method": "tools/call", "params": map[string]any{"name": "execute_repair", "arguments": map[string]string{"operation_id": p.ID, "digest": p.Digest}}})
	key := strings.Repeat("a", 64)
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader(string(request)))
	r.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	mcpTransport(key, repairTools, e.call, "No authority.").ServeHTTP(w, r)
	var rpc struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &rpc); err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Error string `json:"error"`
		ModelReport
	}
	if len(rpc.Result.Content) != 1 {
		t.Fatal("missing MCP error content")
	}
	if err := json.Unmarshal([]byte(rpc.Result.Content[0].Text), &payload); err != nil {
		t.Fatal(err)
	}
	if !rpc.Result.IsError || !strings.HasPrefix(payload.Error, "PERMISSION_REQUIRED") || payload.Outcome.Status != "DENIED" || payload.Outcome.Verified || !strings.Contains(payload.FinalReport, "Operation status: DENIED.") || f.calls != 0 || len(e.state.Mandates) != 0 {
		t.Fatalf("MCP denial lost actual terminal report/error semantics: %s", w.Body.String())
	}
	// Bad binding cannot expose a different operation's report.
	_, err := e.call(r, "execute_repair", json.RawMessage(`{"operation_id":"unknown","digest":"wrong"}`))
	if err == nil {
		t.Fatal("unknown operation accepted")
	}
	args, _ := json.Marshal(map[string]string{"operation_id": p.ID, "digest": "wrong"})
	v, err := e.call(r, "execute_repair", args)
	if err == nil || v != nil {
		t.Fatal("unbound error leaked an outcome report")
	}
}

func TestRepairReportDoesNotInferMissingDesiredReplicas(t *testing.T) {
	e, f, _ := repairTestEngine(t)
	// Historical snapshots have no Deployment replica field. PDB=1 is not a fallback.
	f.state.DeploymentReplicas = 0
	p := repairProposal(t, e)
	data, _ := json.Marshal(p.Before)
	if strings.Contains(string(data), "deployment_desired_replicas") {
		t.Fatal("legacy zero field changed recorded digest input")
	}
	report := repairModelReport(p, p.Before, "")
	if report.Outcome.DeploymentReplicas != nil || !strings.Contains(report.FinalReport, "Deployment desired replicas: unknown (not recorded)") {
		t.Fatal("missing Deployment replicas inferred from PDB")
	}
}
