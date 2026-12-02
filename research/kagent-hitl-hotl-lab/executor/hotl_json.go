package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
)

const hotlJSONMarker = "HOTL_FINAL_JSON_V1"

// Only the opted-in, terminal HOTL generation receives a shape-only schema.
// This neither grants authority nor constrains the factual report value.
func finalHOTLTool(q map[string]json.RawMessage) string {
	var messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
		Calls   []struct {
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tool_calls"`
	}
	var tools []struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	}
	if json.Unmarshal(q["messages"], &messages) != nil || json.Unmarshal(q["tools"], &tools) != nil || len(messages) < 3 {
		return ""
	}
	if messages[0].Role != "system" || !strings.Contains(messages[0].Content, hotlJSONMarker) {
		return ""
	}
	seen := map[string]bool{}
	for _, t := range tools {
		if seen[t.Function.Name] || (t.Function.Name != "inspect_repair" && t.Function.Name != "execute_repair" && t.Function.Name != "ask_user") {
			return ""
		}
		seen[t.Function.Name] = true
	}
	if !seen["inspect_repair"] || !seen["execute_repair"] {
		return ""
	}
	last := messages[len(messages)-1]
	previousIndex := len(messages) - 2
	if messages[previousIndex].Role == "assistant" && len(messages[previousIndex].Calls) == 0 {
		previousIndex--
	}
	if previousIndex < 1 {
		return ""
	}
	previous := messages[previousIndex]
	if last.Role != "tool" || previous.Role != "assistant" || len(previous.Calls) != 1 {
		return ""
	}
	name := previous.Calls[0].Function.Name
	if name != "inspect_repair" && name != "execute_repair" {
		return ""
	}
	var body map[string]json.RawMessage
	if json.Unmarshal([]byte(last.Content), &body) != nil {
		return ""
	}
	var text string
	if raw, ok := body["output"]; ok {
		if json.Unmarshal(raw, &text) != nil || json.Unmarshal([]byte(text), &body) != nil {
			return ""
		}
	} else if raw, ok := body["error"]; ok && json.Unmarshal(raw, &text) == nil && strings.HasPrefix(text, "Tool execution failed. Details: ") {
		if json.Unmarshal([]byte(strings.TrimPrefix(text, "Tool execution failed. Details: ")), &body) != nil {
			return ""
		}
	}
	var report string
	var envelope map[string]string
	var outcome struct {
		Status string `json:"operation_status"`
	}
	if json.Unmarshal(body["final_report"], &report) != nil || report == "" || len(report) > 65536 || json.Unmarshal(body["final_response"], &envelope) != nil || len(envelope) != 1 || envelope["final_report"] != report || json.Unmarshal(body["outcome"], &outcome) != nil {
		return ""
	}
	if name == "inspect_repair" {
		if outcome.Status != "HEALTHY" {
			return ""
		}
	} else {
		switch outcome.Status {
		case "VERIFIED", "DENIED", "UNKNOWN", "UNVERIFIED", "APPLIED_UNVERIFIED", "NOT_SUBMITTED", "REFUSED":
		default:
			return ""
		}
	}
	return name
}

// Audit bytes are an unchanged copy of the upstream wire body. No parsing,
// fence removal, replacement, re-generation or successful-output fallback occurs.
type modelWireCapture struct {
	http.ResponseWriter
	raw       bytes.Buffer
	status    int
	truncated bool
}

func (w *modelWireCapture) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}
func (w *modelWireCapture) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(p)
	available := (1 << 20) - w.raw.Len()
	keep := n
	if keep > available {
		keep = available
		w.truncated = true
	}
	if keep > 0 {
		_, _ = w.raw.Write(p[:keep])
	}
	return n, err
}
func (w *modelWireCapture) Flush() {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}
func (w *modelWireCapture) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func hotlFinalJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/chat" || r.URL.EscapedPath() != r.URL.Path {
			next.ServeHTTP(w, r)
			return
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, (8<<20)+1))
		_ = r.Body.Close()
		if err != nil || len(raw) > 8<<20 {
			respond(w, 413, map[string]string{"error": "MODEL_REQUEST_TOO_LARGE"})
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		var q map[string]json.RawMessage
		if json.Unmarshal(raw, &q) != nil {
			next.ServeHTTP(w, r)
			return
		}
		tool := finalHOTLTool(q)
		var stageMessages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		}
		if json.Unmarshal(q["messages"], &stageMessages) == nil && len(stageMessages) > 0 && stageMessages[0].Role == "system" && strings.Contains(stageMessages[0].Content, hotlJSONMarker) {
			h := sha256.Sum256(raw)
			stage, _ := json.Marshal(map[string]any{"event": "hotl_json_request_v1", "request_sha256": hex.EncodeToString(h[:]), "selected_terminal_tool": tool, "request_base64": base64.StdEncoding.EncodeToString(raw)})
			log.Print(string(stage))
		}

		if tool == "" {
			next.ServeHTTP(w, r)
			return
		}
		schema := map[string]any{"type": "object", "additionalProperties": false, "required": []string{"final_report"}, "properties": map[string]any{"final_report": map[string]string{"type": "string"}}}
		q["format"], _ = json.Marshal(schema)
		// The tool step is complete. An already-terminal answer cannot request a retry.
		delete(q, "tools")
		constrained, err := json.Marshal(q)
		if err != nil {
			respond(w, 502, map[string]string{"error": "MODEL_FORMAT_REQUEST_FAILED"})
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(constrained))
		r.ContentLength = int64(len(constrained))
		r.Header.Del("Content-Length")
		capture := &modelWireCapture{ResponseWriter: w}
		next.ServeHTTP(capture, r)
		requestHash := sha256.Sum256(raw)
		forwardHash := sha256.Sum256(constrained)
		audit, _ := json.Marshal(map[string]any{"event": "hotl_final_json_wire_v1", "request_sha256": hex.EncodeToString(requestHash[:]), "forwarded_request_sha256": hex.EncodeToString(forwardHash[:]), "source_tool": tool, "format_profile": "bare-json-report-v1", "http_status": capture.status, "wire_complete": !capture.truncated, "response_wire_base64": base64.StdEncoding.EncodeToString(capture.raw.Bytes())})
		log.Print(string(audit))
	})
}
