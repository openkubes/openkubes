package policy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"openkubes.org/research/ok-control-plane/internal/jcs"
	"openkubes.org/research/ok-control-plane/internal/strictyaml"
	"openkubes.org/research/ok-control-plane/spec"
)

// Runtime is configuration that is not part of the policy document.
type Runtime struct {
	// ControlPlaneNamespaces are the namespaces the control plane itself runs
	// in. A policy may never grant authority inside them (rule P3).
	ControlPlaneNamespaces []string
}

// LoadError names the violated loader rule (spec/policy.md), e.g. "P5", and
// the JSON pointer of the offending value.
type LoadError struct {
	Rule   string
	Path   string
	Reason string
}

func (e *LoadError) Error() string {
	if e.Path == "" {
		return e.Rule + ": " + e.Reason
	}
	return e.Rule + " " + e.Path + ": " + e.Reason
}

func fail(rule, path, format string, args ...any) error {
	return &LoadError{Rule: rule, Path: path, Reason: fmt.Sprintf(format, args...)}
}

// reservedNamespaces are never governable (rule P3).
var reservedNamespaces = []string{"kube-system", "kube-public", "kube-node-lease"}

var compiledSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	raw, err := spec.Files.ReadFile("policy.schema.json")
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource(spec.PolicySchemaID, doc); err != nil {
		return nil, err
	}
	return c.Compile(spec.PolicySchemaID)
})

// Load parses and validates a policy document. It returns a policy only if the
// document passes the JSON Schema and every loader rule; otherwise the error
// lists every violation found. A caller keeps its previous policy on error.
func Load(data []byte, rt Runtime) (*Policy, error) {
	if len(rt.ControlPlaneNamespaces) == 0 {
		return nil, fail("RUNTIME", "", "control-plane namespaces are not configured")
	}
	// P11: strict YAML (no duplicate keys, anchors, aliases, merge keys, tags).
	js, err := strictyaml.ToJSON(data)
	if err != nil {
		return nil, fail("P11", "", "%v", err)
	}
	schema, err := compiledSchema()
	if err != nil {
		return nil, fmt.Errorf("policy schema: %w", err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(js))
	if err != nil {
		return nil, fail("P11", "", "%v", err)
	}
	if err := schema.Validate(inst); err != nil {
		return nil, fail("SCHEMA", "", "%v", err)
	}
	// P12: the digest covers the document as written, before defaults.
	canonical, err := jcs.Canonicalize(js)
	if err != nil {
		return nil, fail("P12", "", "%v", err)
	}
	digest, err := jcs.Digest(canonical)
	if err != nil {
		return nil, fail("P12", "", "%v", err)
	}
	p := withDefaults()
	if err := strictUnmarshal(js, p); err != nil {
		return nil, fail("P11", "", "%v", err)
	}
	if err := decodeParameters(p); err != nil {
		return nil, err
	}
	if err := check(p, rt); err != nil {
		return nil, err
	}
	p.digest, p.document = digest, string(canonical)
	return p, nil
}

// withDefaults returns a policy pre-filled with the schema defaults; decoding
// into it keeps every default the document does not override.
func withDefaults() *Policy {
	return &Policy{Spec: Spec{
		Approvals:      Approvals{OneTime: OneTimeApprovals{TTLSeconds: 120, ProposalTTLSeconds: 600}},
		StandingLimits: StandingLimits{MaxTTLSeconds: CapTTLSeconds, MaxUses: CapUses, MinIntervalSeconds: CapMinIntervalSeconds},
		Witness:        Witness{VerifyTimeoutSeconds: 90, ReconciliationMaxAgeSeconds: 120},
		GitOps:         GitOps{Detection: "deny"},
	}}
}

func (r *Requirements) UnmarshalJSON(b []byte) error {
	type plain Requirements
	v := plain{RefuseWhenAutoscaled: true}
	if err := strictUnmarshal(b, &v); err != nil {
		return err
	}
	*r = Requirements(v)
	return nil
}

func (o *Owner) UnmarshalJSON(b []byte) error {
	type plain Owner
	v := plain{CandidateBranchPrefix: "openkubes-proposals/"}
	if err := strictUnmarshal(b, &v); err != nil {
		return err
	}
	*o = Owner(v)
	return nil
}

func strictUnmarshal(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data")
	}
	return nil
}

func decodeParameters(p *Policy) error {
	for i := range p.Spec.Rules {
		r := &p.Spec.Rules[i]
		path := fmt.Sprintf("/spec/rules/%d/parameters", i)
		if r.Requirements == nil {
			r.Requirements = &Requirements{RefuseWhenAutoscaled: true}
		}
		raw := []byte(r.Parameters)
		if len(raw) == 0 {
			raw = []byte("{}")
		}
		var err error
		switch r.Action {
		case ScaleDeployment:
			r.Scale = &ScaleParams{}
			err = strictUnmarshal(raw, r.Scale)
		case SetDeploymentImage:
			r.Image = &ImageParams{}
			err = strictUnmarshal(raw, r.Image)
		case RestoreRollout:
			err = strictUnmarshal(raw, &struct{}{})
		case EvictUnhealthyPod:
			r.Evict = &EvictParams{ReadinessFailureSeconds: 30}
			err = strictUnmarshal(raw, r.Evict)
		case SetIngressBackend:
			r.Ingress = &IngressParams{}
			err = strictUnmarshal(raw, r.Ingress)
		case ProposeGitPR:
			r.GitPR = &GitPRParams{}
			err = strictUnmarshal(raw, r.GitPR)
		default:
			return fail("P5", fmt.Sprintf("/spec/rules/%d/action", i), "unknown action %q", r.Action)
		}
		if err != nil {
			return fail("P11", path, "%v", err)
		}
	}
	return nil
}

