package engine

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"time"

	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

var revisionPattern = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)

// rollout is the live view of a Deployment, its owned ReplicaSets and Pods
// (lab: rolloutFacts).
type rollout struct {
	d                                   Object
	selector                            map[string]string
	desired, ready, updated, generation int
	stable                              bool // observedGeneration == generation
	revisions                           []revision
	current                             string // revision whose template is the Deployment's
	blocked                             bool   // the current revision's Pods are failing
	pods                                []Object
}

type revision struct {
	number   string
	template Object // normalized
	ready    int
	current  bool
}

func readRollout(ctx context.Context, env Env, t store.Target) (rollout, error) {
	var r rollout
	d, err := liveTarget(ctx, env, "Deployment", t)
	if err != nil {
		return r, err
	}
	if r.selector, err = deploymentBasics(d); err != nil {
		return r, err
	}
	r.d = d
	var ok bool
	if r.desired, ok = integer(d, "spec", "replicas"); !ok {
		return r, refuse("MALFORMED_OBJECT", "deployment %s has no replica count", t.Name)
	}
	r.ready, _ = integer(d, "status", "readyReplicas")
	r.updated, _ = integer(d, "status", "updatedReplicas")
	r.generation, _ = integer(d, "metadata", "generation")
	observed, _ := integer(d, "status", "observedGeneration")
	r.stable = observed == r.generation
	uid := str(d, "metadata", "uid")
	template := digest(obj(d, "spec", "template"))

	sets, err := env.Live.List(ctx, "ReplicaSet", t.Namespace, r.selector)
	if err != nil {
		return r, err
	}
	owned := map[string]string{}
	for _, rs := range sets {
		if !controlledBy(rs, "Deployment", uid) {
			continue
		}
		n := str(rs, "metadata", "annotations", "deployment.kubernetes.io/revision")
		tpl := normalizedTemplate(obj(rs, "spec", "template"))
		ready, _ := integer(rs, "status", "readyReplicas")
		rev := revision{number: n, template: tpl, ready: ready, current: digest(tpl) == template}
		if rev.current {
			r.current = n
		}
		owned[str(rs, "metadata", "uid")] = n
		r.revisions = append(r.revisions, rev)
	}
	pods, err := env.Live.List(ctx, "Pod", t.Namespace, r.selector)
	if err != nil {
		return r, err
	}
	for _, p := range pods {
		rev := owned[controllerUID(p, "ReplicaSet")]
		if rev == "" {
			continue
		}
		r.pods = append(r.pods, p)
		if rev != r.current {
			continue
		}
		for _, item := range list(p, "status", "containerStatuses") {
			c, _ := item.(map[string]any)
			switch str(c, "state", "waiting", "reason") {
			case "ImagePullBackOff", "ErrImagePull", "CrashLoopBackOff":
				r.blocked = true
			}
		}
		if since, ok := sinceCondition(p, "Ready", "False", env.Now); ok && since >= 2*time.Minute {
			r.blocked = true
		}
	}
	return r, nil
}

// --- restore_rollout --------------------------------------------------------

// Restore sets a Deployment's Pod template back to an owned, healthy earlier
// revision (lab: restore_deployment_rollout). Under a mandate only the pinned
// template is eligible, and only while the current rollout is failing.
type Restore struct{}

func (Restore) Action() policy.Action { return policy.RestoreRollout }
func (Restore) Kind() string          { return "Deployment" }
func (Restore) HOTLCapable() bool     { return true }

type restoreParams struct {
	Revision string `json:"revision"`
}

type restorePins struct {
	DeploymentUID  string `json:"deployment_uid"`
	TemplateDigest string `json:"template_digest"`
}

