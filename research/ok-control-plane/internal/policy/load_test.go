package policy

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"openkubes.org/research/ok-control-plane/internal/strictyaml"
	"openkubes.org/research/ok-control-plane/spec"
)

var labRuntime = Runtime{ControlPlaneNamespaces: []string{"kagent-execution", "kagent"}}

func exampleBytes(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := spec.Files.ReadFile("examples/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func loadExample(t *testing.T, name string) *Policy {
	t.Helper()
	p, err := Load(exampleBytes(t, name), labRuntime)
	if err != nil {
		t.Fatalf("%s does not load: %v", name, err)
	}
	return p
}

func ruleNamed(t *testing.T, p *Policy, name string) *Rule {
	t.Helper()
	for i := range p.Spec.Rules {
		if p.Spec.Rules[i].Name == name {
			return &p.Spec.Rules[i]
		}
	}
	t.Fatalf("rule %s not found", name)
	return nil
}

// doc returns an example as a generic document for mutation.
func doc(t *testing.T, name string) map[string]any {
	t.Helper()
	js, err := strictyaml.ToJSON(exampleBytes(t, name))
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(js, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func encode(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v) // JSON is valid YAML
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func specOf(v map[string]any) map[string]any { return v["spec"].(map[string]any) }

func docRule(v map[string]any, name string) map[string]any {
	for _, r := range specOf(v)["rules"].([]any) {
		if m := r.(map[string]any); m["name"] == name {
			return m
		}
	}
	panic("rule not found: " + name)
}

func TestExamplesLoad(t *testing.T) {
	lab := loadExample(t, "kagent-lab.policy.yaml")
	if len(lab.Spec.Rules) != 5 || len(lab.Digest()) != 64 {
		t.Fatalf("lab policy: %d rules, digest %q", len(lab.Spec.Rules), lab.Digest())
	}
	if r := ruleNamed(t, lab, "lab-image"); !r.Requirements.RefuseWhenAutoscaled {
		t.Fatal("refuseWhenAutoscaled must default to true")
	}
	prod := loadExample(t, "production-gitops.policy.yaml")
	if prod.Spec.Approvals.OneTime.ProposalTTLSeconds != 600 || prod.Spec.Witness.VerifyTimeoutSeconds != 90 {
		t.Fatalf("schema defaults not applied: %+v %+v", prod.Spec.Approvals.OneTime, prod.Spec.Witness)
	}
	if prod.Spec.GitOps.Owners[0].CandidateBranchPrefix != "openkubes-proposals/" {
		t.Fatal("owner default not applied")
	}
	if r := ruleNamed(t, prod, "shop-evict-unhealthy"); r.Requirements.RefuseWhenAutoscaled || r.Evict.ReadinessFailureSeconds != 120 {
		t.Fatalf("explicit values must win over defaults: %+v %+v", r.Requirements, r.Evict)
	}
}

// P12: the digest identifies the document, not its formatting or key order.
func TestDigestIsCanonical(t *testing.T) {
	a := loadExample(t, "kagent-lab.policy.yaml")
	reordered, err := Load(encode(t, doc(t, "kagent-lab.policy.yaml")), labRuntime) // JSON, other key order, no comments
	if err != nil {
		t.Fatal(err)
	}
	if a.Digest() != reordered.Digest() {
		t.Fatalf("digest depends on formatting: %s vs %s", a.Digest(), reordered.Digest())
	}
	v := doc(t, "kagent-lab.policy.yaml")
	docRule(v, "lab-scale")["parameters"].(map[string]any)["replicas"].(map[string]any)["max"] = 9
	changed, err := Load(encode(t, v), labRuntime)
	if err != nil {
		t.Fatal(err)
	}
	if changed.Digest() == a.Digest() {
		t.Fatal("a changed rule must change the digest")
	}
	// Re-setting a value to what the document already says keeps the digest.
	v = doc(t, "kagent-lab.policy.yaml")
	specOf(v)["gitops"].(map[string]any)["detection"] = "deny"
	same, err := Load(encode(t, v), labRuntime)
	if err != nil || same.Digest() != a.Digest() {
		t.Fatalf("an unchanged document must keep its digest: %v", err)
	}
}

func TestLoaderRules(t *testing.T) {
	cases := []struct {
		name, example, rule, path string
		rt                        *Runtime
		mutate                    func(map[string]any)
	}{
		{"P1 production with a single mandate approver", "production-gitops.policy.yaml", "P1", "/spec/approvals/mandate/required", nil, func(v map[string]any) {
			specOf(v)["approvals"].(map[string]any)["mandate"].(map[string]any)["required"] = 1
		}},
		{"P1 production with a single reconciliation approver", "production-gitops.policy.yaml", "P1", "/spec/approvals/reconciliation/required", nil, func(v map[string]any) {
			specOf(v)["approvals"].(map[string]any)["reconciliation"].(map[string]any)["required"] = 1
		}},
		{"P2 rule outside the governed namespaces", "kagent-lab.policy.yaml", "P2", "/spec/rules/0/target/namespace", nil, func(v map[string]any) {
			docRule(v, "lab-scale")["target"].(map[string]any)["namespace"] = "default"
		}},
		{"P2 owner outside the governed namespaces", "production-gitops.policy.yaml", "P2", "/spec/gitops/owners/0/target/namespace", nil, func(v map[string]any) {
			o := specOf(v)["gitops"].(map[string]any)["owners"].([]any)[0].(map[string]any)
			o["target"].(map[string]any)["namespace"] = "other"
		}},
		{"P3 kube-system", "kagent-lab.policy.yaml", "P3", "/spec/namespaces/1", nil, func(v map[string]any) {
			specOf(v)["namespaces"] = []any{"kagent-lab", "kube-system"}
		}},
		{"P3 the control plane's own namespace", "kagent-lab.policy.yaml", "P3", "/spec/namespaces/1", nil, func(v map[string]any) {
			specOf(v)["namespaces"] = []any{"kagent-lab", "kagent-execution"}
		}},
		{"P4 duplicate rule name", "kagent-lab.policy.yaml", "P4", "/spec/rules/1/name", nil, func(v map[string]any) {
			docRule(v, "lab-image")["name"] = "lab-scale"
		}},
		{"P4 duplicate owner name", "production-gitops.policy.yaml", "P4", "/spec/gitops/owners/1/name", nil, func(v map[string]any) {
			g := specOf(v)["gitops"].(map[string]any)
			g["owners"] = append(g["owners"].([]any), g["owners"].([]any)[0])
		}},
		{"P6 HOTL without a disruption budget", "kagent-lab.policy.yaml", "P6", "/spec/rules/3/requirements/podDisruptionBudget", nil, func(v map[string]any) {
			docRule(v, "lab-evict")["requirements"].(map[string]any)["podDisruptionBudget"] = "not-required"
		}},
		{"P6 HOTL without minReplicas", "kagent-lab.policy.yaml", "P6", "/spec/rules/3/requirements/minReplicas", nil, func(v map[string]any) {
			delete(docRule(v, "lab-evict")["requirements"].(map[string]any), "minReplicas")
		}},
		{"P6 HOTL for any pod template", "kagent-lab.policy.yaml", "P6", "/spec/rules/2/requirements/podTemplateProfile", nil, func(v map[string]any) {
			docRule(v, "lab-restore")["requirements"].(map[string]any)["podTemplateProfile"] = "any"
		}},
		{"P7 standing restore of any revision", "kagent-lab.policy.yaml", "P7", "/spec/rules/2/standing/pinnedTemplateOnly", nil, func(v map[string]any) {
			docRule(v, "lab-restore")["standing"] = map[string]any{"pinnedTemplateOnly": false}
		}},
		{"P7 standing restore without pin", "kagent-lab.policy.yaml", "P7", "/spec/rules/2/standing/pinnedTemplateOnly", nil, func(v map[string]any) {
			delete(docRule(v, "lab-restore"), "standing")
		}},
		{"P7 standing on an eviction rule", "kagent-lab.policy.yaml", "P7", "/spec/rules/3/standing", nil, func(v map[string]any) {
			docRule(v, "lab-evict")["standing"] = map[string]any{"pinnedTemplateOnly": true}
		}},
		{"P8 image rule without an allow-list", "kagent-lab.policy.yaml", "P8", "/spec/rules/1", nil, func(v map[string]any) {
			delete(specOf(v), "images")
		}},
		{"P9 unknown owner", "production-gitops.policy.yaml", "P9", "/spec/rules/0/parameters/owner", nil, func(v map[string]any) {
			docRule(v, "shop-gitops-changes")["parameters"].(map[string]any)["owner"] = "nobody"
		}},
		{"P9 target wider than its owner", "production-gitops.policy.yaml", "P9", "/spec/rules/0/target", nil, func(v map[string]any) {
			docRule(v, "shop-gitops-changes")["target"] = map[string]any{"namespace": "shop", "any": true}
		}},
		{"P9 selector missing an owner label", "production-gitops.policy.yaml", "P9", "/spec/rules/0/target", nil, func(v map[string]any) {
			docRule(v, "shop-gitops-changes")["target"] = map[string]any{"namespace": "shop", "selector": map[string]any{"matchLabels": map[string]any{"tier": "web"}}}
		}},
		{"P10 replica bounds inverted", "kagent-lab.policy.yaml", "P10", "/spec/rules/0/parameters/replicas", nil, func(v map[string]any) {
			docRule(v, "lab-scale")["parameters"].(map[string]any)["replicas"] = map[string]any{"min": 5, "max": 2}
		}},
		{"SCHEMA unknown field", "kagent-lab.policy.yaml", "SCHEMA", "", nil, func(v map[string]any) {
			specOf(v)["allowAll"] = true
		}},
		{"SCHEMA scale made HOTL", "kagent-lab.policy.yaml", "SCHEMA", "", nil, func(v map[string]any) {
			docRule(v, "lab-scale")["tier"] = "HOTL_ELIGIBLE"
		}},
		{"RUNTIME without control-plane namespaces", "kagent-lab.policy.yaml", "RUNTIME", "", &Runtime{}, func(map[string]any) {}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := doc(t, c.example)
			c.mutate(v)
			rt := labRuntime
			if c.rt != nil {
				rt = *c.rt
			}
			p, err := Load(encode(t, v), rt)
			if err == nil {
				t.Fatalf("policy accepted: %s", p.Digest())
			}
			var le *LoadError
			found := false
			for _, e := range flatten(err) {
				if errors.As(e, &le) && le.Rule == c.rule && (c.path == "" || le.Path == c.path) {
					found = true
				}
			}
			if !found {
				t.Fatalf("refused, but not by %s at %q: %v", c.rule, c.path, err)
			}
		})
	}
}

func flatten(err error) []error {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		return j.Unwrap()
	}
	return []error{err}
}

func TestLoaderReportsEveryViolation(t *testing.T) {
	v := doc(t, "kagent-lab.policy.yaml")
	specOf(v)["namespaces"] = []any{"kagent-lab", "kube-system"}
	docRule(v, "lab-image")["name"] = "lab-scale"
	_, err := Load(encode(t, v), labRuntime)
	if err == nil || !strings.Contains(err.Error(), "P3") || !strings.Contains(err.Error(), "P4") {
		t.Fatalf("expected P3 and P4 together: %v", err)
	}
}

// P11 and P12: input-level refusals.
func TestLoaderRejectsAmbiguousDocuments(t *testing.T) {
	base := string(exampleBytes(t, "kagent-lab.policy.yaml"))
	cases := map[string]struct{ doc, rule string }{
		"duplicate key":  {strings.Replace(base, "environment: lab", "environment: lab\n  environment: production", 1), "P11"},
		"anchor":         {strings.Replace(base, "environment: lab", "environment: &e lab", 1), "P11"},
		"two documents":  {base + "\n---\nkind: CapabilityPolicy\n", "P11"},
		"explicit tag":   {strings.Replace(base, "environment: lab", "environment: !!str lab", 1), "P11"},
		"not a document": {"- just\n- a list\n", "SCHEMA"},
		"empty":          {"", "P11"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load([]byte(c.doc), labRuntime)
			var le *LoadError
			if err == nil || !errors.As(err, &le) || le.Rule != c.rule {
				t.Fatalf("want %s refusal, got %v", c.rule, err)
			}
		})
	}
}

