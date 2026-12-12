// Package labcompat serves the OK-236 lab's executor wire formats on top of the
// unified engine (productization Step 9, D10). The agents' /mcp tools, the
// diagnostic endpoint and the operator's admin API keep their shapes; the
// authority behind them is the engine and its ledger. The old ledger JSON is a
// read-only projection of the store and never an input to a decision.
package labcompat

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Old wire names (research/kagent-hitl-hotl-lab/executor at ok236-prod/step-08).
const (
	labNamespace   = "kagent-lab"
	restoreAction  = "restore_deployment_rollout"
	imageAction    = "set_deployment_image"
	scaleAction    = "set_deployment_replicas"
	ingressAction  = "set_ingress_backend"
	maxLabReplicas = 10
)

var (
	resourceName        = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)
	rolloutImagePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/@-]{0,255}$`)
	revisionPattern     = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
)

// Change is the old executor's change shape (core.go).
type Change struct {
	Parameter string `json:"parameter,omitempty"`
	Action    string `json:"action"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Backend   string `json:"backend,omitempty"`
	Replicas  *int   `json:"replicas,omitempty"`
}

// Snapshot is the old before-state shape.
type Snapshot struct {
	WritePath  string `json:"write_path,omitempty"`
	WriteValue any    `json:"write_value,omitempty"`
	UID        string `json:"uid"`
	Version    string `json:"resource_version"`
	Generation int64  `json:"generation"`
	Value      any    `json:"value"`
	SpecDigest string `json:"spec_digest"`
}

// Proposal is the old proposal shape, projected from the store.
type Proposal struct {
	ID      string           `json:"id"`
	Client  string           `json:"client"`
	Cluster string           `json:"cluster_uid"`
	Risk    string           `json:"risk"`
	Change  Change           `json:"change"`
	Before  Snapshot         `json:"before"`
	Patch   []map[string]any `json:"patch"`
	Digest  string           `json:"digest"`
	Created time.Time        `json:"created_at"`
	Expires time.Time        `json:"expires_at"`
	Status  string           `json:"status"`
	Reason  string           `json:"reason,omitempty"`
}

// Grant is the old one-time approval shape, projected from an authorization.
type Grant struct {
	ID       string    `json:"id"`
	Proposal string    `json:"proposal_id"`
	Digest   string    `json:"digest"`
	Issuer   string    `json:"issuer_key_id"`
	Mode     string    `json:"mode"`
	Issued   time.Time `json:"issued_at"`
	Expires  time.Time `json:"expires_at"`
	Revoked  bool      `json:"revoked"`
	Consumed bool      `json:"consumed"`
}

// Event is the old event shape.
type Event struct {
	At       time.Time `json:"at"`
	Kind     string    `json:"kind"`
	Proposal string    `json:"proposal_id,omitempty"`
	Grant    string    `json:"approval_id,omitempty"`
	Digest   string    `json:"digest,omitempty"`
	Identity string    `json:"identity"`
	Result   string    `json:"result,omitempty"`
}

// Verification is new: the witness attestations of a proposal's operation.
type Verification struct {
	AttestationID string    `json:"attestation_id"`
	Purpose       string    `json:"purpose"`
	Witness       string    `json:"witness_identity"`
	KeyID         string    `json:"key_id"`
	ObservedAt    time.Time `json:"observed_at"`
	PayloadDigest string    `json:"payload_digest"`
	Verdict       string    `json:"verdict"`
}

// Ledger is the old /state document (schema ok236.authorization/v1) plus the
// engine's verification evidence.
type Ledger struct {
	Schema              string                    `json:"schema"`
	Cluster             string                    `json:"cluster_uid"`
	Proposals           map[string]*Proposal      `json:"proposals"`
	Grants              map[string]*Grant         `json:"grants"`
	Events              []Event                   `json:"events"`
	Engine              string                    `json:"engine"`
	Verifications       map[string][]Verification `json:"verifications"`
	ReconciliationCases []ReconciliationCase      `json:"reconciliation_cases,omitempty"`
}

