package main

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func authorized(r *http.Request, key string) bool {
	return len(key) >= 32 && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) == 1
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func (e *Engine) mcp(key string) http.Handler {
	return mcpTransport(key, toolDefinitions, e.call, "A human must record a fresh one-time approval of this exact proposal through the independent operator CLI. Chat and UI approval alone grant no authority.")
}

func (e *Engine) diagnosticMCP(key string) http.Handler {
	definitions := func() []any { return []any{inspectDeploymentTool()} }
	return mcpTransport(key, definitions, func(r *http.Request, name string, args json.RawMessage) (any, error) {
		if name != "inspect_deployment" {
			return nil, fmt.Errorf("SCOPE_DENIED: diagnostic client is read-only")
		}
		return e.call(r, name, args)
	}, "")
}

func mcpTransport(key string, definitions func() []any, invoke func(*http.Request, string, json.RawMessage) (any, error), permissionHint string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, key) {
			respond(w, 401, map[string]string{"error": "UNAUTHORIZED_CLIENT"})
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var req rpcRequest
		if err := decodeStrict(r.Body, &req); err != nil || req.JSONRPC != "2.0" {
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
			result = map[string]any{"protocolVersion": version, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "ok236-independent-executor", "version": "0.1.0"}}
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
			if err := decodeStrict(bytes.NewReader(req.Params), &call); err != nil {
				respond(w, 400, map[string]string{"error": "INVALID_CALL"})
				return
			}
			value, err := invoke(r, call.Name, call.Arguments)
			if err != nil {
				hint := "Report the exact error and stop. An UNKNOWN outcome needs independent read-back and must never be retried automatically."
				if strings.HasPrefix(err.Error(), "PERMISSION_REQUIRED") {
					hint = permissionHint
				} else if strings.HasPrefix(err.Error(), "SCOPE_DENIED") || strings.HasPrefix(err.Error(), "REPAIR_SCOPE_DENIED") || strings.HasPrefix(err.Error(), "REPAIR_OPERATION_NOT_FOUND") || strings.HasPrefix(err.Error(), "REPAIR_DIGEST_MISMATCH") {
					hint = "Invalid or unsupported arguments, not a missing approval. Preparing a supported proposal needs no approval. Permissions cannot widen the supported scope."
				}
				detail := map[string]any{"error": err.Error(), "next_step": hint}
				// An error remains an MCP error. Only a scoped, persisted outcome
				// report may supplement it; model prose cannot create this report.
				if report, ok := value.(ModelReport); ok {
					detail["outcome"] = report.Outcome
					detail["final_report"] = report.FinalReport
					detail["final_response"] = report.FinalResponse
					detail["next_step"] = "Return the final_response object verbatim as the complete final JSON answer. It has exactly one final_report string field. No Markdown, quotation around the object, extra keys or surrounding text. Stop; never retry the failed request. UNKNOWN still requires independent readback."
				}
				value = detail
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

func toolDefinitions() []any { return append(flatToolDefinitions(), inspectDeploymentTool()) }

func inspectDeploymentTool() any {
	return map[string]any{"name": "inspect_deployment", "description": "Read deployment state, owned rollout revisions, warning events, declared resources and bounded log indicators in kagent-lab. Does not grant authority.",
		"inputSchema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"name"},
			"properties": map[string]any{"name": map[string]string{"type": "string"}}}}
}

func (e *Engine) call(r *http.Request, name string, args json.RawMessage) (any, error) {
	switch name {
	case "inspect_deployment":
		var input struct {
			Name string `json:"name"`
		}
		if err := decodeStrict(bytes.NewReader(args), &input); err != nil {
			return nil, err
		}
		kube, ok := e.api.(*KubeAPI)
		if !ok {
			return nil, fmt.Errorf("inspection unavailable")
		}
		return kube.diagnose(r.Context(), input.Name)
	case "propose_change":
		var input ToolChange
		if err := decodeStrict(bytes.NewReader(args), &input); err != nil {
			return nil, err
		}
		c, err := input.change()
		if err != nil {
			return nil, err
		}
		p, err := e.propose(r.Context(), "hitl-agent", c)
		if err != nil {
			return nil, err
		}
		return proposalView(p), nil
	case "execute_change":
		var v ExecuteArguments
		if err := decodeStrict(bytes.NewReader(args), &v); err != nil {
			return nil, err
		}
		change, err := v.ToolChange.change()
		if err != nil {
			return nil, err
		}
		e.mu.Lock()
		p := e.state.Proposals[v.ID]
		matches := p != nil && digest(p.Change) == digest(change)
		e.mu.Unlock()
		if !matches {
			return nil, fmt.Errorf("DISPLAYED_CHANGE_MISMATCH")
		}
		applied, err := e.execute(r.Context(), "hitl-agent", v.ID, v.Digest)
		if err != nil {
			return nil, err
		}
		return map[string]any{"proposal": applied,
			"authorization": "The independent one-time CLI approval was validated and consumed BEFORE the API mutation. No further approval is needed or possible for this applied proposal.",
			"verification":  "APPLIED_NOT_VERIFIED means API acknowledgement only. The separate read-only verifier must confirm actual state. This executor does not change its status after external verification.",
			"next_step":     "Report the exact API result. Ask the operator to run make observe and make verify-evidence. Do not ask for another approval, retry execution, or invent APPLIED_VERIFIED/VERIFIED status."}, nil
	case "get_proposal":
		var v struct {
			ID string `json:"proposal_id"`
		}
		if err := decodeStrict(bytes.NewReader(args), &v); err != nil {
			return nil, err
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		p := e.state.Proposals[v.ID]
		if p == nil || p.Client != "hitl-agent" {
			return nil, fmt.Errorf("PROPOSAL_NOT_FOUND")
		}
		copy := *p
		return proposalStatusView(&copy), nil
	default:
		return nil, fmt.Errorf("UNKNOWN_TOOL")
	}
}

func (e *Engine) admin(key string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, key) {
			respond(w, 401, map[string]string{"error": "OPERATOR_AUTH_REQUIRED"})
			return
		}
		if r.URL.Path == "/state" && r.Method == http.MethodGet {
			e.mu.Lock()
			defer e.mu.Unlock()
			respond(w, 200, e.state)
			return
		}
		if r.URL.Path != "/decision" || r.Method != http.MethodPost {
			w.WriteHeader(404)
			return
		}
		var v struct {
			Proposal string `json:"proposal_id"`
			Digest   string `json:"digest"`
			Mode     string `json:"mode"`
			Decision string `json:"decision"`
			Reason   string `json:"reason"`
			TTL      int    `json:"ttl_seconds"`
			Grant    string `json:"approval_id"`
		}
		if err := decodeStrict(r.Body, &v); err != nil {
			respond(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if v.Decision == "revoke" {
			if err := e.revoke(v.Grant, "local-operator"); err != nil {
				respond(w, 409, map[string]string{"error": err.Error()})
				return
			}
			respond(w, 200, map[string]bool{"revoked": true})
			return
		}
		g, err := e.decision(v.Proposal, v.Digest, "local-operator", v.Mode, v.Decision, v.Reason, time.Duration(v.TTL)*time.Second)
		if err != nil {
			respond(w, 409, map[string]string{"error": err.Error()})
			return
		}
		respond(w, 200, map[string]any{"decision": v.Decision, "approval": g})
	})
}

func readKey(path string) string {
	data, err := os.ReadFile(path)
	if err != nil || len(bytes.TrimSpace(data)) < 32 {
		log.Fatal("missing or invalid credential file")
	}
	return string(bytes.TrimSpace(data))
}

func serve(addr string, handler http.Handler) {
	s := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	log.Fatal(s.ListenAndServe())
}

func serveStreaming(addr string, handler http.Handler) {
	s := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 2 * time.Minute, WriteTimeout: 5 * time.Minute, MaxHeaderBytes: 16384}
	log.Fatal(s.ListenAndServe())
}

