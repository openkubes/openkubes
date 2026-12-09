package policy

import (
	"strings"
	"testing"
)

func mustLoad(t *testing.T, v map[string]any, rt Runtime) *Policy {
	t.Helper()
	p, err := Load(encode(t, v), rt)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestEvaluateLabPolicy(t *testing.T) {
	p := loadExample(t, "kagent-lab.policy.yaml")
	web := Object{Namespace: "kagent-lab", Name: "web"}
	cases := []struct {
		name   string
		action Action
		obj    Object
		reason string
		tier   Tier
	}{
		{"scale is HITL", ScaleDeployment, web, "", HITLRequired},
		{"restore is HOTL-eligible", RestoreRollout, web, "", HOTLEligible},
		{"evict is HOTL-eligible", EvictUnhealthyPod, web, "", HOTLEligible},
		{"ingress only by name", SetIngressBackend, Object{Namespace: "kagent-lab", Name: "lab-ingress"}, "", HITLRequired},
		{"other ingress has no rule", SetIngressBackend, web, ReasonNoRule, Denied},
		{"git PR has no rule in the lab", ProposeGitPR, web, ReasonNoRule, Denied},
		{"foreign namespace", ScaleDeployment, Object{Namespace: "default", Name: "web"}, ReasonNamespaceNotAllowed, Denied},
		{"system namespace", ScaleDeployment, Object{Namespace: "kube-system", Name: "coredns"}, ReasonNamespaceNotAllowed, Denied},
		{"invalid name", ScaleDeployment, Object{Namespace: "kagent-lab", Name: "../web"}, ReasonInvalidTarget, Denied},
		{"unknown action", Action("patch_any"), web, ReasonUnknownAction, Denied},
		{"Argo CD object", ScaleDeployment, Object{Namespace: "kagent-lab", Name: "web", Labels: map[string]string{"argocd.argoproj.io/instance": "x"}}, ReasonGitOpsManaged, Denied},
		{"Helm object", RestoreRollout, Object{Namespace: "kagent-lab", Name: "web", Annotations: map[string]string{"meta.helm.sh/release-name": "x"}}, ReasonGitOpsManaged, Denied},
		{"evicting from a GitOps workload (lab parity, D8)", EvictUnhealthyPod, Object{Namespace: "kagent-lab", Name: "web", Labels: map[string]string{"argocd.argoproj.io/instance": "x"}}, ReasonGitOpsManaged, Denied},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := p.Evaluate(c.action, c.obj)
			if d.Allowed != (c.reason == "") || d.Reason != c.reason || d.Tier != c.tier {
				t.Fatalf("got %+v, want reason %q tier %s", d, c.reason, c.tier)
			}
		})
	}
}

func TestEvaluateFailsClosedOnAmbiguity(t *testing.T) {
	v := doc(t, "kagent-lab.policy.yaml")
	rules := specOf(v)["rules"].([]any)
	specOf(v)["rules"] = append(rules, map[string]any{
		"name": "web-scale", "action": "scale_deployment", "tier": "HITL_REQUIRED",
		"target":     map[string]any{"namespace": "kagent-lab", "names": []any{"web"}},
		"parameters": map[string]any{"replicas": map[string]any{"min": 1, "max": 50}},
	})
	p := mustLoad(t, v, labRuntime)
	if d := p.Evaluate(ScaleDeployment, Object{Namespace: "kagent-lab", Name: "web"}); d.Allowed || d.Reason != ReasonPolicyAmbiguous {
		t.Fatalf("overlapping rules must deny: %+v", d)
	}
	if d := p.Evaluate(ScaleDeployment, Object{Namespace: "kagent-lab", Name: "api"}); !d.Allowed || d.Rule.Name != "lab-scale" {
		t.Fatalf("a single match must still work: %+v", d)
	}
}

