package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

// decodeInto converts a stored JSON value (or a Go value) into v.
func decodeInto(from any, v any) bool {
	raw, err := json.Marshal(from)
	return err == nil && json.Unmarshal(raw, v) == nil
}

// liveTarget reads the target and checks it is still the planned object.
func liveTarget(ctx context.Context, env Env, kind string, t store.Target) (Object, error) {
	o, err := env.Live.Get(ctx, kind, t.Namespace, t.Name)
	if errors.Is(err, ErrNotFound) {
		return nil, refuse(CodeTargetMissing, "%s %s/%s does not exist", kind, t.Namespace, t.Name)
	}
	if err != nil {
		return nil, err
	}
	if t.UID != "" && str(o, "metadata", "uid") != t.UID {
		return nil, refuse(CodeStateChanged, "%s %s/%s was recreated", kind, t.Namespace, t.Name)
	}
	return o, nil
}

func annotated(o Object, transitionID string) bool {
	return transitionID != "" && str(o, "metadata", "annotations", TransitionAnnotation) == transitionID
}

// hitlOnly is embedded by plugins that never run under a mandate.
type hitlOnly struct{}

func (hitlOnly) HOTLCapable() bool { return false }
func (hitlOnly) Pins(context.Context, Env, store.Target) (string, error) {
	return "", refuse(policy.ReasonMandateNotAllowed, "this action is never delegated to a mandate")
}
func (hitlOnly) Detect(context.Context, Env, store.Mandate) (string, error) {
	return "", refuse(policy.ReasonMandateNotAllowed, "this action is never delegated to a mandate")
}

// --- scale_deployment -------------------------------------------------------

// Scale sets a Deployment's replicas (lab: set_deployment_replicas).
type Scale struct{ hitlOnly }

func (Scale) Action() policy.Action { return policy.ScaleDeployment }
func (Scale) Kind() string          { return "Deployment" }

type scaleParams struct {
	Replicas *int `json:"replicas"`
}

func (Scale) Plan(ctx context.Context, env Env, t store.Target, params string) (Plan, error) {
	var p scaleParams
	if err := decodeParams(params, &p); err != nil {
		return Plan{}, err
	}
	if p.Replicas == nil {
		return Plan{}, refuse(CodeBadParameters, "replicas is required")
	}
	if err := env.Rule.CheckReplicas(*p.Replicas); err != nil {
		return Plan{}, asRefusal(err)
	}
	d, err := liveTarget(ctx, env, "Deployment", t)
	if err != nil {
		return Plan{}, err
	}
	if _, err := deploymentBasics(d); err != nil {
		return Plan{}, err
	}
	if _, err := requirements(ctx, env.Live, env.Rule, d); err != nil {
		return Plan{}, err
	}
	current, ok := integer(d, "spec", "replicas")
	if !ok || current < 0 {
		return Plan{}, refuse("MALFORMED_OBJECT", "deployment %s has no replica count", t.Name)
	}
	if current == *p.Replicas {
		return Plan{}, refuse(CodeNoChange, "deployment %s already has %d replicas", t.Name, current)
	}
	patch, err := guardedPatch(d, env.TransitionID, PatchOp{Op: "replace", Path: "/spec/replicas", Value: *p.Replicas})
	if err != nil {
		return Plan{}, err
	}
	uid, version, _ := identity(d)
	gen, _ := integer(d, "metadata", "generation")
	t.UID = uid
	return Plan{
		Target:     t,
		Parameters: map[string]any{"replicas": *p.Replicas},
		Before:     map[string]any{"uid": uid, "resourceVersion": version, "generation": gen, "spec_digest": SpecDigest(d), "replicas": current},
		Expected:   map[string]any{"replicas": *p.Replicas},
		Call:       APICall{Verb: "patch", Kind: "Deployment", Namespace: t.Namespace, Name: t.Name, Patch: patch},
		Review: Object{
			"changes":  []any{map[string]any{"field": "spec.replicas", "before": current, "after": *p.Replicas}},
			"facts":    map[string]any{"autoscaled": false, "generation": gen},
			"rollback": "scale back to " + strconv.Itoa(current) + " replicas with a new proposal",
		},
	}, nil
}

func (Scale) Observe(p Plan) []ObjectRef {
	return []ObjectRef{{Kind: "Deployment", Namespace: p.Target.Namespace, Name: p.Target.Name}}
}

// single returns the one object observed for a one-reference observation.
func single(observed [][]Object) Object {
	if len(observed) != 1 || len(observed[0]) != 1 {
		return nil
	}
	return observed[0][0]
}

