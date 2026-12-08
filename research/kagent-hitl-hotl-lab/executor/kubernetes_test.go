package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func testHTTPAPI(t *testing.T, handler http.HandlerFunc) *KubeAPI {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("unit-token"), 0600); err != nil {
		t.Fatal(err)
	}
	return &KubeAPI{client: server.Client(), base: server.URL, tokenFile: path}
}

func TestTypedPrimitiveRejectsOtherPatchFields(t *testing.T) {
	writes := 0
	k := testHTTPAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer unit-token" {
			t.Error("missing API identity")
		}
		writes++
		respond(w, 200, map[string]any{})
	})
	c := Change{Action: "set_ingress_backend", Namespace: namespace, Name: "lab-ingress", Backend: "healthy-alt"}
	patch := []map[string]any{{"op": "test", "path": "/metadata/uid", "value": "uid"}, {"op": "test", "path": "/metadata/resourceVersion", "value": "12"}, {"op": "replace", "path": "/metadata/annotations", "value": map[string]any{"controller-snippet": "untrusted"}}}
	if err := k.Patch(context.Background(), c, patch); err == nil {
		t.Fatal("arbitrary field patch accepted")
	}
	if writes != 0 {
		t.Fatal("unexpected API submission")
	}
	patch[2] = map[string]any{"op": "replace", "path": "/spec/rules/0/http/paths/0/backend/service/name", "value": "healthy-alt"}
	if err := k.Patch(context.Background(), c, patch); err != nil {
		t.Fatal(err)
	}
	if writes != 1 {
		t.Fatal("valid typed patch was not submitted exactly once")
	}
}

func TestLiveScaleSnapshotRequiresOwnershipAndKnownState(t *testing.T) {
	for _, which := range []string{"valid", "hpa", "changed-version", "invalid-replica-count", "missing-hpa-list"} {
		t.Run(which, func(t *testing.T) {
			k := testHTTPAPI(t, func(w http.ResponseWriter, r *http.Request) {
				meta := map[string]any{"uid": "uid", "resourceVersion": "12", "generation": 7}
				var value any
				switch r.URL.Path {
				case "/apis/apps/v1/namespaces/kagent-lab/deployments/test-deploy/scale":
					replicas := 1
					if which == "invalid-replica-count" {
						replicas = -1
					}
					value = map[string]any{"metadata": meta, "spec": map[string]any{"replicas": replicas}}
				case "/apis/apps/v1/namespaces/kagent-lab/deployments/test-deploy":
					if which == "changed-version" {
						meta["resourceVersion"] = "13"
					}
					value = map[string]any{"metadata": meta, "spec": map[string]any{"replicas": 1, "template": map[string]any{"test": "bound-before-state"}}}
				case "/apis/autoscaling/v2/namespaces/kagent-lab/horizontalpodautoscalers":
					items := []any{}
					if which == "hpa" {
						items = append(items, map[string]any{"spec": map[string]any{"scaleTargetRef": map[string]any{"kind": "Deployment", "name": "test-deploy"}}})
					}
					value = map[string]any{"items": items}
					if which == "missing-hpa-list" {
						value = map[string]any{}
					}
				default:
					w.WriteHeader(404)
					return
				}
				_ = json.NewEncoder(w).Encode(value)
			})
			two := 2
			s, err := k.Get(context.Background(), Change{Action: "set_deployment_replicas", Namespace: namespace, Name: "test-deploy", Replicas: &two})
			if which == "valid" {
				if err != nil || s.Generation != 7 || s.Value != 1 {
					t.Fatalf("invalid actual snapshot: %+v %v", s, err)
				}
			} else if err == nil {
				t.Fatalf("unsafe live state accepted: %s", which)
			}
		})
	}
}
