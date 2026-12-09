// Package engine is the unified authorization engine (spec/engine.md): one
// engine for one-time (HITL) authorizations and standing (HOTL) mandates, with
// compile-time action plugins and the execution sequence of spec/engine.md §5.
//
// The engine holds no Kubernetes client. It reads live state through
// LiveReader (read identity), writes through Writer (write identity) and gets
// verification evidence from a Witness (separate identity, signed). Step 7
// implements them with client-go; tests use an in-memory cluster.
package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

// Object is an unstructured Kubernetes object as decoded from JSON.
type Object = map[string]any

// ObjectRef names one object, or (Name empty) the objects matching Selector.
type ObjectRef struct {
	Kind      string            `json:"kind"`
	Namespace string            `json:"namespace"`
	Name      string            `json:"name,omitempty"`
	Selector  map[string]string `json:"selector,omitempty"`
}

// ErrNotFound is returned by LiveReader.Get for a missing object.
var ErrNotFound = errors.New("engine: object not found")

// LiveReader reads live state with the read identity. It never mutates.
type LiveReader interface {
	Get(ctx context.Context, kind, namespace, name string) (Object, error)
	// List returns the objects of kind in namespace whose labels include selector
	// (all objects for an empty selector).
	List(ctx context.Context, kind, namespace string, selector map[string]string) ([]Object, error)
}

// PatchOp is one RFC 6902 operation.
type PatchOp struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value"`
}

// APICall is the exact, single Kubernetes API request of an operation. It is
// stored canonically as the proposal's request and covered by its digest.
type APICall struct {
	Verb      string    `json:"verb"` // patch | evict
	Kind      string    `json:"kind"` // Deployment | Ingress | Pod
	Namespace string    `json:"namespace"`
	Name      string    `json:"name"`
	Patch     []PatchOp `json:"patch,omitempty"` // verb patch: application/json-patch+json
	UID       string    `json:"uid,omitempty"`   // verb evict: deleteOptions.preconditions
	Version   string    `json:"resourceVersion,omitempty"`
}

// Writer sends exactly one API request with the write identity.
//
// Its error tells the engine what happened (spec/engine.md §6): nil for 2xx,
// *APIError for an HTTP answer, *NotSentError when the request definitely never
// left (dial failure). Anything else means the request may have been applied.
type Writer interface {
	Do(ctx context.Context, call APICall) error
}

// APIError is an HTTP status the API server answered with.
type APIError struct {
	Code    int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("Kubernetes API status %d: %s", e.Code, e.Message)
}

// NotSentError wraps a failure that happened before any byte was sent.
type NotSentError struct{ Err error }

func (e *NotSentError) Error() string { return "not sent: " + e.Err.Error() }
func (e *NotSentError) Unwrap() error { return e.Err }

// Classify maps a Writer error to an operation status (spec/engine.md §6).
// Anything it cannot prove harmless is UNKNOWN: fail closed.
func Classify(err error) store.Status {
	if err == nil {
		return store.StatusAppliedUnverified
	}
	var notSent *NotSentError
	if errors.As(err, &notSent) {
		return store.StatusNotSubmitted
	}
	var api *APIError
	if errors.As(err, &api) && api.Code >= 400 && api.Code < 500 {
		return store.StatusRefused
	}
	return store.StatusUnknown
}

// Request is what a caller asks for. Untrusted input (an agent's intent) enters
// only here, and only through the plugin's strict parameter decoding.
type Request struct {
	Action     policy.Action
	Namespace  string
	Name       string
	Parameters string // JSON object; decoded strictly by the plugin
	Origin     string // human | agent | detector
	Proposer   store.Principal
	IntentRef  string
	MandateID  string // detector proposals only
}