func (Restore) Plan(ctx context.Context, env Env, t store.Target, params string) (Plan, error) {
	var p restoreParams
	if err := decodeParams(params, &p); err != nil {
		return Plan{}, err
	}
	if !revisionPattern.MatchString(p.Revision) {
		return Plan{}, refuse(CodeBadParameters, "revision %q is not a revision number", p.Revision)
	}
	r, err := readRollout(ctx, env, t)
	if err != nil {
		return Plan{}, err
	}
	if _, err := requirements(ctx, env.Live, env.Rule, r.d); err != nil {
		return Plan{}, err
	}
	var target *revision
	for i := range r.revisions {
		if r.revisions[i].number == p.Revision {
			target = &r.revisions[i]
		}
	}
	switch {
	case target == nil:
		return Plan{}, refuse("NO_ELIGIBLE_REVISION", "deployment %s owns no ReplicaSet with revision %s", t.Name, p.Revision)
	case target.current:
		return Plan{}, refuse(CodeNoChange, "revision %s is already the current template", p.Revision)
	case !safePodSpec(obj(target.template, "spec")):
		return Plan{}, refuse("UNSAFE_POD_TEMPLATE", "revision %s is outside the stateless-unprivileged profile", p.Revision)
	case target.ready < 1:
		return Plan{}, refuse("NO_ELIGIBLE_REVISION", "revision %s has no observed Ready Pod", p.Revision)
	}
	if m := env.Mandate; m != nil {
		var pins restorePins
		if !decodeInto(jsonRaw(m.Pins), &pins) || pins.DeploymentUID != str(r.d, "metadata", "uid") {
			return Plan{}, refuse(CodeStateChanged, "deployment %s is not the one the mandate pinned", t.Name)
		}
		if rev := eligibleRestore(r, pins); rev != p.Revision {
			return Plan{}, refuse("HITL_REQUIRED", "revision %s is not the pinned healthy template of a failing rollout", p.Revision)
		}
	}
	patch, err := guardedPatch(r.d, env.TransitionID, PatchOp{Op: "replace", Path: "/spec/template", Value: target.template})
	if err != nil {
		return Plan{}, err
	}
	uid, version, _ := identity(r.d)
	t.UID = uid
	from, to := digest(normalizedTemplate(obj(r.d, "spec", "template"))), digest(target.template)
	return Plan{
		Target:     t,
		Parameters: p,
		Before:     map[string]any{"uid": uid, "resourceVersion": version, "generation": r.generation, "template_digest": from, "revision": r.current},
		Expected:   map[string]any{"template_digest": to, "generation": r.generation + 1, "replicas": r.desired},
		Call:       APICall{Verb: "patch", Kind: "Deployment", Namespace: t.Namespace, Name: t.Name, Patch: patch},
		Review: Object{
			"changes": []any{map[string]any{"field": "spec.template", "before": "revision " + r.current + " (" + from[:12] + ")",
				"after": "revision " + p.Revision + " (" + to[:12] + ")"}},
			"facts":    map[string]any{"rollout_failing": r.blocked, "desired": r.desired, "updated": r.updated, "revision_ready": target.ready},
			"rollback": "the replaced revision stays as a ReplicaSet; restore it with a new proposal",
		},
	}, nil
}

// eligibleRestore returns the one revision a mandate may restore now, or "".
// (lab: eligibleRestoreRevision)
func eligibleRestore(r rollout, pins restorePins) string {
	if !r.blocked || r.desired < 2 || r.updated == r.desired || !r.stable || str(r.d, "metadata", "uid") != pins.DeploymentUID {
		return ""
	}
	found := ""
	for _, rev := range r.revisions {
		if rev.current || !revisionPattern.MatchString(rev.number) || rev.ready != r.desired ||
			!safePodSpec(obj(rev.template, "spec")) || digest(rev.template) != pins.TemplateDigest {
			continue
		}
		if found != "" {
			return ""
		}
		found = rev.number
	}
	return found
}

// Pins binds the Deployment and its current, healthy template. A mandate is
// granted only while the rollout is complete and every replica is Ready.
func (Restore) Pins(ctx context.Context, env Env, t store.Target) (string, error) {
	r, err := readRollout(ctx, env, t)
	if err != nil {
		return "", err
	}
	if _, err := requirements(ctx, env.Live, env.Rule, r.d); err != nil {
		return "", err
	}
	if !r.stable || r.updated != r.desired || r.ready != r.desired || r.blocked {
		return "", refuse("ROLLOUT_NOT_STABLE", "grant the mandate while %s is fully rolled out and Ready", t.Name)
	}
	if env.Rule.Standing == nil || !env.Rule.Standing.PinnedTemplateOnly {
		return "", refuse(policy.ReasonMandateNotAllowed, "rule %s does not pin templates", env.Rule.Name)
	}
	return canonicalJSON(restorePins{DeploymentUID: str(r.d, "metadata", "uid"), TemplateDigest: digest(normalizedTemplate(obj(r.d, "spec", "template")))})
}