func (Scale) Satisfied(p Plan, tx string, observed [][]Object) bool {
	var want struct{ Replicas int }
	d := single(observed)
	if d == nil || !decodeInto(p.Expected, &want) {
		return false
	}
	n, ok := integer(d, "spec", "replicas")
	return ok && n == want.Replicas && str(d, "metadata", "uid") == p.Target.UID && annotated(d, tx)
}

// --- set_deployment_image ---------------------------------------------------

// Image sets one container's image (lab: set_deployment_image).
type Image struct{ hitlOnly }

func (Image) Action() policy.Action { return policy.SetDeploymentImage }
func (Image) Kind() string          { return "Deployment" }

type imageParams struct {
	Container string `json:"container"`
	Image     string `json:"image"`
}

func (Image) Plan(ctx context.Context, env Env, t store.Target, params string) (Plan, error) {
	var p imageParams
	if err := decodeParams(params, &p); err != nil {
		return Plan{}, err
	}
	if err := env.Rule.CheckContainer(p.Container); err != nil {
		return Plan{}, asRefusal(err)
	}
	if err := env.Policy.CheckImage(p.Image); err != nil {
		return Plan{}, asRefusal(err)
	}
	d, err := liveTarget(ctx, env, "Deployment", t)
	if err != nil {
		return Plan{}, err
	}
	if _, err := deploymentBasics(d); err != nil {
		return Plan{}, err
	}
	if _, err := requirements(ctx, env.Live, env.Rule, d); err != nil {
		return Plan{}, err
	}
	index, current := -1, ""
	for i, item := range list(d, "spec", "template", "spec", "containers") {
		c, _ := item.(map[string]any)
		if c["name"] == p.Container {
			index, current = i, str(c, "image")
		}
	}
	if index < 0 {
		return Plan{}, refuse("CONTAINER_NOT_FOUND", "container %s not found in deployment %s", p.Container, t.Name)
	}
	if current == p.Image {
		return Plan{}, refuse(CodeNoChange, "container %s already runs %s", p.Container, p.Image)
	}
	at := "/spec/template/spec/containers/" + strconv.Itoa(index)
	patch, err := guardedPatch(d, env.TransitionID,
		PatchOp{Op: "test", Path: at + "/name", Value: p.Container},
		PatchOp{Op: "replace", Path: at + "/image", Value: p.Image})
	if err != nil {
		return Plan{}, err
	}
	uid, version, _ := identity(d)
	gen, _ := integer(d, "metadata", "generation")
	t.UID = uid
	return Plan{
		Target:     t,
		Parameters: map[string]any{"container": p.Container, "image": p.Image},
		Before:     map[string]any{"uid": uid, "resourceVersion": version, "generation": gen, "spec_digest": SpecDigest(d), "container": p.Container, "image": current},
		Expected:   map[string]any{"container": p.Container, "image": p.Image},
		Call:       APICall{Verb: "patch", Kind: "Deployment", Namespace: t.Namespace, Name: t.Name, Patch: patch},
		Review: Object{
			"changes":  []any{map[string]any{"field": "spec.template.spec.containers[" + p.Container + "].image", "before": current, "after": p.Image}},
			"facts":    map[string]any{"generation": gen, "podTemplateProfile": "stateless-unprivileged"},
			"rollback": "set the image back to " + current + " with a new proposal, or restore the previous revision",
		},
	}, nil
}

func (Image) Observe(p Plan) []ObjectRef { return Scale{}.Observe(p) }

func (Image) Satisfied(p Plan, tx string, observed [][]Object) bool {
	var want imageParams
	d := single(observed)
	if d == nil || !decodeInto(p.Expected, &want) {
		return false
	}
	if str(d, "metadata", "uid") != p.Target.UID || !annotated(d, tx) {
		return false
	}
	for _, item := range list(d, "spec", "template", "spec", "containers") {
		c, _ := item.(map[string]any)
		if c["name"] == want.Container {
			return c["image"] == want.Image
		}
	}
	return false
}

// --- set_ingress_backend ----------------------------------------------------

// Ingress switches an Ingress path between allowed backend Services.
type Ingress struct{ hitlOnly }

func (Ingress) Action() policy.Action { return policy.SetIngressBackend }
func (Ingress) Kind() string          { return "Ingress" }

type ingressParams struct {
	Backend string `json:"backend"`
}

const backendPath = "/spec/rules/0/http/paths/0/backend/service/name"

