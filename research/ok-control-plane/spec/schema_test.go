package spec

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"openkubes.org/research/ok-control-plane/internal/strictyaml"
)

func compilePolicySchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	raw, err := Files.ReadFile("policy.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource(PolicySchemaID, doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile(PolicySchemaID)
	if err != nil {
		t.Fatalf("policy schema does not compile: %v", err)
	}
	return s
}

func loadExample(t *testing.T, name string) map[string]any {
	t.Helper()
	raw, err := Files.ReadFile("examples/" + name)
	if err != nil {
		t.Fatal(err)
	}
	js, err := strictyaml.ToJSON(raw)
	if err != nil {
		t.Fatalf("%s is not strict YAML: %v", name, err)
	}
	var v map[string]any
	if err := json.Unmarshal(js, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func instance(t *testing.T, v any) any {
	t.Helper()
	js, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(js))
	if err != nil {
		t.Fatal(err)
	}
	return inst
}

func TestExamplesConformToPolicySchema(t *testing.T) {
	s := compilePolicySchema(t)
	for _, name := range []string{"kagent-lab.policy.yaml", "production-gitops.policy.yaml"} {
		t.Run(name, func(t *testing.T) {
			if err := s.Validate(instance(t, loadExample(t, name))); err != nil {
				t.Fatalf("example violates schema: %v", err)
			}
		})
	}
}

func rule(v map[string]any, name string) map[string]any {
	for _, r := range v["spec"].(map[string]any)["rules"].([]any) {
		if m := r.(map[string]any); m["name"] == name {
			return m
		}
	}
	panic("rule not found: " + name)
}

// Each mutation breaks one schema guarantee; the error must point at it.
func TestSchemaRejectsBrokenPolicies(t *testing.T) {
	s := compilePolicySchema(t)
	cases := []struct {
		name, where string
		mutate      func(map[string]any)
	}{
		{"scale below its tier floor", "/spec/rules/0/tier", func(v map[string]any) {
			rule(v, "lab-scale")["tier"] = "HOTL_ELIGIBLE"
		}},
		{"image change made HOTL", "/spec/rules/1/tier", func(v map[string]any) {
			rule(v, "lab-image")["tier"] = "HOTL_ELIGIBLE"
		}},
		{"HOTL rule without requirements", "/spec/rules/3", func(v map[string]any) {
			delete(rule(v, "lab-evict"), "requirements")
		}},
		{"target with names and any", "/spec/rules/4/target", func(v map[string]any) {
			rule(v, "lab-ingress")["target"].(map[string]any)["any"] = true
		}},
		{"unknown rule field", "/spec/rules/0", func(v map[string]any) {
			rule(v, "lab-scale")["shell"] = "kubectl apply -f -"
		}},
		{"unknown spec field", "/spec", func(v map[string]any) {
			v["spec"].(map[string]any)["allowAll"] = true
		}},
		{"generic patch action", "/spec/rules/0/action", func(v map[string]any) {
			rule(v, "lab-scale")["action"] = "patch_any"
		}},
		{"standing mandate above one hour", "/spec/standingLimits/maxTTLSeconds", func(v map[string]any) {
			v["spec"].(map[string]any)["standingLimits"].(map[string]any)["maxTTLSeconds"] = 7200
		}},
		{"standing mandate above ten uses", "/spec/standingLimits/maxUses", func(v map[string]any) {
			v["spec"].(map[string]any)["standingLimits"].(map[string]any)["maxUses"] = 11
		}},
		{"one-time approval above ten minutes", "/spec/approvals/oneTime/ttlSeconds", func(v map[string]any) {
			v["spec"].(map[string]any)["approvals"].(map[string]any)["oneTime"].(map[string]any)["ttlSeconds"] = 900
		}},
		{"unknown ingress parameter", "/spec/rules/4/parameters", func(v map[string]any) {
			rule(v, "lab-ingress")["parameters"].(map[string]any)["annotations"] = map[string]any{"x": "y"}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := loadExample(t, "kagent-lab.policy.yaml")
			c.mutate(v)
			err := s.Validate(instance(t, v))
			if err == nil {
				t.Fatal("broken policy accepted")
			}
			if !strings.Contains(err.Error(), c.where) {
				t.Fatalf("rejected, but not at %s: %v", c.where, err)
			}
		})
	}
}
