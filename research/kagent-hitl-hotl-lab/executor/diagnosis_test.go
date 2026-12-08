package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestDiagnosticCredentialCannotAccessMutationTools(t *testing.T) {
	key := "test-read-only-token-with-required-length"
	e := &Engine{}
	handler := e.diagnosticMCP(key)
	for _, name := range []string{"propose_change", "execute_change", "get_proposal"} {
		req := httptest.NewRequest("POST", "/diagnose", bytes.NewBufferString(
			`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`","arguments":{}}}`))
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		var result struct {
			Result struct {
				Error bool `json:"isError"`
			} `json:"result"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || !result.Result.Error {
			t.Fatalf("diagnostic client accessed %s: %s", name, w.Body.String())
		}
	}
}