func (Ingress) Plan(ctx context.Context, env Env, t store.Target, params string) (Plan, error) {
	var p ingressParams
	if err := decodeParams(params, &p); err != nil {
		return Plan{}, err
	}
	if err := env.Rule.CheckIngressBackend(p.Backend); err != nil {
		return Plan{}, asRefusal(err)
	}
	q := env.Rule.Ingress
	ing, err := liveTarget(ctx, env, "Ingress", t)
	if err != nil {
		return Plan{}, err
	}
	rules := list(ing, "spec", "rules")
	if len(rules) != 1 {
		return Plan{}, refuse("UNEXPECTED_INGRESS_SHAPE", "ingress %s must have exactly one rule", t.Name)
	}
	rule, _ := rules[0].(map[string]any)
	if rule["host"] != q.Host {
		return Plan{}, refuse("UNEXPECTED_INGRESS_HOST", "ingress %s host is not %s", t.Name, q.Host)
	}
	paths := list(rule, "http", "paths")
	if len(paths) != 1 {
		return Plan{}, refuse("UNEXPECTED_INGRESS_SHAPE", "ingress %s must have exactly one path", t.Name)
	}
	path, _ := paths[0].(map[string]any)
	if path["path"] != q.Path || path["pathType"] != q.PathType {
		return Plan{}, refuse("UNEXPECTED_INGRESS_PATH", "ingress %s path is not %s %s", t.Name, q.PathType, q.Path)
	}
	current := str(path, "backend", "service", "name")
	if port, ok := integer(path, "backend", "service", "port", "number"); !ok || port != q.ServicePort {
		return Plan{}, refuse("UNEXPECTED_INGRESS_PORT", "ingress %s does not use port %d", t.Name, q.ServicePort)
	}
	if env.Rule.CheckIngressBackend(current) != nil {
		return Plan{}, refuse("UNEXPECTED_INGRESS_BACKEND", "ingress %s currently routes to %q, outside the rule", t.Name, current)
	}
	if current == p.Backend {
		return Plan{}, refuse(CodeNoChange, "ingress %s already routes to %s", t.Name, current)
	}
	services := map[string]any{}
	for _, name := range q.Backends {
		svc, err := env.Live.Get(ctx, "Service", t.Namespace, name)
		if errors.Is(err, ErrNotFound) {
			return Plan{}, refuse("UNEXPECTED_SERVICE_SCOPE", "backend service %s does not exist", name)
		}
		if err != nil {
			return Plan{}, err
		}
		if bs := q.BackendService; bs != nil {
			if (bs.Type != "" && str(svc, "spec", "type") != bs.Type) || digest(stringMap(svc, "spec", "selector")) != digest(bs.Selector) {
				return Plan{}, refuse("UNEXPECTED_SERVICE_SCOPE", "backend service %s is outside the rule's scope", name)
			}
		}
		uid, version, err := identity(svc)
		if err != nil {
			return Plan{}, err
		}
		services[name] = map[string]any{"uid": uid, "resourceVersion": version}
	}
	patch, err := guardedPatch(ing, env.TransitionID,
		PatchOp{Op: "test", Path: backendPath, Value: current},
		PatchOp{Op: "replace", Path: backendPath, Value: p.Backend})
	if err != nil {
		return Plan{}, err
	}
	uid, version, _ := identity(ing)
	gen, _ := integer(ing, "metadata", "generation")
	t.UID = uid
	return Plan{
		Target:     t,
		Parameters: map[string]any{"backend": p.Backend},
		Before: map[string]any{"uid": uid, "resourceVersion": version, "generation": gen, "spec_digest": SpecDigest(ing),
			"backend": current, "services": services},
		Expected: map[string]any{"backend": p.Backend},
		Call:     APICall{Verb: "patch", Kind: "Ingress", Namespace: t.Namespace, Name: t.Name, Patch: patch},
		Review: Object{
			"changes":  []any{map[string]any{"field": "spec.rules[0].http.paths[0].backend.service.name", "before": current, "after": p.Backend}},
			"facts":    map[string]any{"host": q.Host, "path": q.Path, "port": q.ServicePort},
			"rollback": "switch back to " + current + " with a new proposal",
		},
	}, nil
}

func (Ingress) Observe(p Plan) []ObjectRef {
	return []ObjectRef{{Kind: "Ingress", Namespace: p.Target.Namespace, Name: p.Target.Name}}
}

func (Ingress) Satisfied(p Plan, tx string, observed [][]Object) bool {
	var want ingressParams
	o := single(observed)
	if o == nil || !decodeInto(p.Expected, &want) {
		return false
	}
	rules := list(o, "spec", "rules")
	if len(rules) != 1 {
		return false
	}
	r, _ := rules[0].(map[string]any)
	paths := list(r, "http", "paths")
	if len(paths) != 1 {
		return false
	}
	path, _ := paths[0].(map[string]any)
	return str(path, "backend", "service", "name") == want.Backend && str(o, "metadata", "uid") == p.Target.UID && annotated(o, tx)
}