// ToolChange is the flat MCP argument shape (wire.go).
type ToolChange struct {
	Action    string `json:"action"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Value     string `json:"value"`
}

// ExecuteArguments are execute_change's arguments.
type ExecuteArguments struct {
	ID     string `json:"proposal_id"`
	Digest string `json:"digest"`
	ToolChange
}

func (v ToolChange) change() (Change, error) {
	c := Change{Action: v.Action, Namespace: v.Namespace, Name: v.Name}
	switch v.Action {
	case ingressAction:
		c.Backend = v.Value
	case scaleAction:
		n, err := strconv.Atoi(v.Value)
		if err != nil || n < 1 || n > maxLabReplicas || strconv.Itoa(n) != v.Value {
			return c, fmt.Errorf("SCOPE_DENIED: scale value must be a replica count from 1 to 10")
		}
		c.Replicas = &n
	case restoreAction, imageAction:
		c.Parameter = v.Value
	default:
		return c, fmt.Errorf("UNSUPPORTED_ACTION")
	}
	return c, nil
}

// validateChange keeps the old argument checks and error strings. It is not
// the authority: the engine evaluates the policy afterwards.
func validateChange(c Change) error {
	if c.Namespace != labNamespace {
		return fmt.Errorf("SCOPE_DENIED: namespace")
	}
	switch c.Action {
	case ingressAction:
		if !IngressTarget(c.Name) || (c.Backend != "healthy" && c.Backend != "healthy-alt") || c.Replicas != nil || c.Parameter != "" {
			return fmt.Errorf("SCOPE_DENIED: ingress action")
		}
	case scaleAction:
		if !resourceName.MatchString(c.Name) || c.Replicas == nil || *c.Replicas < 1 || *c.Replicas > maxLabReplicas || c.Backend != "" || c.Parameter != "" {
			return fmt.Errorf("SCOPE_DENIED: scale action")
		}
	case imageAction, restoreAction:
		container, image, _ := strings.Cut(c.Parameter, "=")
		if !resourceName.MatchString(c.Name) || c.Backend != "" || c.Replicas != nil ||
			(c.Action == imageAction && (!resourceName.MatchString(container) || !rolloutImagePattern.MatchString(image))) ||
			(c.Action == restoreAction && !revisionPattern.MatchString(c.Parameter)) {
			return fmt.Errorf("SCOPE_DENIED: deployment rollout action")
		}
	default:
		return fmt.Errorf("UNSUPPORTED_ACTION")
	}
	return nil
}

// IngressTarget is the lab allowlist shared by the review and observation
// surfaces. The engine and the writer's resourceNames rules enforce it.
func IngressTarget(name string) bool {
	return name == "lab-ingress" || name == "lab-canary-ingress"
}

func sameChange(a, b Change) bool {
	if a.Parameter != b.Parameter || a.Action != b.Action || a.Namespace != b.Namespace || a.Name != b.Name || a.Backend != b.Backend {
		return false
	}
	if a.Replicas == nil || b.Replicas == nil {
		return a.Replicas == nil && b.Replicas == nil
	}
	return *a.Replicas == *b.Replicas
}

func proposalView(p *Proposal) any {
	if p.Status != "PENDING" {
		hint := "This proposal is terminal and cannot be approved or executed again. Report its recorded state; never request another approval for it."
		if p.Status == "REJECTED" {
			hint = "FINAL HUMAN REJECTION. Quote the recorded reason and stop. Do not request approval, ask to continue, recreate this proposal, or call execute_change again."
		}
		return struct {
			*Proposal
			Terminal bool   `json:"terminal"`
			NextStep string `json:"next_step"`
		}{p, true, hint}
	}
	value := p.Change.Backend
	if p.Change.Parameter != "" {
		value = p.Change.Parameter
	}
	if p.Change.Action == scaleAction {
		value = fmt.Sprint(*p.Change.Replicas)
	}
	return struct {
		*Proposal
		Arguments ExecuteArguments `json:"execute_arguments"`
	}{p, ExecuteArguments{p.ID, p.Digest, ToolChange{p.Change.Action, p.Change.Namespace, p.Change.Name, value}}}
}

// proposalStatusView is get_proposal's answer (reporting.go), with a line for
// the engine's witness-verified states.
func proposalStatusView(p *Proposal, approvalCommand string) any {
	final := "Proposal status: " + p.Status + "."
	if p.Reason != "" {
		final += " Reason: " + strconv.Quote(p.Reason) + "."
	}
	switch p.Status {
	case "REJECTED":
		final += " No execution is authorized for this rejected proposal. Stop; do not retry or request approval for it."
	case "APPLIED_NOT_VERIFIED":
		final += " The one-time approval was consumed and the API acknowledged the change. Independent verification is still required: run make observe and make verify-evidence."
	case "PENDING":
		final += " No completed mutation is established by this status."
		if approvalCommand != "" {
			final += " To record one-time approval for this exact proposal, run in the lab directory:\n" + approvalCommand
		}
	case "VERIFIED":
		final += " The separate witness observed the intended state and signed its observation. Do not retry this proposal."
	default:
		final += " Do not claim independent verification or retry this proposal."
	}
	return struct {
		FinalReport string `json:"final_report"`
		ID          string `json:"id"`
		Status      string `json:"status"`
		Reason      string `json:"reason,omitempty"`
		Terminal    bool   `json:"terminal"`
		Change      Change `json:"change"`
		Digest      string `json:"digest"`
	}{final, p.ID, p.Status, p.Reason, p.Status != "PENDING", p.Change, p.Digest}
}

// ToolDefinitions keep the existing HITL request and response shapes.
func ToolDefinitions() []any { return append(flatToolDefinitions(), InspectDeploymentTool()) }

// InspectDeploymentTool is the read-only diagnostic tool.
func InspectDeploymentTool() any {
	return map[string]any{"name": "inspect_deployment", "description": "Read deployment state, owned rollout revisions, warning events, declared resources and bounded log indicators in kagent-lab. Does not grant authority.",
		"inputSchema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"name"},
			"properties": map[string]any{"name": map[string]string{"type": "string"}}}}
}

func flatToolDefinitions() []any {
	fields := func() map[string]any {
		return map[string]any{
			"action":    map[string]any{"type": "string", "enum": []string{ingressAction, scaleAction, restoreAction, imageAction}},
			"namespace": map[string]any{"type": "string", "description": "Exactly kagent-lab"},
			"name":      map[string]any{"type": "string", "description": "lab-ingress or lab-canary-ingress for backend changes; selected Deployment for Deployment changes"},
			"value":     map[string]any{"type": "string", "description": "Desired replicas 1–10, Ingress backend name, container=image for set_deployment_image, or observed revision number for restore_deployment_rollout."},
		}
	}
	proposal := fields()
	execution := fields()
	execution["proposal_id"] = map[string]string{"type": "string"}
	execution["digest"] = map[string]string{"type": "string"}
	return []any{
		map[string]any{"name": "propose_change", "description": "Read actual state and prepare an exact HITL proposal. No approval is required to propose. Use action, namespace, name, value only; never backend or replicas fields. This grants no authority and performs no mutation.", "inputSchema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"action", "namespace", "name", "value"}, "properties": proposal}},
		map[string]any{"name": "execute_change", "description": "Copy all six scalar fields from the proposal's execute_arguments exactly. Display the change, target, value, digest and patch for review. Pauses in the native UI. Also requires an independently recorded unexpired one-time CLI approval. Never retry a rejected request.", "inputSchema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"proposal_id", "digest", "action", "namespace", "name", "value"}, "properties": execution}},
		map[string]any{"name": "get_proposal", "description": "Read exact scope, final authority state and human rejection reason. After a native UI rejection, call this once to read the final decision, then acknowledge it and stop without requesting another approval.", "inputSchema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"proposal_id"}, "properties": map[string]any{"proposal_id": map[string]string{"type": "string"}}}},
	}
}
