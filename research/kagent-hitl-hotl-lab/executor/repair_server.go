package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

func repairTools() []any {
	return []any{
		map[string]any{"name": "inspect_repair", "description": "Read the selected deployment in kagent-lab. Pass name selected for the deployment in the current mandate. Returns HEALTHY or prepares one exact operation for an unhealthy replica with healthy remaining capacity. This is not authority. For a returned PENDING operation, execute_repair checks the independently issued standing mandate on every call.", "inputSchema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"namespace", "name"}, "properties": map[string]any{"namespace": map[string]string{"type": "string"}, "name": map[string]string{"type": "string"}}}},
		map[string]any{"name": "execute_repair", "description": "Request exactly one proposed eviction. Independent executor validates the current human-issued standing mandate, live owner/UID/version, template, disruption protection, remaining capacity, expiry, use/rate limits and revocation. Never grants rights. Returns VERIFIED only after a separate read-only identity observes replacement readiness. Never retry a denied or unknown operation.", "inputSchema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"operation_id", "digest"}, "properties": map[string]any{"operation_id": map[string]string{"type": "string"}, "digest": map[string]string{"type": "string"}}}},
	}
}
func (e *RepairEngine) call(r *http.Request, name string, args json.RawMessage) (any, error) {
	switch name {
	case "inspect_repair":
		var v struct {
			Namespace string `json:"namespace"`
			Name      string `json:"name"`
		}
		if err := decodeStrict(bytes.NewReader(args), &v); err != nil {
			return nil, err
		}
		result, err := e.inspect(r.Context(), v.Namespace, v.Name)
		if err != nil {
			return nil, err
		}
		if p, ok := result.(*RepairOperation); ok {
			// Keep authority identifiers in the operator ledger. A generic id next
			// to mandate_id caused the model to submit the mandate as an operation.
			return map[string]any{"operation_id": p.ID, "digest": p.Digest,
				"status": p.Status, "action": p.Action, "namespace": p.Namespace,
				"target": p.Pod, "expires_at": p.Expires,
				"observed": map[string]any{
					"deployment_name":             repairDeployment(p.Before.DeploymentName),
					"deployment_desired_replicas": p.Before.DeploymentReplicas,
					"pdb_required_healthy":        p.Before.DesiredHealthy,
				},
				"next_step": "Copy operation_id and digest exactly into execute_repair once. This inspection grants no authority."}, nil
		}
		if healthy, ok := result.(map[string]any); ok && healthy["status"] == "HEALTHY" {
			if observed, ok := healthy["observed"].(RepairSnapshot); ok {
				report := repairModelReport(nil, observed, "")
				if checked, ok := healthy["checked_deployments"].([]string); ok && len(checked) > 1 {
					line := "\nChecked mandated deployments: " + strings.Join(checked, ", ") + ". None needs a repair now."
					report.FinalReport += line
					report.FinalResponse.FinalReport += line
				}
				healthy["outcome"] = report.Outcome
				healthy["final_report"] = report.FinalReport
				healthy["final_response"] = report.FinalResponse
			}
		}
		return result, nil
	case "propose_rollout_restore":
		var input struct {
			Revision string `json:"revision"`
		}
		if err := decodeStrict(bytes.NewReader(args), &input); err != nil {
			return nil, err
		}
		p, err := e.proposeRestore(r.Context(), input.Revision)
		if err != nil {
			return nil, err
		}
		return map[string]any{"status": "PENDING", "operation_id": p.ID, "digest": p.Digest, "deployment": p.Before.DeploymentName,
			"revision": p.Restore.Revision, "next_step": "Pass these exact values to execute_repair once."}, nil
	case "execute_repair":
		var v struct {
			ID     string `json:"operation_id"`
			Digest string `json:"digest"`
		}
		if err := decodeStrict(bytes.NewReader(args), &v); err != nil {
			return nil, err
		}
		p, err := e.execute(r.Context(), v.ID, v.Digest)
		if err != nil {
			e.mu.Lock()
			defer e.mu.Unlock()
			stored := e.state.Operations[v.ID]
			if !e.failed && stored != nil && stored.Client == "repair-agent" && stored.Cluster == e.state.Cluster &&
				stored.Namespace == namespace && (stored.Action == repairAction || stored.Action == restoreAction) && stored.Digest == v.Digest && repairDigest(*stored) == v.Digest {
				return repairModelReport(stored, stored.Before, err.Error()), err
			}
			return nil, err
		}
		report := repairModelReport(p, p.Before, "")
		return struct {
			ModelReport
			OperationID string         `json:"operation_id"`
			Digest      string         `json:"digest"`
			Status      string         `json:"status"`
			Witness     *RepairWitness `json:"independent_readback,omitempty"`
		}{report, p.ID, p.Digest, p.Status, p.Witness}, nil
	default:
		return nil, fmt.Errorf("UNSUPPORTED_REPAIR_TOOL")
	}
}
func (e *RepairEngine) admin(key string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, key) {
			w.WriteHeader(401)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/state" {
			e.mu.Lock()
			defer e.mu.Unlock()
			respond(w, 200, e.state)
			return
		}
		if r.Method == "POST" && r.URL.Path == "/stop" {
			if err := e.stop(); err != nil {
				respond(w, 409, map[string]string{"error": err.Error()})
				return
			}
			respond(w, 200, map[string]bool{"stopped": true})
			return
		}
		if r.Method == "POST" && r.URL.Path == "/revoke" {
			var v struct {
				ID string `json:"mandate_id"`
			}
			if err := decodeStrict(r.Body, &v); err != nil || !operationIDPattern.MatchString(v.ID) {
				respond(w, 400, map[string]string{"error": "invalid mandate_id"})
				return
			}
			g, err := e.revoke(v.ID)
			if err != nil {
				respond(w, 409, map[string]string{"error": err.Error()})
				return
			}
			respond(w, 200, g)
			return
		}
		if r.Method == "POST" && r.URL.Path == "/grant" {
			var v struct {
				Deployment   string `json:"deployment,omitempty"`
				Binding      string `json:"binding,omitempty"`
				AllowRestore bool   `json:"allow_restore,omitempty"`
				TTL          int    `json:"ttl_seconds"`
				Uses         int    `json:"max_uses"`
				Interval     int    `json:"min_interval_seconds"`
			}
			if err := decodeStrict(r.Body, &v); err != nil {
				respond(w, 400, map[string]string{"error": err.Error()})
				return
			}
			g, err := e.grant(r.Context(), v.Deployment, v.Binding, time.Duration(v.TTL)*time.Second, v.Uses, v.Interval, v.AllowRestore)
			if err != nil {
				respond(w, 409, map[string]string{"error": err.Error()})
				return
			}
			respond(w, 200, g)
			return
		}
		w.WriteHeader(404)
	})
}
func repairObservation(k *RepairKube, cluster, key string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, key) {
			w.WriteHeader(401)
			return
		}
		if r.Method != "GET" || r.URL.Path != "/observe" {
			w.WriteHeader(404)
			return
		}
		s, err := k.Observe(r.Context(), repairDeployment(r.URL.Query().Get("deployment")))
		if err != nil {
			respond(w, 409, map[string]string{"error": err.Error()})
			return
		}
		respond(w, 200, RepairWitness{repairVerifierIdentity, cluster, time.Now().UTC(), s})
	})
}
func runRepair(api *KubeAPI, mode string) {
	cluster := os.Getenv("LAB_CLUSTER_UID")
	image := os.Getenv("LAB_FIXTURE_IMAGE")
	if cluster == "" || image == "" {
		log.Fatal("missing repair cluster/image configuration")
	}
	k := &RepairKube{api, image}
	if mode == "repair-verifier" {
		go serve("127.0.0.1:9090", repairObservation(k, cluster, readKey("/keys/operator")))
		serve(":8081", repairObservation(k, cluster, readKey("/keys/verifier")))
		return
	}
	e, err := newRepairEngine("/state/repair-ledger.json", cluster, k)
	if err != nil {
		log.Fatal(err)
	}
	verifierKey := readKey("/keys/verifier")
	e.witness = func(ctx context.Context, name string) (RepairWitness, error) {
		var result RepairWitness
		r, err := http.NewRequestWithContext(ctx, "GET", "http://lab-repair-verifier.kagent-execution.svc.cluster.local:8081/observe?deployment="+name, nil)
		if err != nil {
			return result, err
		}
		r.Header.Set("Authorization", "Bearer "+verifierKey)
		client := &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := client.Do(r)
		if err != nil {
			return result, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return result, fmt.Errorf("independent verifier status %d", resp.StatusCode)
		}
		err = decodeStrict(resp.Body, &result)
		return result, err
	}
	go serve("127.0.0.1:9090", e.admin(readKey("/keys/operator")))
	mux := http.NewServeMux()
	runtimeTools := func() []any {
		return append(repairTools(), map[string]any{"name": "propose_rollout_restore",
			"description": "Propose restoring an observed owned healthy ReplicaSet revision only when the exact standing mandate covers it. Does not execute.",
			"inputSchema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"revision"},
				"properties": map[string]any{"revision": map[string]string{"type": "string"}}}})
	}
	mux.Handle("/mcp", mcpTransport(readKey("/keys/client"), runtimeTools, e.call, "A human must issue a narrow revocable repair mandate through make mandate-grant. Required: create pods/eviction, namespace kagent-lab, selected deployment. Do not grant rights, retry, or ask for standing authority for HITL actions."))
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.failed {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(200)
	})
	serveStreaming(":8080", mux)
}