func (Restore) Detect(ctx context.Context, env Env, m store.Mandate) (string, error) {
	r, err := readRollout(ctx, env, m.Target)
	if err != nil {
		return "", err
	}
	if !r.blocked {
		return "", nil
	}
	var pins restorePins
	if !decodeInto(jsonRaw(m.Pins), &pins) {
		return "", refuse(CodeStateChanged, "unreadable mandate pins")
	}
	rev := eligibleRestore(r, pins)
	if rev == "" {
		return "", refuse("HITL_REQUIRED", "the rollout of %s is failing but no healthy owned revision matches the mandate", m.Target.Name)
	}
	return canonicalJSON(restoreParams{Revision: rev})
}

func (Restore) Observe(p Plan) []ObjectRef {
	return []ObjectRef{{Kind: "Deployment", Namespace: p.Target.Namespace, Name: p.Target.Name}}
}

func (Restore) Satisfied(p Plan, tx string, observed [][]Object) bool {
	var want struct {
		TemplateDigest string `json:"template_digest"`
		Generation     int    `json:"generation"`
		Replicas       int    `json:"replicas"`
	}
	d := single(observed)
	if d == nil || !decodeInto(p.Expected, &want) {
		return false
	}
	gen, _ := integer(d, "metadata", "generation")
	observedGen, _ := integer(d, "status", "observedGeneration")
	ready, _ := integer(d, "status", "readyReplicas")
	updated, _ := integer(d, "status", "updatedReplicas")
	return str(d, "metadata", "uid") == p.Target.UID && annotated(d, tx) &&
		digest(normalizedTemplate(obj(d, "spec", "template"))) == want.TemplateDigest &&
		gen == want.Generation && observedGen == gen && ready == want.Replicas && updated == want.Replicas
}

// --- evict_unhealthy_pod ----------------------------------------------------

// Evict evicts the one failing Pod of a Deployment through the Eviction API, so
// the PodDisruptionBudget decides (lab: evict_unhealthy_owned_pod).
type Evict struct{}

func (Evict) Action() policy.Action { return policy.EvictUnhealthyPod }
func (Evict) Kind() string          { return "Deployment" }
func (Evict) HOTLCapable() bool     { return true }

type evictPins struct {
	DeploymentUID string `json:"deployment_uid"`
	SpecDigest    string `json:"spec_digest"`
	PDBUID        string `json:"pdb_uid"`
	PDBDigest     string `json:"pdb_spec_digest"`
}

type podView struct {
	Name     string `json:"name"`
	UID      string `json:"uid"`
	Version  string `json:"resourceVersion"`
	Ready    bool   `json:"ready"`
	Signal   string `json:"signal,omitempty"`
	deleting bool
	phase    string
}

// repairView is the lab's RepairSnapshot: the Deployment, its PDB and Pods.
type repairView struct {
	d        Object
	pdb      Object
	pins     evictPins
	selector map[string]string
	pods     []podView
	desired  int
	current  int // PDB currentHealthy
	minimum  int // PDB desiredHealthy
}

