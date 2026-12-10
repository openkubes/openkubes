package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"openkubes.org/research/ok-control-plane/internal/jcs"
	"openkubes.org/research/ok-control-plane/internal/policy"
)

// TransitionAnnotation correlates an object with the operation that changed it.
const TransitionAnnotation = "ops.openkubes.io/transition-id"

func get(o Object, path ...string) any {
	var v any = o
	for _, k := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

func obj(o Object, path ...string) Object { m, _ := get(o, path...).(map[string]any); return m }
func str(o Object, path ...string) string { s, _ := get(o, path...).(string); return s }
func list(o Object, path ...string) []any { l, _ := get(o, path...).([]any); return l }

// integer reads a whole JSON number.
// SafePodSpec reports whether a pod spec is in the stateless-unprivileged
// profile the repair and restore plugins require.
func SafePodSpec(spec Object) bool { return safePodSpec(spec) }

// Integer reads a whole number at path whichever way the reader decoded it
// (float64, int, int64 or json.Number).
func Integer(o Object, path ...string) (int, bool) { return integer(o, path...) }

func integer(o Object, path ...string) (int, bool) {
	switch n := get(o, path...).(type) {
	case float64:
		if n == math.Trunc(n) && math.Abs(n) < 1<<53 {
			return int(n), true
		}
	case int:
		return n, true
	case int64:
		return int(n), true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	}
	return 0, false
}

func stringMap(o Object, path ...string) map[string]string {
	out := map[string]string{}
	for k, v := range obj(o, path...) {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

// digest is sha256(JCS(v)) in hex; v must be JSON-encodable.
func digest(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	d, err := jcs.Digest(raw)
	if err != nil {
		panic(err)
	}
	return d
}

// canonicalJSON encodes v as ok-jcs-v1 canonical JSON.
func canonicalJSON(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	c, err := jcs.Canonicalize(raw)
	return string(c), err
}

// decodeParams decodes a request's parameters strictly into v.
func decodeParams(params string, v any) error {
	if params == "" {
		params = "{}"
	}
	if _, err := jcs.Canonicalize([]byte(params)); err != nil {
		return refuse(CodeBadParameters, "%v", err)
	}
	dec := json.NewDecoder(strings.NewReader(params))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return refuse(CodeBadParameters, "%v", err)
	}
	return nil
}

// identity returns uid and resourceVersion, refusing an object without them.
func identity(o Object) (uid, version string, err error) {
	uid, version = str(o, "metadata", "uid"), str(o, "metadata", "resourceVersion")
	if uid == "" || version == "" {
		return "", "", refuse("MALFORMED_OBJECT", "object without uid or resourceVersion")
	}
	return uid, version, nil
}

// guardedPatch prefixes ops with server-enforced preconditions (the object is
// exactly the one planned against) and appends the transition annotation.
func guardedPatch(o Object, transitionID string, ops ...PatchOp) ([]PatchOp, error) {
	uid, version, err := identity(o)
	if err != nil {
		return nil, err
	}
	out := []PatchOp{{Op: "test", Path: "/metadata/uid", Value: uid}, {Op: "test", Path: "/metadata/resourceVersion", Value: version}}
	out = append(out, ops...)
	if get(o, "metadata", "annotations") == nil {
		out = append(out, PatchOp{Op: "add", Path: "/metadata/annotations", Value: map[string]any{TransitionAnnotation: transitionID}})
	} else {
		out = append(out, PatchOp{Op: "add", Path: "/metadata/annotations/" + strings.ReplaceAll(TransitionAnnotation, "/", "~1"), Value: transitionID})
	}
	return out, nil
}

// deploymentBasics refuses a Deployment that is deleting or paused, or whose
// selector is not plain matchLabels. It returns the selector.
func deploymentBasics(d Object) (map[string]string, error) {
	if get(d, "metadata", "deletionTimestamp") != nil || get(d, "spec", "paused") == true {
		return nil, refuse("DEPLOYMENT_UNAVAILABLE", "deployment %s is deleting or paused", str(d, "metadata", "name"))
	}
	sel := obj(d, "spec", "selector")
	labels := stringMap(sel, "matchLabels")
	if len(sel) != 1 || len(labels) == 0 || len(labels) != len(obj(sel, "matchLabels")) {
		return nil, refuse("UNSUPPORTED_SELECTOR", "deployment %s needs a nonempty matchLabels selector", str(d, "metadata", "name"))
	}
	return labels, nil
}

// requirements applies a rule's live requirements to a Deployment
// (spec/policy.md: requirements). It returns the matching PDB, if required.
func requirements(ctx context.Context, live LiveReader, rule *policy.Rule, d Object) (Object, error) {
	q := rule.Requirements
	if q == nil {
		return nil, nil
	}
	name, ns := str(d, "metadata", "name"), str(d, "metadata", "namespace")
	replicas, ok := integer(d, "spec", "replicas")
	if !ok {
		return nil, refuse("MALFORMED_OBJECT", "deployment %s has no replica count", name)
	}
	if q.MinReplicas > 0 && replicas < q.MinReplicas {
		return nil, refuse("INSUFFICIENT_REPLICAS", "deployment %s has %d replicas; rule %s needs at least %d", name, replicas, rule.Name, q.MinReplicas)
	}
	if q.PodTemplateProfile == "stateless-unprivileged" && !safePodSpec(obj(d, "spec", "template", "spec")) {
		return nil, refuse("UNSAFE_POD_TEMPLATE", "deployment %s is outside the stateless-unprivileged profile", name)
	}
	if q.RefuseWhenAutoscaled {
		hpas, err := live.List(ctx, "HorizontalPodAutoscaler", ns, nil)
		if err != nil {
			return nil, err
		}
		for _, h := range hpas {
			if str(h, "spec", "scaleTargetRef", "kind") == "Deployment" && str(h, "spec", "scaleTargetRef", "name") == name {
				return nil, refuse("AUTOSCALER_OWNS_TARGET", "an autoscaler owns the replicas of %s", name)
			}
		}
	}
	if q.PodDisruptionBudget != "required" {
		return nil, nil
	}
	pdbs, err := live.List(ctx, "PodDisruptionBudget", ns, nil)
	if err != nil {
		return nil, err
	}
	var match Object
	for _, p := range pdbs {
		if digest(obj(p, "spec", "selector")) != digest(obj(d, "spec", "selector")) {
			continue
		}
		if match != nil {
			return nil, refuse("DISRUPTION_PROTECTION_NOT_PROVEN", "more than one PodDisruptionBudget selects %s", name)
		}
		match = p
	}
	if match == nil {
		return nil, refuse("PDB_MISSING", "no PodDisruptionBudget selects %s", name)
	}
	gen, _ := integer(match, "metadata", "generation")
	observed, _ := integer(match, "status", "observedGeneration")
	expected, _ := integer(match, "status", "expectedPods")
	desired, _ := integer(match, "status", "desiredHealthy")
	policyName := str(match, "spec", "unhealthyPodEvictionPolicy")
	if get(match, "metadata", "deletionTimestamp") != nil || observed != gen || expected != replicas || desired < 1 ||
		(policyName != "" && policyName != "IfHealthyBudget") {
		return nil, refuse("DISRUPTION_PROTECTION_NOT_PROVEN", "the PodDisruptionBudget of %s does not cover it or is not current", name)
	}
	return match, nil
}

// safePodSpec is the stateless-unprivileged profile (lab: safeRepairSpec).
func safePodSpec(s Object) bool {
	if s["automountServiceAccountToken"] != false {
		return false
	}
	for _, key := range []string{"hostNetwork", "hostPID", "hostIPC", "shareProcessNamespace"} {
		if s[key] != nil && s[key] != false {
			return false
		}
	}
	for _, key := range []string{"initContainers", "ephemeralContainers", "imagePullSecrets"} {
		if len(list(s, key)) > 0 {
			return false
		}
	}
	for _, item := range list(s, "volumes") {
		v, _ := item.(map[string]any)
		if len(v) != 2 || v["emptyDir"] == nil {
			return false
		}
	}
	containers := list(s, "containers")
	if len(containers) == 0 {
		return false
	}
	for _, item := range containers {
		c, _ := item.(map[string]any)
		sc := obj(c, "securityContext")
		if sc["privileged"] == true || sc["allowPrivilegeEscalation"] != false || sc["readOnlyRootFilesystem"] != true ||
			digest(get(sc, "capabilities", "drop")) != digest([]string{"ALL"}) || len(list(sc, "capabilities", "add")) > 0 ||
			len(list(c, "envFrom")) > 0 {
			return false
		}
		for _, e := range list(c, "env") {
			if em, _ := e.(map[string]any); em["valueFrom"] != nil {
				return false
			}
		}
	}
	return true
}

// controlledBy reports whether o's controller owner is kind/uid.
func controlledBy(o Object, kind, uid string) bool {
	for _, item := range list(o, "metadata", "ownerReferences") {
		ref, _ := item.(map[string]any)
		if ref["controller"] == true && ref["kind"] == kind && ref["uid"] == uid {
			return true
		}
	}
	return false
}

func controllerUID(o Object, kind string) string {
	for _, item := range list(o, "metadata", "ownerReferences") {
		ref, _ := item.(map[string]any)
		if ref["controller"] == true && ref["kind"] == kind {
			s, _ := ref["uid"].(string)
			return s
		}
	}
	return ""
}

// normalizedTemplate drops the ReplicaSet's pod-template-hash label so a
// ReplicaSet template compares equal to the Deployment template it came from.
// SpecDigest is the ok-jcs-v1 digest of an object's spec: the before-state
// pin the lab's verifier compares (any spec change changes it).
func SpecDigest(o Object) string { return digest(obj(o, "spec")) }

// TemplateDigest is the digest of a Deployment's pod template without the
// controller's pod-template-hash label, as restore plans and verifies it.
func TemplateDigest(d Object) string { return digest(normalizedTemplate(obj(d, "spec", "template"))) }

func normalizedTemplate(t Object) Object {
	raw, _ := json.Marshal(t)
	var c Object
	_ = json.Unmarshal(raw, &c)
	if labels := obj(c, "metadata", "labels"); labels != nil {
		delete(labels, "pod-template-hash")
	}
	return c
}

// condition reports whether o has the condition with the status.
func condition(o Object, condType, status string) bool {
	for _, item := range list(o, "status", "conditions") {
		c, _ := item.(map[string]any)
		if c["type"] == condType && c["status"] == status {
			return true
		}
	}
	return false
}

// sinceCondition returns how long a condition has had its status, or false.
func sinceCondition(o Object, condType, status string, now time.Time) (time.Duration, bool) {
	for _, item := range list(o, "status", "conditions") {
		c, _ := item.(map[string]any)
		if c["type"] != condType || c["status"] != status {
			continue
		}
		t, err := time.Parse(time.RFC3339, fmt.Sprint(c["lastTransitionTime"]))
		if err != nil {
			return 0, false
		}
		return now.Sub(t), true
	}
	return 0, false
}