func TestEvaluateDeniedTier(t *testing.T) {
	v := doc(t, "kagent-lab.policy.yaml")
	docRule(v, "lab-scale")["tier"] = "DENIED"
	p := mustLoad(t, v, labRuntime)
	if d := p.Evaluate(ScaleDeployment, Object{Namespace: "kagent-lab", Name: "web"}); d.Allowed || d.Reason != ReasonTierDenied {
		t.Fatalf("DENIED tier must deny: %+v", d)
	}
}

func TestEvaluateProductionGitOps(t *testing.T) {
	p := loadExample(t, "production-gitops.policy.yaml")
	owned := Object{Namespace: "shop", Name: "storefront", Labels: map[string]string{"app.kubernetes.io/part-of": "shop", "app.kubernetes.io/name": "storefront"}}
	if d := p.Evaluate(ProposeGitPR, owned); !d.Allowed || d.Rule.Name != "shop-gitops-changes" {
		t.Fatalf("declared owner must allow a PR: %+v", d)
	}
	if d := p.Evaluate(EvictUnhealthyPod, owned); d.Allowed || d.Reason != ReasonGitOpsManaged {
		t.Fatalf("eviction on an owned object is refused until D8 is decided: %+v", d)
	}
	unowned := Object{Namespace: "shop", Name: "storefront", Labels: map[string]string{"app.kubernetes.io/name": "storefront"}}
	if d := p.Evaluate(EvictUnhealthyPod, unowned); !d.Allowed || d.Tier != HOTLEligible {
		t.Fatalf("eviction outside GitOps ownership stays HOTL-eligible: %+v", d)
	}
	// No PR rule matches an object outside the owner: refused.
	other := Object{Namespace: "shop", Name: "x", Labels: map[string]string{"app.kubernetes.io/part-of": "other"}}
	if d := p.Evaluate(ProposeGitPR, other); d.Allowed {
		t.Fatalf("PR without a matching rule/owner must deny: %+v", d)
	}
}

func TestGitOpsManagedSuggestsPR(t *testing.T) {
	v := doc(t, "production-gitops.policy.yaml")
	specOf(v)["rules"] = append(specOf(v)["rules"].([]any), map[string]any{
		"name": "shop-scale", "action": "scale_deployment", "tier": "HITL_REQUIRED",
		"target":     map[string]any{"namespace": "shop", "any": true},
		"parameters": map[string]any{"replicas": map[string]any{"min": 2, "max": 6}},
	})
	p := mustLoad(t, v, labRuntime)
	owned := Object{Namespace: "shop", Name: "storefront", Labels: map[string]string{"app.kubernetes.io/part-of": "shop"}}
	if d := p.Evaluate(ScaleDeployment, owned); d.Allowed || d.Reason != ReasonGitOpsManaged || d.Suggest != "shop-gitops-changes" {
		t.Fatalf("owned object must point at the PR rule: %+v", d)
	}
	if d := p.Evaluate(ScaleDeployment, Object{Namespace: "shop", Name: "batch"}); !d.Allowed {
		t.Fatalf("an unowned object may be scaled: %+v", d)
	}
	// detection: off disables only the heuristic, never declared owners.
	specOf(v)["gitops"].(map[string]any)["detection"] = "off"
	p = mustLoad(t, v, labRuntime)
	if d := p.Evaluate(ScaleDeployment, Object{Namespace: "shop", Name: "batch", Labels: map[string]string{"argocd.argoproj.io/instance": "x"}}); !d.Allowed {
		t.Fatalf("detection off must ignore heuristics: %+v", d)
	}
	if d := p.Evaluate(ScaleDeployment, owned); d.Reason != ReasonGitOpsManaged {
		t.Fatalf("declared owners apply regardless of detection: %+v", d)
	}
}

