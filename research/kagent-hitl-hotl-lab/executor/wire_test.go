package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFlatWireRoundTripKeepsExactAuthority(t *testing.T) {
	for _, action := range []string{"set_ingress_backend", "set_deployment_replicas"} {
		t.Run(action, func(t *testing.T) {
			e, f := testEngine(t)
			name, value := "lab-ingress", "healthy-alt"
			if action == "set_deployment_replicas" {
				name, value = "healthy", "2"
				f.before.Value = 1
			}
			args, _ := json.Marshal(ToolChange{action, namespace, name, value})
			r := httptest.NewRequest("POST", "/mcp", nil)
			result, err := e.call(r, "propose_change", args)
			if err != nil {
				t.Fatal(err)
			}
			data, _ := json.Marshal(result)
			var view struct {
				ID        string          `json:"id"`
				Arguments json.RawMessage `json:"execute_arguments"`
			}
			if err = json.Unmarshal(data, &view); err != nil {
				t.Fatal(err)
			}
			var fields map[string]any
			if err = json.Unmarshal(view.Arguments, &fields); err != nil || len(fields) != 6 || fields["value"] != value {
				t.Fatal("flat schema lost target fields")
			}
			if _, err = e.call(r, "execute_change", view.Arguments); err == nil || !strings.HasPrefix(err.Error(), "PERMISSION_REQUIRED") {
				t.Fatalf("wire call bypassed independent approval: %v", err)
			}
			approved(t, e, e.state.Proposals[view.ID])
			if _, err = e.call(r, "execute_change", view.Arguments); err != nil {
				t.Fatalf("exact flat approved call failed: %v", err)
			}
			if f.writes != 1 {
				t.Fatal("flat call did not execute exactly once")
			}
		})
	}
}

func TestFlatWireRejectsLegacyOptionalFields(t *testing.T) {
	e, f := testEngine(t)
	r := httptest.NewRequest("POST", "/mcp", nil)
	if _, err := e.call(r, "propose_change", json.RawMessage(`{"action":"set_ingress_backend","namespace":"kagent-lab","name":"lab-ingress","value":"healthy-alt","replicas":0}`)); err == nil {
		t.Fatal("legacy optional field accepted")
	}
	if f.writes != 0 {
		t.Fatal("API mutated")
	}
}
