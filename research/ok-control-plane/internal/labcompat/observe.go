package labcompat

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/remote"
)

// ObservationSchema is the old verifier's answer schema.
const ObservationSchema = "ok236.observation/v1"

// Observation is the old verifier's /observe answer.
type Observation struct {
	Schema   string    `json:"schema"`
	Identity string    `json:"identity"`
	At       time.Time `json:"at"`
	Change   Change    `json:"change"`
	Observed Snapshot  `json:"observed"`
}

// Observer is the operator's ad hoc read with the witness's own read-only
// identity (`make observe`, the console's before/after checks). It is unsigned
// and never an input to the engine: the engine's verification is the signed
// attestation.
type Observer struct {
	Live     engine.LiveReader
	Identity string
	Now      func() time.Time
}

func str(o engine.Object, path ...string) string {
	var cur any = map[string]any(o)
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = m[p]
	}
	s, _ := cur.(string)
	return s
}

func field(o engine.Object, path ...string) any {
	var cur any = map[string]any(o)
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	return cur
}

// Observe reads the target of c and reports it in the shape of the proposal's
// before-state, so the two compare field by field.
func (o *Observer) Observe(ctx context.Context, c Change) (Observation, error) {
	if err := validateObserved(c); err != nil {
		return Observation{}, err
	}
	kind := "Deployment"
	if c.Action == ingressAction {
		kind = "Ingress"
	}
	obj, err := o.Live.Get(ctx, kind, c.Namespace, c.Name)
	if err != nil {
		return Observation{}, fmt.Errorf("READ_FAILED: %w", err)
	}
	s := Snapshot{UID: str(obj, "metadata", "uid"), Version: str(obj, "metadata", "resourceVersion"), SpecDigest: engine.SpecDigest(obj)}
	if g, ok := engine.Integer(obj, "metadata", "generation"); ok {
		s.Generation = int64(g)
	}
	switch c.Action {
	case scaleAction:
		if n, ok := engine.Integer(obj, "spec", "replicas"); ok {
			s.Value = n
		}
	case ingressAction:
		if rules, _ := field(obj, "spec", "rules").([]any); len(rules) == 1 {
			r, _ := rules[0].(map[string]any)
			if paths, _ := field(r, "http", "paths").([]any); len(paths) == 1 {
				p, _ := paths[0].(map[string]any)
				s.Value = field(p, "backend", "service", "name")
			}
		}
	case imageAction:
		container, _, _ := strings.Cut(c.Parameter, "=")
		containers, _ := field(obj, "spec", "template", "spec", "containers").([]any)
		for _, item := range containers {
			if m, _ := item.(map[string]any); m["name"] == container {
				s.Value = m["image"]
			}
		}
	case restoreAction:
		s.Value = engine.TemplateDigest(obj)
	}
	now := time.Now
	if o.Now != nil {
		now = o.Now
	}
	return Observation{Schema: ObservationSchema, Identity: o.Identity, At: now().UTC(), Change: c, Observed: s}, nil
}

// validateObserved checks scope like validateChange, but lets the old drills
// observe with placeholder values (any replica count or backend).
func validateObserved(c Change) error {
	if c.Namespace != labNamespace || !resourceName.MatchString(c.Name) {
		return fmt.Errorf("SCOPE_DENIED: observation target")
	}
	switch c.Action {
	case ingressAction:
		if c.Name != "lab-ingress" {
			return fmt.Errorf("SCOPE_DENIED: observation target")
		}
	case scaleAction, imageAction, restoreAction:
	default:
		return fmt.Errorf("UNSUPPORTED_ACTION")
	}
	return nil
}

// Handler serves POST /observe for the operator key.
func (o *Observer) Handler(operatorKey string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !remote.Authorized(r, operatorKey) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/observe" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var c Change
		if err := remote.DecodeStrict(r.Body, &c); err != nil {
			respond(w, 400, map[string]string{"error": err.Error()})
			return
		}
		obs, err := o.Observe(r.Context(), c)
		if err != nil {
			respond(w, 409, map[string]string{"error": err.Error()})
			return
		}
		respond(w, 200, obs)
	})
}
