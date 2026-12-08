package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestRepairEvictionIsOnlyNamedUIDVersionPreconditionedPOST(t *testing.T) {
	calls := 0
	k := testHTTPAPI(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "POST" || r.URL.Path != "/api/v1/namespaces/kagent-lab/pods/repair-once-rs-bad/eviction" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("wrong eviction primitive")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		pre := mapped(mapped(body["deleteOptions"])["preconditions"])
		if pre["uid"] != "pod-uid" || pre["resourceVersion"] != "14" || body["kind"] != "Eviction" || body["apiVersion"] != "policy/v1" {
			t.Error("eviction preconditions missing")
		}
		respond(w, 429, map[string]string{"reason": "TooManyRequests"})
	})
	repair := &RepairKube{k, "fixture"}
	pod := RepairPod{Name: "repair-once-rs-bad", UID: "pod-uid", Version: "14", Fault: true, Phase: "Running"}
	if err := repair.Evict(context.Background(), repairName, pod); err == nil {
		t.Fatal("PDB refusal ignored")
	}
	if calls != 1 {
		t.Fatal("unexpected retry/delete fallback")
	}
	pod.Name = "foreign"
	if err := repair.Evict(context.Background(), repairName, pod); err == nil {
		t.Fatal("foreign eviction accepted")
	}
	if calls != 1 {
		t.Fatal("foreign target reached API")
	}
}

func TestRepairObservationSeparatesDeploymentReplicasFromPDB(t *testing.T) {
	spec := map[string]any{"serviceAccountName": "repair-workload", "automountServiceAccountToken": false, "volumes": []any{map[string]any{"name": "state", "emptyDir": map[string]any{}}}, "containers": []any{map[string]any{"name": "fixture", "image": "fixture", "command": []string{"/bin/sh", "-ec", repairCommand}, "securityContext": map[string]any{"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true, "capabilities": map[string]any{"drop": []string{"ALL"}}}}}}
	template := map[string]any{"spec": spec}
	meta := func(name, uid string) map[string]any {
		return map[string]any{"name": name, "namespace": namespace, "uid": uid, "resourceVersion": "12", "generation": 1}
	}
	selector := map[string]any{"matchLabels": map[string]string{"app": repairName}}
	k := testHTTPAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("observation attempted mutation")
			w.WriteHeader(405)
			return
		}
		var value any
		switch r.URL.Path {
		case "/apis/apps/v1/namespaces/kagent-lab/deployments/repair-once":
			value = map[string]any{"metadata": meta(repairName, "deployment"), "spec": map[string]any{"replicas": 2, "template": template, "selector": selector}, "status": map[string]any{"observedGeneration": 1, "updatedReplicas": 2}}
		case "/apis/autoscaling/v2/namespaces/kagent-lab/horizontalpodautoscalers":
			value = map[string]any{"items": []any{}}
		case "/apis/policy/v1/namespaces/kagent-lab/poddisruptionbudgets/repair-once":
			value = map[string]any{"metadata": meta(repairName, "pdb"), "spec": map[string]any{"minAvailable": 1, "unhealthyPodEvictionPolicy": "IfHealthyBudget", "selector": selector}, "status": map[string]any{"observedGeneration": 1, "expectedPods": 2, "currentHealthy": 1, "desiredHealthy": 1}}
		case "/apis/apps/v1/namespaces/kagent-lab/replicasets":
			m := meta("repair-once-rs", "rs")
			m["ownerReferences"] = []any{map[string]any{"kind": "Deployment", "name": repairName, "uid": "deployment", "controller": true}}
			value = map[string]any{"items": []any{map[string]any{"metadata": m, "spec": map[string]any{"template": template}}}}
		case "/api/v1/namespaces/kagent-lab/pods":
			items := []any{}
			for _, name := range []string{"good", "bad"} {
				m := meta("repair-once-rs-"+name, name)
				m["ownerReferences"] = []any{map[string]any{"kind": "ReplicaSet", "uid": "rs", "controller": true}}
				ready := "False"
				if name == "good" {
					ready = "True"
				}
				items = append(items, map[string]any{"metadata": m, "spec": spec, "status": map[string]any{"phase": "Running", "conditions": []any{map[string]string{"type": "Ready", "status": ready}}}})
			}
			value = map[string]any{"items": items}
		default:
			w.WriteHeader(404)
			return
		}
		respond(w, 200, value)
	})
	s, err := (&RepairKube{k, "fixture"}).Observe(context.Background(), repairName)
	if err != nil || s.DeploymentReplicas != 2 || s.DesiredHealthy != 1 || len(s.Pods) != 2 {
		t.Fatalf("actual Deployment and PDB counts conflated: %+v %v", s, err)
	}
}