// Plan is the content a plugin derives from live state. The engine stores
// Parameters, Before, Expected and Call as canonical JSON, and they are covered
// by the proposal digest.
type Plan struct {
	Target     store.Target
	Parameters any     // the decoded, normalized parameters
	Before     any     // the pinned live facts the change depends on
	Expected   any     // what verification must observe
	Call       APICall // the exact request
	Review     Object  // plugin part of the review artifact
}

// Env is what a plugin may use: live state through the read identity, the
// active policy and matched rule, the engine clock, the operation's transition
// ID, and the mandate when the request runs under one.
type Env struct {
	Live         LiveReader
	Policy       *policy.Policy
	Rule         *policy.Rule
	Now          time.Time
	TransitionID string
	Mandate      *store.Mandate
}

// Plugin is a compile-time action plugin (spec/engine.md §4). There is no
// generic patch plugin, no runtime loading, and no parameter naming a JSON path.
//
// Revalidation is not a plugin method here: the engine re-runs Plan against
// fresh live state and requires the identical Before and request, which is
// stricter than any per-plugin comparison. Tier floors and rule parameter
// checks live in internal/policy (loader rules P1–P10).
type Plugin interface {
	Action() policy.Action
	Kind() string // the target's kind
	HOTLCapable() bool

	// Plan reads live state and returns the change, or a refusal. Under a
	// mandate (env.Mandate set) it must also hold the mandate's pins.
	Plan(ctx context.Context, env Env, target store.Target, params string) (Plan, error)

	// Pins returns what a mandate on target binds (canonical JSON), refusing
	// when the target is not in a state a mandate may be granted for.
	Pins(ctx context.Context, env Env, target store.Target) (string, error)

	// Detect decides deterministically whether the mandate's repair is needed
	// now; it returns the parameters for Plan, or "" when nothing is to do.
	Detect(ctx context.Context, env Env, m store.Mandate) (string, error)

	// Observe names what the witness observes for verification.
	Observe(plan Plan) []ObjectRef

	// Satisfied decides VERIFIED from the witnessed objects: observed[i] holds
	// the objects found for Observe(plan)[i] (none when a named object is gone).
	Satisfied(plan Plan, transitionID string, observed [][]Object) bool

	// Suggest classifies witnessed objects (same shape as for Satisfied) for
	// the reconciliation of an UNKNOWN or UNVERIFIED operation.
	Suggest(plan Plan, transitionID string, observed [][]Object) Comparison
}

// Refusal is a request the engine refused. Nothing was consumed or submitted.
type Refusal struct {
	Code   string
	Detail string
}

func (r *Refusal) Error() string { return "engine: " + r.Code + ": " + r.Detail }

func refuse(code, format string, args ...any) error {
	return &Refusal{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// Code returns the refusal code of err: an engine, policy or store refusal, or "".
func Code(err error) string {
	var r *Refusal
	if errors.As(err, &r) {
		return r.Code
	}
	return store.RefusalCode(err)
}

// asRefusal turns a plugin's "CODE: detail" error into a Refusal.
func asRefusal(err error) error {
	if err == nil || Code(err) != "" {
		return err
	}
	code, detail, ok := strings.Cut(err.Error(), ": ")
	if !ok || code != strings.ToUpper(code) || strings.ContainsAny(code, " ") {
		return &Refusal{Code: "REFUSED", Detail: err.Error()}
	}
	return &Refusal{Code: code, Detail: detail}
}

// Engine refusal codes (plugins add their own, such as AUTOSCALER_OWNS_TARGET).
const (
	CodeNoPlugin        = "PLUGIN_UNAVAILABLE"
	CodeTargetMissing   = "TARGET_NOT_FOUND"
	CodeStateChanged    = "STATE_CHANGED"
	CodeEngineFailed    = "ENGINE_FAILED"
	CodeBadParameters   = "BAD_PARAMETERS"
	CodeNoChange        = "NO_CHANGE"
	CodeWitness         = "WITNESS_REJECTED"
	CodeNotVerifiable   = "NOT_VERIFIABLE"
	CodeProposalExpired = store.CodeProposalExpired
)
