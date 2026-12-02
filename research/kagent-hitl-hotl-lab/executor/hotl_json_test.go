package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const modelFencedWire = "{\"message\":{\"role\":\"assistant\",\"content\":\"```json\\n{}\\n```\"},\"done\":true}"

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }
func finalModelRequest() map[string]any {
	report := map[string]any{"error": "MANDATE_REVOKED_OR_STOPPED", "final_report": "Request failed: MANDATE_REVOKED_OR_STOPPED.\nOperation status: DENIED.", "final_response": map[string]string{"final_report": "Request failed: MANDATE_REVOKED_OR_STOPPED.\nOperation status: DENIED."}, "outcome": map[string]any{"operation_status": "DENIED", "verified": false}}
	details, _ := json.Marshal(report)
	response, _ := json.Marshal(map[string]string{"error": "Tool execution failed. Details: " + string(details)})
	return map[string]any{"model": "fixed-model", "stream": true, "options": map[string]any{"num_ctx": 32768}, "messages": []any{
		map[string]any{"role": "system", "content": "HOTL_FINAL_JSON_V1. Report only recorded facts."},
		map[string]any{"role": "user", "content": "Check the fixed fixture."},
		map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"function": map[string]any{"name": "execute_repair", "arguments": map[string]string{"operation_id": "operation", "digest": "digest"}}}}},
		map[string]any{"role": "tool", "content": string(response)},
	}, "tools": []any{map[string]any{"type": "function", "function": map[string]string{"name": "inspect_repair"}}, map[string]any{"type": "function", "function": map[string]string{"name": "execute_repair"}}}}
}
func runModelBoundary(t *testing.T, request map[string]any) (map[string]any, string) {
	t.Helper()
	b, _ := json.Marshal(request)
	var received map[string]any
	// A provider ignoring format still produces fenced text here. The boundary
	// must forward these bytes unchanged; the strict checker must reject them.
	wire := modelFencedWire
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(data, &received); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = io.WriteString(w, wire)
	})
	w := httptest.NewRecorder()
	hotlFinalJSON(next).ServeHTTP(w, httptest.NewRequest("POST", "/api/chat", strings.NewReader(string(b))))
	return received, w.Body.String()
}
func TestHOTLFinalRequestUsesGenerationSchemaWithoutChangingFacts(t *testing.T) {
	q := finalModelRequest()
	got, wire := runModelBoundary(t, q)
	schema, ok := got["format"].(map[string]any)
	if !ok || schema["type"] != "object" || schema["additionalProperties"] != false || !reflect.DeepEqual(schema["required"], []any{"final_report"}) {
		t.Fatalf("final generation lacks strict JSON schema: %+v", got["format"])
	}
	props := schema["properties"].(map[string]any)
	p := props["final_report"].(map[string]any)
	if len(props) != 1 || p["type"] != "string" || p["enum"] != nil || p["const"] != nil {
		t.Fatal("generation schema forced recorded facts instead of only JSON shape")
	}
	if got["tools"] != nil {
		t.Fatal("terminal response still exposes tools for a retry")
	}
	if string(mustJSON(got["messages"])) != string(mustJSON(q["messages"])) || !reflect.DeepEqual(got["options"], map[string]any{"num_ctx": float64(32768)}) || got["model"] != "fixed-model" || got["stream"] != true {
		t.Fatal("format constraint changed inference inputs beyond terminal tool removal/schema")
	}
	if wire != modelFencedWire {
		t.Fatal("gateway stripped code fences after inference")
	}
}
func TestHOTLToolPlanningAndOtherAgentsRemainUnconstrained(t *testing.T) {
	for _, scenario := range []string{"first-turn", "pending", "other-agent", "permission-loop", "stale-result", "wrong-tool", "bad-envelope"} {
		t.Run(scenario, func(t *testing.T) {
			q := finalModelRequest()
			m := q["messages"].([]any)
			switch scenario {
			case "first-turn":
				q["messages"] = m[:2]
			case "pending":
				m[3].(map[string]any)["content"] = `{"output":"{\"status\":\"PENDING\",\"operation_id\":\"new\"}"}`
			case "other-agent":
				m[0].(map[string]any)["content"] = "Inspect only."
			case "permission-loop":
				m[0].(map[string]any)["content"] = "Interactive future permission choices."
				q["tools"] = append(q["tools"].([]any), map[string]any{"type": "function", "function": map[string]string{"name": "ask_user"}})
			case "stale-result":
				q["messages"] = append(m, map[string]any{"role": "user", "content": "A new question."})
			case "wrong-tool":
				m[2].(map[string]any)["tool_calls"] = []any{map[string]any{"function": map[string]string{"name": "get_proposal"}}}
			case "bad-envelope":
				m[3].(map[string]any)["content"] = `{"final_report":"actual","final_response":{"final_report":"forged"}}`
			}
			got, _ := runModelBoundary(t, q)
			if got["format"] != nil || got["tools"] == nil {
				t.Fatalf("non-final request constrained: %s", scenario)
			}
		})
	}
}

func TestHOTLHealthyAndMixedAssistantFinalTurns(t *testing.T) {
	for _, phase := range []string{"HEALTHY", "VERIFIED"} {
		t.Run(phase, func(t *testing.T) {
			q := finalModelRequest()
			m := q["messages"].([]any)
			response := map[string]any{"final_report": "Operation status: " + phase + ".", "final_response": map[string]string{"final_report": "Operation status: " + phase + "."}, "outcome": map[string]string{"operation_status": phase}}
			body, _ := json.Marshal(response)
			wrapped, _ := json.Marshal(map[string]string{"output": string(body)})
			m[3].(map[string]any)["content"] = string(wrapped)
			if phase == "HEALTHY" {
				m[2].(map[string]any)["tool_calls"] = []any{map[string]any{"function": map[string]string{"name": "inspect_repair"}}}
			}
			q["messages"] = []any{m[0], m[1], m[2], map[string]string{"role": "assistant", "content": "Checking the result."}, m[3]}
			q["tools"] = append(q["tools"].([]any), map[string]any{"type": "function", "function": map[string]string{"name": "ask_user"}})
			got, _ := runModelBoundary(t, q)
			if got["format"] == nil {
				t.Fatalf("valid final turn lacks constrained generation: %s", phase)
			}
		})
	}
}