func readRepair(ctx context.Context, env Env, t store.Target) (repairView, error) {
	var v repairView
	d, err := liveTarget(ctx, env, "Deployment", t)
	if err != nil {
		return v, err
	}
	selector, err := deploymentBasics(d)
	if err != nil {
		return v, err
	}
	pdb, err := requirements(ctx, env.Live, env.Rule, d)
	if err != nil {
		return v, err
	}
	if pdb == nil {
		return v, refuse("PDB_MISSING", "rule %s must require a PodDisruptionBudget", env.Rule.Name)
	}
	v.d, v.pdb, v.selector = d, pdb, selector
	v.desired, _ = integer(d, "spec", "replicas")
	gen, _ := integer(d, "metadata", "generation")
	observed, _ := integer(d, "status", "observedGeneration")
	updated, _ := integer(d, "status", "updatedReplicas")
	if v.desired < 2 {
		return v, refuse("INSUFFICIENT_REPLICAS", "eviction needs at least two replicas")
	}
	if observed != gen || updated != v.desired {
		return v, refuse("ROLLOUT_NOT_STABLE", "%d of %d replicas use the current template", updated, v.desired)
	}
	v.current, _ = integer(pdb, "status", "currentHealthy")
	v.minimum, _ = integer(pdb, "status", "desiredHealthy")
	v.pins = evictPins{DeploymentUID: str(d, "metadata", "uid"), SpecDigest: digest(obj(d, "spec")),
		PDBUID: str(pdb, "metadata", "uid"), PDBDigest: digest(obj(pdb, "spec"))}

	sets, err := env.Live.List(ctx, "ReplicaSet", t.Namespace, selector)
	if err != nil {
		return v, err
	}
	owners := map[string]bool{}
	for _, rs := range sets {
		if controlledBy(rs, "Deployment", v.pins.DeploymentUID) && digest(obj(rs, "spec", "template", "spec")) == digest(obj(d, "spec", "template", "spec")) {
			owners[str(rs, "metadata", "uid")] = true
		}
	}
	pods, err := env.Live.List(ctx, "Pod", t.Namespace, selector)
	if err != nil {
		return v, err
	}
	namePattern := regexp.MustCompile("^" + regexp.QuoteMeta(t.Name) + "-[a-z0-9]+-[a-z0-9]+$")
	q := env.Rule.Evict
	for _, p := range pods {
		uid, version, err := identity(p)
		if err != nil {
			return v, err
		}
		if !namePattern.MatchString(str(p, "metadata", "name")) || !safePodSpec(obj(p, "spec")) {
			return v, refuse("UNSAFE_REPAIR_POD", "pod %s is outside the repair scope", str(p, "metadata", "name"))
		}
		if !owners[controllerUID(p, "ReplicaSet")] {
			return v, refuse("FOREIGN_REPAIR_OWNER", "pod %s is not owned by the current ReplicaSet of %s", str(p, "metadata", "name"), t.Name)
		}
		pv := podView{Name: str(p, "metadata", "name"), UID: uid, Version: version, deleting: get(p, "metadata", "deletionTimestamp") != nil,
			phase: str(p, "status", "phase")}
		pv.Ready = condition(p, "Ready", "True")
		signal := func(s string) {
			if slices.Contains(q.FailureSignals, s) {
				pv.Signal = s
			}
		}
		if since, ok := sinceCondition(p, "Ready", "False", env.Now); ok && since >= time.Duration(q.ReadinessFailureSeconds)*time.Second {
			signal("persistent-readiness-failure")
		}
		for _, item := range list(p, "status", "containerStatuses") {
			c, _ := item.(map[string]any)
			for _, term := range []Object{obj(c, "state", "terminated"), obj(c, "lastState", "terminated")} {
				if code, ok := integer(term, "exitCode"); ok && slices.Contains(q.FixtureExitCodes, code) {
					signal("fixture-exit-code")
				}
			}
			if str(c, "lastState", "terminated", "reason") == "OOMKilled" {
				signal("oom-killed")
			}
			if str(c, "state", "waiting", "reason") == "CrashLoopBackOff" {
				signal("crash-loop")
			}
		}
		v.pods = append(v.pods, pv)
	}
	return v, nil
}

// candidate picks the one Pod to evict without losing healthy capacity
// (lab: repairCandidate).
func (v repairView) candidate() (podView, error) {
	var c podView
	if len(v.pods) < 2 || len(v.pods) != v.desired || v.minimum < 1 || v.current < v.minimum {
		return c, refuse("INSUFFICIENT_HEALTHY_CAPACITY", "%d pods, %d of %d healthy", len(v.pods), v.current, v.minimum)
	}
	ready := 0
	for _, p := range v.pods {
		if p.deleting || p.phase != "Running" {
			return c, refuse("REPAIR_ALREADY_CONVERGING", "pod %s is %s", p.Name, p.phase)
		}
		if p.Ready {
			ready++
		} else if p.Signal != "" {
			c = p
		}
	}
	if ready == len(v.pods) {
		return c, refuse("NO_REPAIR_NEEDED", "every pod is Ready")
	}
	if ready != len(v.pods)-1 || ready < v.minimum || c.UID == "" {
		return c, refuse("NO_SAFE_REPAIR_CANDIDATE", "%d of %d pods Ready; no single failing pod to evict", ready, len(v.pods))
	}
	return c, nil
}

