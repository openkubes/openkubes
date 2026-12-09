package labcompat

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"openkubes.org/research/ok-control-plane/internal/remote"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// Invoke runs one tool call.
type Invoke func(ctx context.Context, name string, args json.RawMessage) (any, error)

const permissionHint = "A human must record a fresh one-time approval of this exact proposal through the independent operator CLI. Chat and UI approval alone grant no authority."

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// MCP serves the old JSON-RPC transport (server.go mcpTransport): POST only,
// strict decoding, bearer key, tool results as one JSON text item.
func MCP(key string, definitions func() []any, invoke Invoke, hintForPermission string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !remote.Authorized(r, key) {
			respond(w, 401, map[string]string{"error": "UNAUTHORIZED_CLIENT"})
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var req rpcRequest
		if err := remote.DecodeStrict(r.Body, &req); err != nil || req.JSONRPC != "2.0" {
			respond(w, 400, map[string]string{"error": "INVALID_RPC"})
			return
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		switch req.Method {
		case "initialize":
			var init struct {
				Protocol     string `json:"protocolVersion"`
				Capabilities any    `json:"capabilities"`
				ClientInfo   any    `json:"clientInfo"`
			}
			if err := json.Unmarshal(req.Params, &init); err != nil {
				respond(w, 400, map[string]string{"error": "INVALID_INITIALIZE"})
				return
			}
			version := init.Protocol
			if version != "2024-11-05" && version != "2025-03-26" && version != "2025-06-18" {
				version = "2025-03-26"
			}
			result = map[string]any{"protocolVersion": version, "capabilities": map[string]any{"tools": map[string]any{}},
				"serverInfo": map[string]string{"name": "ok236-independent-executor", "version": "0.1.0"}}
		case "ping":
			result = map[string]any{}
		case "tools/list":
			result = map[string]any{"tools": definitions()}
		case "tools/call":
			var call struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
				Meta      any             `json:"_meta,omitempty"`
			}
			if err := remote.DecodeStrict(bytes.NewReader(req.Params), &call); err != nil {
				respond(w, 400, map[string]string{"error": "INVALID_CALL"})
				return
			}
			value, err := invoke(r.Context(), call.Name, call.Arguments)
			if err != nil {
				value = map[string]any{"error": err.Error(), "next_step": nextStep(err.Error(), hintForPermission)}
			}
			text, _ := json.Marshal(value)
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": string(text)}}, "isError": err != nil}
		default:
			respond(w, 200, map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32601, "message": "Method not found"}})
			return
		}
		respond(w, 200, map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	})
}

func nextStep(msg, permission string) string {
	switch {
	case strings.HasPrefix(msg, "PERMISSION_REQUIRED"):
		return permission
	case strings.HasPrefix(msg, "SCOPE_DENIED"), strings.HasPrefix(msg, "REPAIR_SCOPE_DENIED"),
		strings.HasPrefix(msg, "REPAIR_OPERATION_NOT_FOUND"), strings.HasPrefix(msg, "REPAIR_DIGEST_MISMATCH"):
		return "Invalid or unsupported arguments, not a missing approval. Preparing a supported proposal needs no approval. Permissions cannot widen the supported scope."
	}
	return "Report the exact error and stop. An UNKNOWN outcome needs independent read-back and must never be retried automatically."
}
