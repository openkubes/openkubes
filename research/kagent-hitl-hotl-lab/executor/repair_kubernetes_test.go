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
	if err := repair.Evict(context.Background(), pod); err == nil {
		t.Fatal("PDB refusal ignored")
	}
	if calls != 1 {
		t.Fatal("unexpected retry/delete fallback")
	}
	pod.Name = "foreign"
	if err := repair.Evict(context.Background(), pod); err == nil {
		t.Fatal("foreign eviction accepted")
	}
	if calls != 1 {
		t.Fatal("foreign target reached API")
	}
}