func (Evict) Plan(ctx context.Context, env Env, t store.Target, params string) (Plan, error) {
	var p struct{}
	if err := decodeParams(params, &p); err != nil {
		return Plan{}, err
	}
	v, err := readRepair(ctx, env, t)
	if err != nil {
		return Plan{}, err
	}
	if m := env.Mandate; m != nil {
		var pins evictPins
		if !decodeInto(jsonRaw(m.Pins), &pins) || pins != v.pins {
			return Plan{}, refuse("HITL_REQUIRED", "deployment %s or its PodDisruptionBudget changed since the mandate was granted", t.Name)
		}
	}
	c, err := v.candidate()
	if err != nil {
		return Plan{}, err
	}
	var readyUIDs []string
	for _, p := range v.pods {
		if p.Ready {
			readyUIDs = append(readyUIDs, p.UID)
		}
	}
	slices.Sort(readyUIDs)
	gen, _ := integer(v.d, "metadata", "generation")
	t.UID = v.pins.DeploymentUID
	return Plan{
		Target:     t,
		Parameters: map[string]any{},
		Before: map[string]any{"deployment": v.pins, "generation": gen, "pod": c,
			"pdb": map[string]any{"currentHealthy": v.current, "desiredHealthy": v.minimum}},
		Expected: map[string]any{"pins": v.pins, "generation": gen, "evicted_uid": c.UID, "ready_uids": readyUIDs, "pods": len(v.pods),
			"selector": v.selector},
		Call: APICall{Verb: "evict", Kind: "Pod", Namespace: t.Namespace, Name: c.Name, UID: c.UID, Version: c.Version},
		Review: Object{
			"changes":  []any{map[string]any{"field": "pod " + c.Name, "before": "present, failing (" + c.Signal + ")", "after": "evicted; the ReplicaSet replaces it"}},
			"facts":    map[string]any{"ready": len(readyUIDs), "pods": len(v.pods), "pdb_desired_healthy": v.minimum},
			"rollback": "none needed: the Deployment recreates the Pod from its unchanged template",
		},
	}, nil
}

func (Evict) Pins(ctx context.Context, env Env, t store.Target) (string, error) {
	v, err := readRepair(ctx, env, t)
	if err != nil {
		return "", err
	}
	return canonicalJSON(v.pins)
}

func (Evict) Detect(ctx context.Context, env Env, m store.Mandate) (string, error) {
	v, err := readRepair(ctx, env, m.Target)
	if err != nil {
		return "", err
	}
	if _, err := v.candidate(); err != nil {
		if Code(err) == "NO_REPAIR_NEEDED" {
			return "", nil
		}
		return "", err
	}
	return "{}", nil
}

func (Evict) Observe(p Plan) []ObjectRef {
	var want struct {
		Selector map[string]string `json:"selector"`
	}
	_ = decodeInto(p.Expected, &want)
	return []ObjectRef{
		{Kind: "Deployment", Namespace: p.Target.Namespace, Name: p.Target.Name},
		{Kind: "Pod", Namespace: p.Target.Namespace, Selector: want.Selector},
	}
}

// Satisfied requires the read-back the lab requires: the same Deployment and
// spec, the evicted Pod gone, as many Pods as before, all Running and Ready,
// and every Pod that was Ready before still Ready.
func (Evict) Satisfied(p Plan, tx string, observed [][]Object) bool {
	var want struct {
		Pins       evictPins         `json:"pins"`
		Generation int               `json:"generation"`
		Evicted    string            `json:"evicted_uid"`
		ReadyUIDs  []string          `json:"ready_uids"`
		Pods       int               `json:"pods"`
		Selector   map[string]string `json:"selector"`
	}
	if len(observed) != 2 || len(observed[0]) != 1 || !decodeInto(p.Expected, &want) || len(want.Selector) == 0 {
		return false
	}
	d := observed[0][0]
	gen, _ := integer(d, "metadata", "generation")
	if str(d, "metadata", "uid") != want.Pins.DeploymentUID || digest(obj(d, "spec")) != want.Pins.SpecDigest ||
		gen != want.Generation || len(observed[1]) != want.Pods {
		return false
	}
	readyNow := map[string]bool{}
	for _, pod := range observed[1] {
		if str(pod, "metadata", "uid") == want.Evicted || !condition(pod, "Ready", "True") ||
			get(pod, "metadata", "deletionTimestamp") != nil || str(pod, "status", "phase") != "Running" {
			return false
		}
		readyNow[str(pod, "metadata", "uid")] = true
	}
	for _, uid := range want.ReadyUIDs {
		if !readyNow[uid] {
			return false
		}
	}
	return true
}

// jsonRaw decodes stored canonical JSON (nil if it does not decode).
func jsonRaw(s string) any {
	var v any
	if json.Unmarshal([]byte(s), &v) != nil {
		return nil
	}
	return v
}
