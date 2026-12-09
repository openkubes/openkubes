package policy

import (
	"fmt"
	"regexp"
	"slices"
)

// Denial reasons returned by Evaluate and EvaluateMandate (spec/policy.md).
const (
	ReasonUnknownAction       = "UNKNOWN_ACTION"
	ReasonInvalidTarget       = "INVALID_TARGET"
	ReasonNamespaceNotAllowed = "NAMESPACE_NOT_ALLOWED"
	ReasonNoRule              = "NO_RULE"
	ReasonPolicyAmbiguous     = "POLICY_AMBIGUOUS"
	ReasonTierDenied          = "TIER_DENIED"
	ReasonGitOpsManaged       = "GITOPS_MANAGED"
	ReasonGitOpsOwnerRequired = "GITOPS_OWNER_REQUIRED"
	ReasonMandateNotAllowed   = "MANDATE_NOT_ALLOWED"
	ReasonMandateLimits       = "MANDATE_LIMITS_DENIED"
)

var (
	dnsLabel     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	dnsSubdomain = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)
)

// Object is the live object a request targets. Labels and annotations come
// from the read identity's snapshot, never from the request.
type Object struct {
	Namespace   string
	Name        string
	Labels      map[string]string
	Annotations map[string]string
}

// Decision is the policy-level answer. Allowed means "no policy objection":
// parameters (CheckReplicas, CheckImage, ...) and live requirements are still
// checked by the action plugin.
type Decision struct {
	Allowed bool
	Reason  string
	Rule    *Rule
	Tier    Tier
	// Suggest names the propose_git_pr rule to use instead, for GITOPS_MANAGED.
	Suggest string
}

func deny(reason string) Decision { return Decision{Reason: reason, Tier: Denied} }

// Evaluate applies policy.md evaluation steps 1–4 to one request.
func (p *Policy) Evaluate(action Action, obj Object) Decision {
	spec, known := actions[action]
	if !known {
		return deny(ReasonUnknownAction)
	}
	if !dnsLabel.MatchString(obj.Namespace) || !dnsSubdomain.MatchString(obj.Name) {
		return deny(ReasonInvalidTarget)
	}
	// 1. Namespace.
	if !slices.Contains(p.Spec.Namespaces, obj.Namespace) {
		return deny(ReasonNamespaceNotAllowed)
	}
	// 2. Exactly one matching rule; anything else fails closed.
	var match *Rule
	for i := range p.Spec.Rules {
		r := &p.Spec.Rules[i]
		if r.Action != action || !r.Target.matches(obj) {
			continue
		}
		if match != nil {
			return deny(ReasonPolicyAmbiguous)
		}
		match = r
	}
	if match == nil {
		return deny(ReasonNoRule)
	}
	// 3. Tier.
	if match.Tier == Denied || match.Tier.rank() < spec.floor.rank() {
		d := deny(ReasonTierDenied)
		d.Rule = match
		return d
	}
	// 4. GitOps ownership.
	var owners []string
	for _, o := range p.Spec.GitOps.Owners {
		if o.Target.matches(obj) {
			owners = append(owners, o.Name)
		}
	}
	// Every action but propose_git_pr is refused on a GitOps-managed object,
	// eviction included: the lab refuses it too, and the policy is never looser
	// than the lab (open decision D8 in spec/policy.md).
	managed := len(owners) > 0 || (p.Spec.GitOps.Detection == "deny" && GitOpsHeuristic(obj.Labels, obj.Annotations))
	if managed && action != ProposeGitPR {
		d := deny(ReasonGitOpsManaged)
		d.Rule = match
		if pr := p.Evaluate(ProposeGitPR, obj); pr.Allowed {
			d.Suggest = pr.Rule.Name
		}
		return d
	}
	if action == ProposeGitPR && !slices.Contains(owners, match.GitPR.Owner) {
		d := deny(ReasonGitOpsOwnerRequired)
		d.Rule = match
		return d
	}
	return Decision{Allowed: true, Rule: match, Tier: match.Tier}
}

// MandateRequest holds the limits a human asks for when issuing a mandate.
type MandateRequest struct {
	TTLSeconds         int
	MaxUses            int
	MinIntervalSeconds int
}