// check enforces the loader rules that JSON Schema cannot express and returns
// every violation.
func check(p *Policy, rt Runtime) error {
	var errs []error
	add := func(rule, path, format string, args ...any) {
		errs = append(errs, fail(rule, path, format, args...))
	}
	s := &p.Spec

	// P1: production needs a second approver for every decision kind.
	if s.Environment == "production" {
		for _, q := range []struct {
			name string
			n    int
		}{{"oneTime", s.Approvals.OneTime.Required}, {"mandate", s.Approvals.Mandate.Required}, {"reconciliation", s.Approvals.Reconciliation.Required}} {
			if q.n < 2 {
				add("P1", "/spec/approvals/"+q.name+"/required", "production requires at least 2 approvals, got %d", q.n)
			}
		}
	}

	// P3: never govern system or control-plane namespaces.
	for i, ns := range s.Namespaces {
		if slices.Contains(reservedNamespaces, ns) || slices.Contains(rt.ControlPlaneNamespaces, ns) {
			add("P3", fmt.Sprintf("/spec/namespaces/%d", i), "namespace %q is reserved", ns)
		}
	}

	// P4: unique owner names; P2 for owner targets.
	owners := map[string]*Owner{}
	for i := range s.GitOps.Owners {
		o := &s.GitOps.Owners[i]
		path := fmt.Sprintf("/spec/gitops/owners/%d", i)
		if owners[o.Name] != nil {
			add("P4", path+"/name", "duplicate owner name %q", o.Name)
		}
		owners[o.Name] = o
		if !slices.Contains(s.Namespaces, o.Target.Namespace) {
			add("P2", path+"/target/namespace", "namespace %q is not listed in spec.namespaces", o.Target.Namespace)
		}
	}

	names := map[string]bool{}
	for i := range s.Rules {
		r := &s.Rules[i]
		path := fmt.Sprintf("/spec/rules/%d", i)
		// P4: unique rule names.
		if names[r.Name] {
			add("P4", path+"/name", "duplicate rule name %q", r.Name)
		}
		names[r.Name] = true
		// P2: rule targets stay inside the governed namespaces.
		if !slices.Contains(s.Namespaces, r.Target.Namespace) {
			add("P2", path+"/target/namespace", "namespace %q is not listed in spec.namespaces", r.Target.Namespace)
		}
		// P5: never below the plugin's tier floor.
		a, known := actions[r.Action]
		if !known {
			add("P5", path+"/action", "unknown action %q", r.Action)
			continue
		}
		if r.Tier.rank() < a.floor.rank() {
			add("P5", path+"/tier", "%s is below the %s floor of %s", r.Tier, a.floor, r.Action)
		}
		// P6: standing authority only for provably redundant, stateless workloads.
		if r.Tier == HOTLEligible {
			q := r.Requirements
			if q.MinReplicas < 2 {
				add("P6", path+"/requirements/minReplicas", "HOTL_ELIGIBLE requires minReplicas >= 2")
			}
			if q.PodDisruptionBudget != "required" {
				add("P6", path+"/requirements/podDisruptionBudget", "HOTL_ELIGIBLE requires a PodDisruptionBudget")
			}
			if q.PodTemplateProfile != "stateless-unprivileged" {
				add("P6", path+"/requirements/podTemplateProfile", "HOTL_ELIGIBLE requires podTemplateProfile stateless-unprivileged")
			}
		}
		// P7: a standing restore may only restore the pinned template; standing
		// settings are meaningless (and refused) anywhere else.
		hotlRestore := r.Action == RestoreRollout && r.Tier == HOTLEligible
		if hotlRestore && (r.Standing == nil || !r.Standing.PinnedTemplateOnly) {
			add("P7", path+"/standing/pinnedTemplateOnly", "a HOTL_ELIGIBLE restore_rollout requires pinnedTemplateOnly: true")
		}
		if !hotlRestore && r.Standing != nil {
			add("P7", path+"/standing", "standing is only allowed on a HOTL_ELIGIBLE restore_rollout rule")
		}
		switch r.Action {
		case SetDeploymentImage:
			// P8: image changes need an explicit registry allow-list.
			if s.Images == nil {
				add("P8", path, "set_deployment_image requires spec.images")
			}
		case ScaleDeployment:
			// P10.
			if r.Scale.Replicas.Min > r.Scale.Replicas.Max {
				add("P10", path+"/parameters/replicas", "min %d is greater than max %d", r.Scale.Replicas.Min, r.Scale.Replicas.Max)
			}
		case ProposeGitPR:
			// P9: the PR target must lie within its declared owner.
			o := owners[r.GitPR.Owner]
			if o == nil {
				add("P9", path+"/parameters/owner", "unknown GitOps owner %q", r.GitPR.Owner)
			} else if !targetWithin(r.Target, o.Target) {
				add("P9", path+"/target", "target is not within owner %q", o.Name)
			}
		}
	}
	return errors.Join(errs...)
}

// targetWithin reports whether every object inner can match is matched by outer.
func targetWithin(inner, outer Target) bool {
	if inner.Namespace != outer.Namespace {
		return false
	}
	switch {
	case outer.Any:
		return true
	case outer.Selector != nil:
		if inner.Selector == nil {
			return false
		}
		for k, v := range outer.Selector.MatchLabels {
			if got, ok := inner.Selector.MatchLabels[k]; !ok || got != v {
				return false
			}
		}
		return true
	default:
		if len(inner.Names) == 0 {
			return false
		}
		for _, n := range inner.Names {
			if !slices.Contains(outer.Names, n) {
				return false
			}
		}
		return true
	}
}
