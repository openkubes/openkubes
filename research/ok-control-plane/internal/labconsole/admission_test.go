package labconsole

import (
	"encoding/json"
	"strings"
	"testing"

	"openkubes.org/research/ok-control-plane/internal/labcompat"
)

func TestReplicaCapCommandRequiresExactOptedInRule(t *testing.T) {
	target := 3
	p := &labcompat.Proposal{Cluster: "lab-uid", Change: labcompat.Change{Name: "web", Replicas: &target},
		Before: labcompat.Snapshot{UID: "deployment-uid"}}
	const fixture = `{
		"apiVersion":"policies.kyverno.io/v1","kind":"NamespacedValidatingPolicy",
		"metadata":{"name":"web-cap","namespace":"kagent-lab","uid":"policy-uid","resourceVersion":"123",
			"labels":{"openkubes.io/replica-cap-remediation":"true"}},
		"spec":{"validationActions":["Deny"],"matchConstraints":{"resourceRules":[
			{"apiGroups":["apps"],"apiVersions":["v1"],"operations":["UPDATE"],"resources":["deployments"],"resourceNames":["web"]}
		]},"matchConditions":[{"expression":"oldObject.metadata.uid == \"deployment-uid\""}],
			"validations":[{"expression":"object.spec.replicas <= 2","message":"Replica limit"}]}}
	`
	var rule replicaCapPolicy
	if err := json.Unmarshal([]byte(fixture), &rule); err != nil {
		t.Fatal(err)
	}
	command := rule.command(p, "Replica limit", "/tmp/lab's config")
	for _, want := range []string{"get namespace kube-system", `= 'lab-uid' && kubectl`,
		`'/tmp/lab'"'"'s config'`, "patch namespacedvalidatingpolicies.policies.kyverno.io 'web-cap'",
		`"op":"test","path":"/metadata/uid","value":"policy-uid"`,
		`"op":"test","path":"/metadata/resourceVersion","value":"123"`, "object.spec.replicas <= 3"} {
		if !strings.Contains(command, want) {
			t.Fatalf("missing %q in %q", want, command)
		}
	}
	for _, tc := range []struct{ name, old, replacement string }{
		{"missing opt-in", `"openkubes.io/replica-cap-remediation"`, `"unrelated"`},
		{"foreign namespace", "kagent-lab", "default"},
		{"wrong target UID", "deployment-uid", "other-uid"},
		{"wider scope", `"resourceNames":["web"]`, `"resourceNames":["web","other"]`},
		{"different denial", "Replica limit", "Other limit"},
		{"different check", "object.spec.replicas <= 2", "false"},
		{"GitOps owner", `"openkubes.io/replica-cap-remediation":"true"`, `"openkubes.io/replica-cap-remediation":"true","app.kubernetes.io/managed-by":"Helm"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var changed replicaCapPolicy
			if err := json.Unmarshal([]byte(strings.Replace(fixture, tc.old, tc.replacement, 1)), &changed); err != nil {
				t.Fatal(err)
			}
			if got := changed.command(p, "Replica limit", "/tmp/config"); got != "" {
				t.Fatalf("unexpected policy command: %s", got)
			}
		})
	}
}