func main() {
	mode := os.Getenv("LAB_MODE")
	if mode == "probe" {
		probe()
		return
	}
	if mode == "gateway" {
		gateway()
		return
	}
	if mode == "repair-trigger" {
		repairTrigger()
		return
	}
	if mode == "repair-tick" {
		repairTick()
		return
	}
	api, err := inClusterAPI()
	if err != nil {
		log.Fatal(err)
	}
	if mode == "diagnose" {
		// Step 9a: the HITL executor runs on the engine; this read-only sidecar
		// keeps inspect_deployment until native diagnostics exist. It never
		// proposes, approves or writes.
		e := &Engine{api: api}
		mux := http.NewServeMux()
		mux.Handle("/diagnose", e.diagnosticMCP(readKey("/keys/diagnose")))
		serve("127.0.0.1:8090", mux)
		return
	}
	if mode == "repair-executor" || mode == "repair-verifier" {
		runRepair(api, mode)
		return
	}
	if mode == "verifier" {
		key := readKey("/keys/operator")
		serve("127.0.0.1:9090", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !authorized(r, key) {
				w.WriteHeader(401)
				return
			}
			if r.Method != "POST" || r.URL.Path != "/observe" {
				w.WriteHeader(404)
				return
			}
			var c Change
			if err := decodeStrict(r.Body, &c); err != nil {
				respond(w, 400, map[string]string{"error": err.Error()})
				return
			}
			var s Snapshot
			var err error
			if c.Action == restoreAction {
				var facts rolloutFacts
				facts, err = api.rolloutFacts(r.Context(), c.Name)
				d := facts.object
				if err == nil {
					s = Snapshot{UID: d.Metadata.UID, Version: d.Metadata.Version, Generation: d.Metadata.Generation, SpecDigest: digest(d.Spec), Value: d.Spec["template"]}
				}
			} else {
				s, err = api.Get(r.Context(), c)
			}
			if err != nil {
				respond(w, 409, map[string]string{"error": err.Error()})
				return
			}
			respond(w, 200, map[string]any{"schema": "ok236.observation/v1", "identity": "system:serviceaccount:kagent-execution:lab-verifier", "at": time.Now().UTC(), "change": c, "observed": s})
		}))
		return
	}
	if mode != "executor" {
		log.Fatal("invalid LAB_MODE")
	}
	cluster := os.Getenv("LAB_CLUSTER_UID")
	if cluster == "" {
		log.Fatal("missing lab cluster UID")
	}
	e, err := newEngine("/state/ledger.json", cluster, "system:serviceaccount:kagent-execution:lab-executor", api)
	if err != nil {
		log.Fatal(err)
	}
	go serve("127.0.0.1:9090", e.admin(readKey("/keys/operator")))
	mux := http.NewServeMux()
	mux.Handle("/mcp", e.mcp(readKey("/keys/client")))
	mux.Handle("/diagnose", e.diagnosticMCP(readKey("/keys/diagnose")))
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.failed {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write([]byte(strconv.Itoa(len(e.state.Proposals))))
	})
	serve(":8080", mux)
}