var repairTriggerBusy sync.Mutex

const repairTickPrompt = "Run one periodic HOTL check in kagent-lab. Call inspect_repair once with namespace kagent-lab and name selected. If ROLLOUT_BLOCKED and eligible_restore_revision is present, call propose_rollout_restore with that exact revision. This is a required continuation, not a report. If eligible_restore_revision is absent, report the need for HITL review. If PENDING, execute once with the exact operation_id and digest under the independently checked existing mandate. Finish by copying the last tool final_response object verbatim as one JSON object with exactly one final_report string field, including errors. No Markdown, quotation around the object, extra keys or surrounding text. Do not infer status or replica counts. PDB required healthy is not Deployment desired replicas. Never retry, recreate an operation, grant authority or ask for approval. If there is no final_response, quote the exact error and stop."

func repairTrigger() {
	key := readKey("/keys/trigger")
	serveStreaming(":8080", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" && r.Method == "GET" {
			w.WriteHeader(200)
			return
		}
		if !authorized(r, key) {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path != "/tick" || r.Method != "POST" || r.ContentLength != 0 {
			w.WriteHeader(400)
			return
		}
		if !repairTriggerBusy.TryLock() {
			w.WriteHeader(409)
			return
		}
		defer repairTriggerBusy.Unlock()
		id := newID()
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "message/send", "params": map[string]any{"message": map[string]any{"role": "user", "messageId": id, "parts": []any{map[string]string{"kind": "text", "text": repairTickPrompt}}}}})
		req, err := http.NewRequestWithContext(r.Context(), "POST", "http://kagent-controller.kagent.svc.cluster.local:8083/api/a2a/kagent/lab-hotl", bytes.NewReader(body))
		if err != nil {
			w.WriteHeader(502)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		client := &http.Client{Timeout: 180 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := client.Do(req)
		if err != nil {
			respond(w, 502, map[string]string{"error": err.Error()})
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			w.WriteHeader(502)
			return
		}
		var result map[string]any
		if err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&result); err != nil {
			w.WriteHeader(502)
			return
		}
		respond(w, 200, result)
	}))
}
func repairTick() {
	req, err := http.NewRequest("POST", "http://lab-repair-trigger.kagent-execution.svc.cluster.local:8080/tick", nil)
	if err != nil {
		log.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+readKey("/keys/trigger"))
	resp, err := (&http.Client{Timeout: 190 * time.Second}).Do(req)
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		log.Fatalf("repair tick status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		log.Fatal(err)
	}
	var result struct {
		Error  any `json:"error"`
		Result struct {
			Status struct {
				State string `json:"state"`
			} `json:"status"`
		} `json:"result"`
	}
	if err = json.Unmarshal(data, &result); err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(data))
	if result.Error != nil || result.Result.Status.State != "completed" {
		log.Fatal("repair task did not complete")
	}
}
