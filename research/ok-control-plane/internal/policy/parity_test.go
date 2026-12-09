package policy

import (
	"bytes"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
)

// The fixture lives with the parity baseline, the lab executor
// (research/kagent-hitl-hotl-lab/executor/testdata/policy-parity.json), whose own
// test holds the lab to it. `make test` mounts it read-only and names it here.
// A missing fixture fails: parity is never silently skipped.
const parityEnv = "OK_LAB_PARITY_FIXTURE"

type labChange struct {
	Parameter string `json:"parameter,omitempty"`
	Action    string `json:"action"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Backend   string `json:"backend,omitempty"`
	Replicas  *int   `json:"replicas,omitempty"`
}

type parityFixture struct {
	Schema    string            `json:"schema"`
	About     string            `json:"about"`
	Actions   map[string]Action `json:"actions"`
	Constants struct {
		Namespace           string `json:"namespace"`
		MaxReplicas         int    `json:"maxReplicas"`
		FixtureExitCode     int    `json:"fixtureExitCode"`
		MaxParallelMandates int    `json:"maxParallelMandates"`
		MandateDeployment   string `json:"mandateDeployment"`
	} `json:"constants"`
	Changes []struct {
		Case     string    `json:"case"`
		Change   labChange `json:"change"`
		Lab      bool      `json:"lab"`
		Policy   bool      `json:"policy"`
		Stricter string    `json:"stricter"`
	} `json:"changes"`
	Mandates []struct {
		Case       string `json:"case"`
		TTLSeconds int    `json:"ttlSeconds"`
		MaxUses    int    `json:"maxUses"`
		MinInt     int    `json:"minIntervalSeconds"`
		Lab        bool   `json:"lab"`
		Policy     bool   `json:"policy"`
		Stricter   string `json:"stricter"`
	} `json:"mandates"`
	GitOpsRefused struct {
		Actions []string          `json:"actions"`
		Labels  map[string]string `json:"labels"`
		Note    string            `json:"note"`
	} `json:"gitopsRefused"`
	GitOps []struct {
		Case        string            `json:"case"`
		Labels      map[string]string `json:"labels"`
		Annotations map[string]string `json:"annotations"`
		Lab         bool              `json:"lab"`
		Policy      bool              `json:"policy"`
		Stricter    string            `json:"stricter"`
	} `json:"gitops"`
}

func loadParity(t *testing.T) parityFixture {
	t.Helper()
	path := os.Getenv(parityEnv)
	if path == "" {
		t.Fatalf("%s is not set; run the tests with make test, which mounts the lab fixture", parityEnv)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f parityFixture
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		t.Fatal(err)
	}
	if f.Schema != "ok236.policy-parity/v1" || len(f.Changes) == 0 || len(f.Mandates) == 0 || len(f.GitOps) == 0 {
		t.Fatalf("unexpected parity fixture %s", f.Schema)
	}
	return f
}

// expect enforces the fixture's one-way rule: the policy may be stricter than
// the lab (with a stated reason), never looser.
func expect(t *testing.T, lab, policy bool, stricter string, got bool, detail any) {
	t.Helper()
	if lab != policy && !(lab && !policy && stricter != "") {
		t.Fatalf("fixture case is looser than the lab or lacks a reason: lab=%v policy=%v", lab, policy)
	}
	if lab == policy && stricter != "" {
		t.Fatalf("fixture case names a stricter reason but lab and policy agree")
	}
	if got != policy {
		t.Fatalf("policy decision = %v (%v), fixture says %v", got, detail, policy)
	}
}

func TestParityConstants(t *testing.T) {
	f, p := loadParity(t), loadExample(t, "kagent-lab.policy.yaml")
	c := f.Constants
	if len(p.Spec.Namespaces) != 1 || p.Spec.Namespaces[0] != c.Namespace {
		t.Fatalf("namespaces %v, lab %q", p.Spec.Namespaces, c.Namespace)
	}
	scale := ruleNamed(t, p, "lab-scale")
	if scale.Scale.Replicas.Max != c.MaxReplicas || scale.Scale.Replicas.Min != 1 {
		t.Fatalf("scale bounds %+v, lab 1..%d", scale.Scale.Replicas, c.MaxReplicas)
	}
	evict := ruleNamed(t, p, "lab-evict")
	if len(evict.Evict.FixtureExitCodes) != 1 || evict.Evict.FixtureExitCodes[0] != c.FixtureExitCode || evict.Evict.ReadinessFailureSeconds != 30 {
		t.Fatalf("evict parameters %+v, lab exit code %d and 30 s readiness", evict.Evict, c.FixtureExitCode)
	}
	if maxTTL, maxUses, minInt := p.MandateLimits(); maxTTL != 3600 || maxUses != 10 || minInt != 60 {
		t.Fatalf("mandate limits %d/%d/%d, lab 3600/10/60", maxTTL, maxUses, minInt)
	}
	a := p.Spec.Approvals.OneTime
	if a.TTLSeconds != 120 || a.ProposalTTLSeconds != 600 || p.Spec.Witness.VerifyTimeoutSeconds != 90 {
		t.Fatalf("timeouts %+v / witness %+v, lab 120/600/90", a, p.Spec.Witness)
	}
}

func TestParityChanges(t *testing.T) {
	f, p := loadParity(t), loadExample(t, "kagent-lab.policy.yaml")
	for _, c := range f.Changes {
		t.Run(c.Case, func(t *testing.T) {
			got, detail := policyAllowsLabChange(p, f.Actions, c.Change)
			expect(t, c.Lab, c.Policy, c.Stricter, got, detail)
		})
	}
}

// policyAllowsLabChange evaluates a lab Change against the policy: the policy
// decision, then the rule's parameter bound for the action.
func policyAllowsLabChange(p *Policy, names map[string]Action, c labChange) (bool, any) {
	action, ok := names[c.Action]
	if !ok {
		action = Action(c.Action)
	}
	d := p.Evaluate(action, Object{Namespace: c.Namespace, Name: c.Name})
	if !d.Allowed {
		return false, d.Reason
	}
	var err error
	switch action {
	case ScaleDeployment:
		if c.Replicas == nil {
			return false, "no replicas"
		}
		err = d.Rule.CheckReplicas(*c.Replicas)
	case SetDeploymentImage:
		container, image, _ := strings.Cut(c.Parameter, "=")
		if err = d.Rule.CheckContainer(container); err == nil {
			err = p.CheckImage(image)
		}
	case SetIngressBackend:
		err = d.Rule.CheckIngressBackend(c.Backend)
	case RestoreRollout:
		// Revision syntax and health are plugin checks (Step 6); the policy
		// decides only whether a restore is allowed on this object.
		if _, convErr := strconv.Atoi(c.Parameter); convErr != nil {
			return false, convErr
		}
	}
	if err != nil {
		return false, err
	}
	return true, d.Tier
}

func TestParityMandateLimits(t *testing.T) {
	f, p := loadParity(t), loadExample(t, "kagent-lab.policy.yaml")
	obj := Object{Namespace: f.Constants.Namespace, Name: f.Constants.MandateDeployment}
	for _, m := range f.Mandates {
		t.Run(m.Case, func(t *testing.T) {
			d := p.EvaluateMandate(EvictUnhealthyPod, obj, MandateRequest{TTLSeconds: m.TTLSeconds, MaxUses: m.MaxUses, MinIntervalSeconds: m.MinInt})
			if !d.Allowed && d.Reason != ReasonMandateLimits {
				t.Fatalf("denied for a reason other than limits: %s", d.Reason)
			}
			expect(t, m.Lab, m.Policy, m.Stricter, d.Allowed, d.Reason)
		})
	}
}

func TestParityGitOpsHeuristic(t *testing.T) {
	f := loadParity(t)
	for _, g := range f.GitOps {
		t.Run(g.Case, func(t *testing.T) {
			expect(t, g.Lab, g.Policy, g.Stricter, GitOpsHeuristic(g.Labels, g.Annotations), nil)
		})
	}
}

// Every action the lab refuses on a GitOps-managed object, the policy refuses too.
func TestParityGitOpsRefusal(t *testing.T) {
	f, p := loadParity(t), loadExample(t, "kagent-lab.policy.yaml")
	if len(f.GitOpsRefused.Actions) == 0 {
		t.Fatal("fixture lists no gitopsRefused actions")
	}
	for _, lab := range f.GitOpsRefused.Actions {
		name := "web"
		if f.Actions[lab] == SetIngressBackend {
			name = "lab-ingress"
		}
		obj := Object{Namespace: f.Constants.Namespace, Name: name, Labels: f.GitOpsRefused.Labels}
		if d := p.Evaluate(f.Actions[lab], obj); d.Allowed || d.Reason != ReasonGitOpsManaged {
			t.Errorf("%s on a GitOps-managed object: %+v", lab, d)
		}
		obj.Labels = nil
		if d := p.Evaluate(f.Actions[lab], obj); !d.Allowed {
			t.Errorf("%s control case without GitOps labels denied: %+v", lab, d)
		}
	}
}

func TestParityActionNamesExist(t *testing.T) {
	for lab, a := range loadParity(t).Actions {
		if _, ok := actions[a]; !ok {
			t.Fatalf("lab action %s maps to unknown policy action %s", lab, a)
		}
	}
}