// Defense in depth behind the schema: the typed checks hold on their own.
func TestCheckEnforcesRulesWithoutSchema(t *testing.T) {
	p := loadExample(t, "kagent-lab.policy.yaml")
	ruleNamed(t, p, "lab-scale").Tier = HOTLEligible
	ruleNamed(t, p, "lab-evict").Requirements.MinReplicas = 1 // schema minimum is 2
	err := check(p, labRuntime)
	for _, want := range []struct{ rule, path string }{
		{"P5", "/spec/rules/0/tier"},
		{"P6", "/spec/rules/3/requirements/minReplicas"},
	} {
		var le *LoadError
		found := false
		for _, e := range flatten(err) {
			if errors.As(e, &le) && le.Rule == want.rule && le.Path == want.path {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s not enforced by check at %s: %v", want.rule, want.path, err)
		}
	}
}

func TestTypedDecodeRejectsUnknownFields(t *testing.T) {
	p := loadExample(t, "kagent-lab.policy.yaml")
	ruleNamed(t, p, "lab-ingress").Parameters = []byte(`{"host":"lab.example.test","path":"/","pathType":"Prefix","servicePort":80,"backends":["a","b"],"rewrite":"x"}`)
	if err := decodeParameters(p); err == nil || !strings.Contains(err.Error(), "P11") {
		t.Fatalf("unknown parameter accepted by the typed decoder: %v", err)
	}
	p = loadExample(t, "kagent-lab.policy.yaml")
	ruleNamed(t, p, "lab-restore").Parameters = []byte(`{"revision":3}`)
	if err := decodeParameters(p); err == nil {
		t.Fatal("restore parameters must stay empty")
	}
}
