package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// policyParity mirrors testdata/policy-parity.json. The same file is read by
// research/ok-control-plane/internal/policy/parity_test.go, which holds the
// kagent-lab policy to it; this test holds the lab executor to it.
type policyParity struct {
	Schema    string `json:"schema"`
	Constants struct {
		Namespace           string `json:"namespace"`
		MaxReplicas         int    `json:"maxReplicas"`
		FixtureExitCode     int    `json:"fixtureExitCode"`
		MaxParallelMandates int    `json:"maxParallelMandates"`
	} `json:"constants"`
	Changes []struct {
		Case   string `json:"case"`
		Change Change `json:"change"`
		Lab    bool   `json:"lab"`
	} `json:"changes"`
	Mandates []struct {
		Case       string `json:"case"`
		TTLSeconds int    `json:"ttlSeconds"`
		MaxUses    int    `json:"maxUses"`
		MinInt     int    `json:"minIntervalSeconds"`
		Lab        bool   `json:"lab"`
	} `json:"mandates"`
	GitOps []struct {
		Case        string            `json:"case"`
		Labels      map[string]string `json:"labels"`
		Annotations map[string]string `json:"annotations"`
		Lab         bool              `json:"lab"`
	} `json:"gitops"`
}

func loadPolicyParity(t *testing.T) policyParity {
	t.Helper()
	raw, err := os.ReadFile("testdata/policy-parity.json")
	if err != nil {
		t.Fatal(err)
	}
	var p policyParity
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if err := dec.Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.Schema != "ok236.policy-parity/v1" || len(p.Changes) == 0 || len(p.Mandates) == 0 || len(p.GitOps) == 0 {
		t.Fatalf("unexpected parity fixture: %s, %d/%d/%d cases", p.Schema, len(p.Changes), len(p.Mandates), len(p.GitOps))
	}
	return p
}

func TestPolicyParityConstants(t *testing.T) {
	c := loadPolicyParity(t).Constants
	if c.Namespace != namespace || c.MaxReplicas != maxLabReplicas || c.MaxParallelMandates != maxParallelMandates ||
		!strings.HasSuffix(repairCommand, fmt.Sprintf("exit %d", c.FixtureExitCode)) {
		t.Fatalf("lab constants drifted from testdata/policy-parity.json: %+v", c)
	}
}

func TestPolicyParityChanges(t *testing.T) {
	for _, c := range loadPolicyParity(t).Changes {
		t.Run(c.Case, func(t *testing.T) {
			err := validateChange(c.Change)
			if (err == nil) != c.Lab {
				t.Fatalf("lab validateChange = %v, fixture says allowed=%v", err, c.Lab)
			}
		})
	}
}

func TestPolicyParityMandateLimits(t *testing.T) {
	for _, m := range loadPolicyParity(t).Mandates {
		t.Run(m.Case, func(t *testing.T) {
			e, _, _ := repairTestEngine(t)
			_, err := e.grant(context.Background(), "hotl-cart", "", time.Duration(m.TTLSeconds)*time.Second, m.MaxUses, m.MinInt)
			limited := err != nil && err.Error() == "MANDATE_LIMITS_DENIED"
			if limited == m.Lab {
				t.Fatalf("lab grant limits: err=%v, fixture says within limits=%v", err, m.Lab)
			}
		})
	}
}

func TestPolicyParityGitOpsHeuristic(t *testing.T) {
	for _, g := range loadPolicyParity(t).GitOps {
		t.Run(g.Case, func(t *testing.T) {
			lookup := func(m map[string]string) func(string) (string, bool) {
				return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
			}
			if got := gitOpsManaged(lookup(g.Labels), lookup(g.Annotations)); got != g.Lab {
				t.Fatalf("lab gitOpsManaged = %v, fixture says %v", got, g.Lab)
			}
		})
	}
}

// The lab refuses GitOps-managed objects for scale, ingress and eviction at
// observation time. The policy must refuse at least these (fixture gitopsRefused).
func TestPolicyParityGitOpsRefusal(t *testing.T) {
	raw, err := os.ReadFile("testdata/policy-parity.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		GitOpsRefused struct {
			Actions []string          `json:"actions"`
			Labels  map[string]string `json:"labels"`
		} `json:"gitopsRefused"`
	}
	if err := json.Unmarshal(raw, &f); err != nil || len(f.GitOpsRefused.Actions) == 0 || len(f.GitOpsRefused.Labels) == 0 {
		t.Fatalf("gitopsRefused missing: %v", err)
	}
	k := testHTTPAPI(t, func(w http.ResponseWriter, r *http.Request) {
		meta := map[string]any{"name": "web", "namespace": namespace, "uid": "uid", "resourceVersion": "1", "generation": 1}
		if !strings.HasSuffix(r.URL.Path, "/scale") {
			meta["labels"] = f.GitOpsRefused.Labels
		}
		respond(w, 200, map[string]any{"metadata": meta, "spec": map[string]any{"replicas": 2}, "items": []any{}})
	})
	two := 2
	checks := map[string]func() error{
		"set_deployment_replicas": func() error {
			_, err := k.Get(context.Background(), Change{Action: "set_deployment_replicas", Namespace: namespace, Name: "web", Replicas: &two})
			return err
		},
		"set_ingress_backend": func() error {
			_, err := k.Get(context.Background(), Change{Action: "set_ingress_backend", Namespace: namespace, Name: "lab-ingress", Backend: "healthy"})
			return err
		},
		"evict_unhealthy_owned_pod": func() error {
			_, err := (&RepairKube{k, "fixture"}).Observe(context.Background(), "web")
			return err
		},
	}
	for action, check := range checks {
		t.Run(action, func(t *testing.T) {
			if !slices.Contains(f.GitOpsRefused.Actions, action) {
				t.Fatalf("fixture does not list %s", action)
			}
			if err := check(); err == nil || !strings.HasPrefix(err.Error(), "GITOPS_MANAGED") {
				t.Fatalf("lab did not refuse a GitOps-managed object: %v", err)
			}
		})
	}
}
