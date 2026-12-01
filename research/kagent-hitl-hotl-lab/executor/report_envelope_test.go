package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func repairReportWire(t *testing.T, e *RepairEngine, name string, args any) (map[string]any, bool) {
	t.Helper()
	request, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": "format-test", "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
	if err != nil {
		t.Fatal(err)
	}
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
	if err = json.Unmarshal(w.Body.Bytes(), &rpc); err != nil || len(rpc.Result.Content) != 1 {
		t.Fatalf("invalid report RPC: %s", w.Body.String())
	}
	var body map[string]any
	if err = json.Unmarshal([]byte(rpc.Result.Content[0].Text), &body); err != nil {
		t.Fatal(err)
	}
	return body, rpc.Result.IsError
}

func requireFinalEnvelope(t *testing.T, body map[string]any, status string) {
	t.Helper()
	response, ok := body["final_response"].(map[string]any)
	if !ok || len(response) != 1 {
		t.Fatalf("missing single-field final response for %s: %+v", status, body)
	}
	if response["final_report"] != body["final_report"] || !strings.Contains(response["final_report"].(string), "Operation status: "+status+".") {
		t.Fatalf("final response differs from recorded report for %s: %+v", status, body)
	}
}

func TestRepairFinalResponseSurvivesRevokedError(t *testing.T) {
	e, f, _ := repairTestEngine(t)
	f.state.DeploymentReplicas = 2
	g := repairGrant(t, e)
	p := repairProposal(t, e)
	if err := e.stop(); err != nil {
		t.Fatal(err)
	}
	body, isError := repairReportWire(t, e, "execute_repair", map[string]string{"operation_id": p.ID, "digest": p.Digest})
	if !isError || body["error"] != "MANDATE_REVOKED_OR_STOPPED" || f.calls != 0 || g.Uses != 0 || e.state.Mandates[g.ID].Uses != 0 || !e.state.Stopped {
		t.Fatalf("formatting changed revocation enforcement: %+v", body)
	}
	requireFinalEnvelope(t, body, "DENIED")
	hint, _ := body["next_step"].(string)
	if !strings.Contains(hint, "final_response") || !strings.Contains(hint, "JSON") || !strings.Contains(hint, "Markdown") {
		t.Fatalf("denial guidance does not require the JSON final response: %q", hint)
	}
	body, isError = repairReportWire(t, e, "execute_repair", map[string]string{"operation_id": "unknown", "digest": p.Digest})
	if !isError || body["final_response"] != nil || body["final_report"] != nil {
		t.Fatalf("unbound error supplied a final response: %+v", body)
	}
}

func TestRepairFinalResponseForVerifiedAndHealthyTools(t *testing.T) {
	e, f, _ := repairTestEngine(t)
	f.state.DeploymentReplicas = 2
	repairGrant(t, e)
	p := repairProposal(t, e)
	body, isError := repairReportWire(t, e, "execute_repair", map[string]string{"operation_id": p.ID, "digest": p.Digest})
	if isError || f.calls != 1 {
		t.Fatalf("verified repair unavailable: %+v", body)
	}
	requireFinalEnvelope(t, body, "VERIFIED")
	body, isError = repairReportWire(t, e, "inspect_repair", map[string]string{"namespace": "kagent-lab", "name": "repair-once"})
	if isError || f.calls != 1 {
		t.Fatalf("healthy inspection changed workload: %+v", body)
	}
	requireFinalEnvelope(t, body, "HEALTHY")
}