// MandateLimits are the effective caps: the ADR-036 hard caps tightened by
// spec.standingLimits.
func (p *Policy) MandateLimits() (maxTTL, maxUses, minInterval int) {
	l := p.Spec.StandingLimits
	return min(CapTTLSeconds, l.MaxTTLSeconds), min(CapUses, l.MaxUses), max(CapMinIntervalSeconds, l.MinIntervalSeconds)
}

// EvaluateMandate decides whether a standing mandate may be issued. Only
// HOTL_ELIGIBLE rules qualify. A request beyond the effective limits is
// refused, not clamped, so the mandate equals what the human reviewed.
func (p *Policy) EvaluateMandate(action Action, obj Object, req MandateRequest) Decision {
	d := p.Evaluate(action, obj)
	if !d.Allowed {
		return d
	}
	if d.Tier != HOTLEligible {
		return Decision{Reason: ReasonMandateNotAllowed, Rule: d.Rule, Tier: d.Tier}
	}
	maxTTL, maxUses, minInterval := p.MandateLimits()
	if req.TTLSeconds < 1 || req.TTLSeconds > maxTTL || req.MaxUses < 1 || req.MaxUses > maxUses ||
		req.MinIntervalSeconds < minInterval || req.MinIntervalSeconds > CapMaxIntervalSeconds {
		return Decision{Reason: ReasonMandateLimits, Rule: d.Rule, Tier: d.Tier}
	}
	return d
}

func (t Target) matches(obj Object) bool {
	if t.Namespace != obj.Namespace {
		return false
	}
	switch {
	case t.Any:
		return true
	case t.Selector != nil:
		for k, v := range t.Selector.MatchLabels {
			if got, ok := obj.Labels[k]; !ok || got != v {
				return false
			}
		}
		return true
	default:
		return slices.Contains(t.Names, obj.Name)
	}
}

// GitOpsHeuristic reports controller fingerprints that refuse direct mutation
// under detection: deny. The set is identical to the lab's gitOpsManaged
// (executor/diagnosis.go); the parity test holds both to one fixture.
func GitOpsHeuristic(labels, annotations map[string]string) bool {
	for _, k := range []string{"argocd.argoproj.io/instance", "kustomize.toolkit.fluxcd.io/name", "helm.toolkit.fluxcd.io/name"} {
		if _, ok := labels[k]; ok {
			return true
		}
	}
	for _, k := range []string{"argocd.argoproj.io/tracking-id", "meta.helm.sh/release-name"} {
		if _, ok := annotations[k]; ok {
			return true
		}
	}
	return labels["app.kubernetes.io/managed-by"] == "Helm"
}

// CheckReplicas bounds a scale_deployment request by the rule's parameters.
func (r *Rule) CheckReplicas(n int) error {
	if r.Scale == nil {
		return fmt.Errorf("PARAMETER_DENIED: rule %s is not a scale rule", r.Name)
	}
	if n < r.Scale.Replicas.Min || n > r.Scale.Replicas.Max {
		return fmt.Errorf("PARAMETER_DENIED: replicas %d outside [%d, %d]", n, r.Scale.Replicas.Min, r.Scale.Replicas.Max)
	}
	return nil
}

// CheckContainer bounds the container a set_deployment_image request changes.
func (r *Rule) CheckContainer(name string) error {
	if r.Image == nil {
		return fmt.Errorf("PARAMETER_DENIED: rule %s is not an image rule", r.Name)
	}
	if !dnsLabel.MatchString(name) {
		return fmt.Errorf("PARAMETER_DENIED: invalid container name %q", name)
	}
	if len(r.Image.Containers) > 0 && !slices.Contains(r.Image.Containers, name) {
		return fmt.Errorf("PARAMETER_DENIED: container %q is not allowed by rule %s", name, r.Name)
	}
	return nil
}

// CheckIngressBackend bounds a set_ingress_backend request to the rule's backends.
func (r *Rule) CheckIngressBackend(service string) error {
	if r.Ingress == nil {
		return fmt.Errorf("PARAMETER_DENIED: rule %s is not an ingress rule", r.Name)
	}
	if !slices.Contains(r.Ingress.Backends, service) {
		return fmt.Errorf("PARAMETER_DENIED: backend %q is not allowed by rule %s", service, r.Name)
	}
	return nil
}
