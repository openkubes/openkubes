package labcompat

import (
	"encoding/json"
	"strings"
	"testing"

	"openkubes.org/research/ok-control-plane/internal/engine"
)

func TestResourceInspectionThroughReadOnlyMCP(t *testing.T) {
	f := newFx(t)
	f.h.ResourceReader = f.c
	for _, raw := range []string{
		`{"kind":"ReplicaSet","metadata":{"namespace":"kagent-lab","name":"set","uid":"set1","ownerReferences":[{"kind":"Deployment","name":"web","uid":"deployment1","controller":true}]},"spec":{"replicas":2,"selector":{"matchLabels":{"app":"demo"}}},"status":{"readyReplicas":1}}`,
		`{"kind":"Pod","metadata":{"namespace":"kagent-lab","name":"pod","uid":"pod1","labels":{"app":"demo"},"ownerReferences":[{"kind":"ReplicaSet","name":"set","uid":"set1","controller":true}]},"spec":{"containers":[{"env":[{"name":"EXAMPLE","value":"private-value"}]}]},"status":{"phase":"Running","conditions":[{"type":"Ready","status":"True"}]}}`,
		`{"kind":"Pod","metadata":{"namespace":"kagent-lab","name":"unrelated","uid":"pod2","labels":{"app":"demo"},"ownerReferences":[{"kind":"ReplicaSet","name":"set","uid":"old-set","controller":true}]}}`,
		`{"kind":"DaemonSet","metadata":{"namespace":"kagent-lab","name":"daemon","uid":"daemon1"},"spec":{"selector":{"matchLabels":{"app":"daemon"}}},"status":{"desiredNumberScheduled":2,"numberReady":1,"updatedNumberScheduled":2,"numberMisscheduled":1}}`,
		`{"kind":"Pod","metadata":{"namespace":"kagent-lab","name":"daemon-pod","uid":"pod3","labels":{"app":"daemon"},"ownerReferences":[{"kind":"DaemonSet","name":"daemon","uid":"daemon1","controller":true}]},"spec":{"nodeName":"node-1"},"status":{"phase":"Running"}}`,
		`{"kind":"Service","metadata":{"namespace":"kagent-lab","name":"service","uid":"service1"},"spec":{"type":"ClusterIP","selector":{"app":"demo"},"ports":[{"port":80,"targetPort":8080}]}}`,
		`{"kind":"EndpointSlice","metadata":{"namespace":"kagent-lab","name":"current","uid":"slice1","labels":{"kubernetes.io/service-name":"service"},"ownerReferences":[{"kind":"Service","name":"service","uid":"service1"}]},"endpoints":[{"addresses":["192.0.2.1"],"conditions":{"ready":true}},{"conditions":{"ready":false}},{"conditions":{}}]}`,
		`{"kind":"EndpointSlice","metadata":{"namespace":"kagent-lab","name":"old","uid":"slice2","labels":{"kubernetes.io/service-name":"service"},"ownerReferences":[{"kind":"Service","name":"service","uid":"old-service"}]},"endpoints":[{"conditions":{"ready":true}}]}`,
		`{"kind":"Ingress","metadata":{"namespace":"kagent-lab","name":"ingress","uid":"ingress1"},"spec":{"defaultBackend":{"service":{"name":"service","port":{"number":80}}}}}`,
	} {
		var o engine.Object
		f.must(json.Unmarshal([]byte(raw), &o))
		f.c.put(o)
	}
	for _, tc := range []struct {
		kind, name string
		test       func(map[string]any) bool
	}{
		{"ReplicaSet", "set", func(f map[string]any) bool {
			return object(f["owner_deployment"])["name"] == "web" && f["owned_pods"] == float64(1)
		}},
		{"DaemonSet", "daemon", func(f map[string]any) bool {
			return f["ready_scheduled"] == float64(1) && f["misscheduled"] == float64(1) && f["owned_pods"] == float64(1)
		}},
		{"Service", "service", func(f map[string]any) bool {
			return f["ready_endpoint_entries"] == float64(1) && f["unready_endpoint_entries"] == float64(1) &&
				f["endpoint_entries_without_readiness"] == float64(1) && f["other_labeled_slices"] == float64(1)
		}},
		{"Ingress", "ingress", func(f map[string]any) bool {
			return f["route_count"] == float64(1) && object(array(f["routes"])[0])["service"] == "service" && f["backend_change_supported"] == false
		}},
	} {
		got, isErr := f.call("/diagnose", diagnoseKey, "inspect_resource", map[string]string{"kind": tc.kind, "name": tc.name})
		facts := object(got["facts"])
		if isErr || got["name"] != tc.name || got["namespace"] != labNamespace || facts == nil || !tc.test(facts) {
			t.Fatalf("%s inspection: %v", tc.kind, got)
		}
		raw, _ := json.Marshal(got)
		if text := string(raw); strings.Contains(text, "private-value") || strings.Contains(text, "192.0.2.1") || strings.Contains(text, "unrelated") {
			t.Fatalf("inspection leaked an unrelated object or raw workload data: %s", text)
		}
	}
	f.refused("inspect_resource", map[string]string{"kind": "Secret", "name": "service"}, "SCOPE_DENIED")
	if _, isErr := f.call("/diagnose", diagnoseKey, "inspect_resource",
		map[string]string{"kind": "Service", "name": "service", "namespace": "default"}); !isErr {
		t.Fatal("foreign namespace accepted")
	}
	if f.c.writes != 0 || len(f.state().Grants) != 0 {
		t.Fatal("inspection changed the workload or granted authority")
	}
}

func TestCanaryIngressRequiresOneTimeApproval(t *testing.T) {
	f := newFx(t)
	o := ingress("healthy")
	meta(o)["name"] = "lab-canary-ingress"
	object(array(field(o, "spec", "rules"))[0])["host"] = "canary.example.test"
	f.c.put(o)
	f.c.put(service("healthy"))
	f.c.put(service("healthy-alt"))
	args := map[string]any{"action": ingressAction, "namespace": labNamespace, "name": "lab-canary-ingress", "value": "healthy-alt"}
	p := f.tool("propose_change", args)
	f.refused("execute_change", execArgs(p), "PERMISSION_REQUIRED")
	f.approve(p)
	f.tool("execute_change", execArgs(p))
	f.h.VerifyOnce(ctx, t.Logf)
	if got := f.tool("get_proposal", map[string]any{"proposal_id": p["id"]}); got["status"] != "VERIFIED" || f.c.writes != 1 {
		t.Fatalf("canary backend change was not independently verified once: %v", got)
	}
	args["name"] = "unlisted"
	f.refused("propose_change", args, "SCOPE_DENIED")
}