func TestEvaluateMandate(t *testing.T) {
	lab := loadExample(t, "kagent-lab.policy.yaml")
	web := Object{Namespace: "kagent-lab", Name: "web"}
	ok := MandateRequest{TTLSeconds: 600, MaxUses: 3, MinIntervalSeconds: 60}
	if d := lab.EvaluateMandate(EvictUnhealthyPod, web, ok); !d.Allowed {
		t.Fatalf("HOTL eviction mandate refused: %+v", d)
	}
	if d := lab.EvaluateMandate(ScaleDeployment, web, ok); d.Allowed || d.Reason != ReasonMandateNotAllowed {
		t.Fatalf("a HITL rule must never back a mandate: %+v", d)
	}
	if d := lab.EvaluateMandate(EvictUnhealthyPod, Object{Namespace: "default", Name: "web"}, ok); d.Reason != ReasonNamespaceNotAllowed {
		t.Fatalf("namespace check must come first: %+v", d)
	}
	// spec.standingLimits tightens the caps: production allows 1800 s, 3 uses, >= 300 s.
	prod := loadExample(t, "production-gitops.policy.yaml")
	store := Object{Namespace: "shop", Name: "storefront", Labels: map[string]string{"app.kubernetes.io/name": "storefront"}}
	for _, c := range []struct {
		req MandateRequest
		ok  bool
	}{
		{MandateRequest{1800, 3, 300}, true},
		{MandateRequest{1801, 3, 300}, false},
		{MandateRequest{600, 4, 300}, false},
		{MandateRequest{600, 3, 299}, false},
	} {
		if d := prod.EvaluateMandate(EvictUnhealthyPod, store, c.req); d.Allowed != c.ok {
			t.Fatalf("%+v: got %+v", c.req, d)
		}
	}
}

func TestParameterBounds(t *testing.T) {
	p := loadExample(t, "kagent-lab.policy.yaml")
	if err := ruleNamed(t, p, "lab-scale").CheckReplicas(11); err == nil || !strings.HasPrefix(err.Error(), "PARAMETER_DENIED") {
		t.Fatalf("replicas above max: %v", err)
	}
	if err := ruleNamed(t, p, "lab-ingress").CheckIngressBackend("healthy-alt"); err != nil {
		t.Fatal(err)
	}
	if err := ruleNamed(t, p, "lab-scale").CheckIngressBackend("healthy"); err == nil {
		t.Fatal("a parameter check on the wrong rule kind must fail")
	}
	v := doc(t, "kagent-lab.policy.yaml")
	docRule(v, "lab-image")["parameters"] = map[string]any{"containers": []any{"worker"}}
	img := ruleNamed(t, mustLoad(t, v, labRuntime), "lab-image")
	if err := img.CheckContainer("sidecar"); err == nil {
		t.Fatal("container outside the rule's list accepted")
	}
	if err := img.CheckContainer("worker"); err != nil {
		t.Fatal(err)
	}
}

// Defense in depth behind the loader: a rule below its plugin floor or a PR
// target without a declared owner is refused even if it reached evaluation.
func TestEvaluateRefusesWhatTheLoaderWouldReject(t *testing.T) {
	p := loadExample(t, "kagent-lab.policy.yaml")
	ruleNamed(t, p, "lab-scale").Tier = HOTLEligible
	if d := p.Evaluate(ScaleDeployment, Object{Namespace: "kagent-lab", Name: "web"}); d.Allowed || d.Reason != ReasonTierDenied {
		t.Fatalf("rule below the tier floor must deny: %+v", d)
	}
	prod := loadExample(t, "production-gitops.policy.yaml")
	prod.Spec.GitOps.Owners[0].Target.Selector = &LabelSelector{MatchLabels: map[string]string{"team": "other"}}
	owned := Object{Namespace: "shop", Name: "storefront", Labels: map[string]string{"app.kubernetes.io/part-of": "shop"}}
	if d := prod.Evaluate(ProposeGitPR, owned); d.Allowed || d.Reason != ReasonGitOpsOwnerRequired {
		t.Fatalf("PR without a declared owner must deny: %+v", d)
	}
}
