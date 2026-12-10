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
	"regexp"
	"strings"
)

const hotlJSONMarker = "HOTL_FINAL_JSON_V1"

var operationIDPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
var operationDigestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

const hotlContinuationMarker = "HOTL_ROLLOUT_CONTINUATION_V1"

type hotlToolResult struct {
	body         map[string]json.RawMessage
	tool         string
	continuation bool
	calls        map[string]int
}

func latestHOTLTool(q map[string]json.RawMessage) hotlToolResult {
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
	var result hotlToolResult
	if json.Unmarshal(q["messages"], &messages) != nil || json.Unmarshal(q["tools"], &tools) != nil || len(messages) < 3 {
		return result
	}
	if messages[0].Role != "system" || !strings.Contains(messages[0].Content, hotlJSONMarker) {
		return result
	}
	seen := map[string]bool{}
	for _, t := range tools {
		name := t.Function.Name
		if seen[name] || (name != "inspect_repair" && name != "execute_repair" && name != "propose_rollout_restore" && name != "ask_user") {
			return result
		}
		seen[name] = true
	}
	// Step 9b (D11): the engine-backed repair tier offers the agent only
	// inspect_repair; the old tier offered execute_repair as well.
	if !seen["inspect_repair"] {
		return result
	}
	last := messages[len(messages)-1]
	previousIndex := len(messages) - 2
	if messages[previousIndex].Role == "assistant" && len(messages[previousIndex].Calls) == 0 {
		previousIndex--
	}
	if previousIndex < 1 {
		return result
	}
	previous := messages[previousIndex]
	if last.Role != "tool" || previous.Role != "assistant" || len(previous.Calls) != 1 {
		return result
	}
	name := previous.Calls[0].Function.Name
	if !seen[name] || name == "ask_user" {
		return result
	}
	var body map[string]json.RawMessage
	if json.Unmarshal([]byte(last.Content), &body) != nil {
		return result
	}
	var value string
	if raw, ok := body["output"]; ok {
		if json.Unmarshal(raw, &value) != nil || json.Unmarshal([]byte(value), &body) != nil {
			return result
		}
	} else if raw, ok := body["error"]; ok && json.Unmarshal(raw, &value) == nil && strings.HasPrefix(value, "Tool execution failed. Details: ") {
		if json.Unmarshal([]byte(strings.TrimPrefix(value, "Tool execution failed. Details: ")), &body) != nil {
			return result
		}
	}
	result = hotlToolResult{tool: name, body: body, calls: map[string]int{},
		continuation: seen["propose_rollout_restore"] && strings.Contains(messages[0].Content, hotlContinuationMarker)}
	for _, message := range messages {
		if message.Role == "assistant" {
			for _, call := range message.Calls {
				result.calls[call.Function.Name]++
			}
		}
	}
	return result
}

// Only the opted-in, terminal HOTL generation receives a shape-only schema.
func (result hotlToolResult) terminalTool() string {
	name, body := result.tool, result.body
	if name != "inspect_repair" && name != "execute_repair" {
		return ""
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
		// D11 report states: the detector, not the agent, acts on them.
		switch outcome.Status {
		case "HEALTHY", "REPAIR_PENDING", "APPLIED_UNVERIFIED", "DENIED":
		default:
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

// A pinned repair has exactly one eligible target. Continue its existing
// proposal/execute protocol instead of letting prose end a nonterminal turn.
// The repair executor still computes the patch and independently authorizes it.
func (result hotlToolResult) nextRollbackTool() (string, map[string]string) {
	if !result.continuation || result.calls["execute_repair"] != 0 || result.body["error"] != nil {
		return "", nil
	}
	read := func(key string) string {
		var value string
		_ = json.Unmarshal(result.body[key], &value)
		return value
	}
	switch result.tool {
	case "inspect_repair":
		var allowed bool
		_ = json.Unmarshal(result.body["mandate_allows_restore"], &allowed)
		revision := read("eligible_restore_revision")
		if result.calls["propose_rollout_restore"] == 0 && read("status") == "ROLLOUT_BLOCKED" &&
			allowed && revisionPattern.MatchString(revision) {
			return "propose_rollout_restore", map[string]string{"revision": revision}
		}
	case "propose_rollout_restore":
		id, digest := read("operation_id"), read("digest")
		if result.calls["propose_rollout_restore"] == 1 && read("status") == "PENDING" &&
			operationIDPattern.MatchString(id) && operationDigestPattern.MatchString(digest) {
			return "execute_repair", map[string]string{"operation_id": id, "digest": digest}
		}
	}
	return "", nil
}

func writeHOTLToolCall(w http.ResponseWriter, q map[string]json.RawMessage, name string, args map[string]string) {
	var model string
	var streaming bool
	_ = json.Unmarshal(q["model"], &model)
	_ = json.Unmarshal(q["stream"], &streaming)
	call := map[string]any{"function": map[string]any{"index": 0, "name": name, "arguments": args}}
	frame := map[string]any{"model": model, "done": !streaming, "message": map[string]any{
		"role": "assistant", "content": "", "tool_calls": []any{call},
	}}
	if streaming {
		w.Header().Set("Content-Type", "application/x-ndjson")
	} else {
		w.Header().Set("Content-Type", "application/json")
	}
	if !streaming {
		frame["done_reason"] = "stop"
	}
	enc := json.NewEncoder(w)
	if err := enc.Encode(frame); err != nil || !streaming {
		return
	}
	_ = enc.Encode(map[string]any{"model": model, "done": true, "done_reason": "stop",
		"message": map[string]string{"role": "assistant", "content": ""}})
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
		result := latestHOTLTool(q)
		tool := result.terminalTool()
		var stageMessages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		}
		if json.Unmarshal(q["messages"], &stageMessages) == nil && len(stageMessages) > 0 && stageMessages[0].Role == "system" && strings.Contains(stageMessages[0].Content, hotlJSONMarker) {
			h := sha256.Sum256(raw)
			stage, _ := json.Marshal(map[string]any{"event": "hotl_json_request_v1", "request_sha256": hex.EncodeToString(h[:]), "selected_terminal_tool": tool, "request_base64": base64.StdEncoding.EncodeToString(raw)})
			log.Print(string(stage))
		}

		if name, args := result.nextRollbackTool(); name != "" {
			h := sha256.Sum256(raw)
			audit, _ := json.Marshal(map[string]any{"event": "hotl_rollout_continuation_v1", "request_sha256": hex.EncodeToString(h[:]), "source_tool": result.tool, "next_tool": name})
			log.Print(string(audit))
			writeHOTLToolCall(w, q, name, args)
			return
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
