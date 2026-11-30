package main

import "fmt"

// Flat scalar fields retain their schema through kagent 0.9.12's Ollama adapter.
// Wire compatibility changes representation, never the internal action policy.
type ToolChange struct {
	Action    string `json:"action"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Value     string `json:"value"`
}

type ExecuteArguments struct {
	ID     string `json:"proposal_id"`
	Digest string `json:"digest"`
	ToolChange
}

func (v ToolChange) change() (Change, error) {
	c := Change{Action: v.Action, Namespace: v.Namespace, Name: v.Name}
	switch v.Action {
	case "set_ingress_backend":
		c.Backend = v.Value
	case "set_deployment_replicas":
		if v.Value != "1" && v.Value != "2" {
			return c, fmt.Errorf("SCOPE_DENIED: scale value must be string 1 or 2")
		}
		n := 1
		if v.Value == "2" {
			n = 2
		}
		c.Replicas = &n
	default:
		return c, fmt.Errorf("UNSUPPORTED_ACTION")
	}
	return c, nil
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
	if p.Change.Action == "set_deployment_replicas" {
		value = fmt.Sprint(*p.Change.Replicas)
	}
	return struct {
		*Proposal
		Arguments ExecuteArguments `json:"execute_arguments"`
	}{p, ExecuteArguments{p.ID, p.Digest, ToolChange{p.Change.Action, p.Change.Namespace, p.Change.Name, value}}}
}

func flatToolDefinitions() []any {
	fields := func() map[string]any {
		return map[string]any{
			"action":    map[string]any{"type": "string", "enum": []string{"set_ingress_backend", "set_deployment_replicas"}},
			"namespace": map[string]any{"type": "string", "description": "Exactly kagent-lab"},
			"name":      map[string]any{"type": "string", "description": "lab-ingress for backend changes; healthy for replica changes"},
			"value":     map[string]any{"type": "string", "enum": []string{"healthy", "healthy-alt", "1", "2"}, "description": "Backend name for Ingress, or replica count as string 1 or 2 for Deployment"},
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
