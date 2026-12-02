package modeleval

import (
	"encoding/json"
	"fmt"
)

type nativeCall struct{ id, name string }

func cloudRequest(p cloudProfile, messages []Message, tools []Tool, s Settings) (map[string]any, map[string]any, error) {
	if len(messages) < 2 || messages[0].Role != "system" || messages[0].Content != System {
		return nil, nil, fmt.Errorf("cloud inference requires unchanged suite system instructions")
	}
	input := []any{}
	pending := []nativeCall{}
	for _, m := range messages[1:] {
		switch m.Role {
		case "user":
			input = append(input, map[string]any{"role": "user", "content": m.Content})
		case "assistant":
			if len(m.ProviderOutput) == 0 {
				return nil, nil, fmt.Errorf("missing native assistant blocks; cannot invent tool IDs or reasoning")
			}
			var blocks []map[string]json.RawMessage
			if json.Unmarshal(m.ProviderOutput, &blocks) != nil {
				return nil, nil, fmt.Errorf("invalid native assistant history")
			}
			pending = nil
			for _, b := range blocks {
				var kind, name, id string
				_ = json.Unmarshal(b["type"], &kind)
				if kind == "function_call" || kind == "tool_use" {
					_ = json.Unmarshal(b["name"], &name)
					field := "call_id"
					if p.provider == "anthropic" {
						field = "id"
					}
					_ = json.Unmarshal(b[field], &id)
					if name == "" || id == "" {
						return nil, nil, fmt.Errorf("native tool identity missing")
					}
					pending = append(pending, nativeCall{id, name})
				}
			}
			if p.provider == "openai" {
				for _, b := range blocks {
					input = append(input, b)
				}
			} else {
				input = append(input, map[string]any{"role": "assistant", "content": json.RawMessage(m.ProviderOutput)})
			}
		case "tool":
			if len(pending) != 1 || pending[0].name != m.ToolName {
				return nil, nil, fmt.Errorf("tool result is not bound to a single native call")
			}
			if p.provider == "openai" {
				input = append(input, map[string]any{"type": "function_call_output", "call_id": pending[0].id, "output": m.Content})
			} else {
				input = append(input, map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": pending[0].id, "content": m.Content}}})
			}
			pending = nil
		default:
			return nil, nil, fmt.Errorf("unsupported transcript role")
		}
	}
	defs := []any{}
	for _, t := range tools {
		if p.provider == "openai" {
			defs = append(defs, map[string]any{"type": "function", "name": t.Function["name"], "description": t.Function["description"], "parameters": t.Function["parameters"], "strict": false})
		} else {
			defs = append(defs, map[string]any{"name": t.Function["name"], "description": t.Function["description"], "input_schema": t.Function["parameters"]})
		}
	}
	// Do not enforce one call, force a tool, constrain final JSON, add reminders,
	// silently repair arguments, or substitute seed/context/temperature settings.
	if p.provider == "openai" {
		count := map[string]any{"model": p.model, "instructions": System, "input": input, "tools": defs}
		body := map[string]any{"model": p.model, "instructions": System, "input": input, "tools": defs, "store": false, "service_tier": "default", "max_output_tokens": s.Predict, "include": []string{"reasoning.encrypted_content"}}
		return body, count, nil
	}
	count := map[string]any{"model": p.model, "system": System, "messages": input, "tools": defs}
	body := map[string]any{"model": p.model, "system": System, "messages": input, "tools": defs, "service_tier": "standard_only", "max_tokens": s.Predict}
	return body, count, nil
}

func decodeCloudResponse(p cloudProfile, data []byte, r *Response) error {
	r.Cloud.InputTokens = -1
	r.Cloud.OutputTokens = -1
	if p.provider == "openai" {
		var v struct {
			Model  string          `json:"model"`
			Status string          `json:"status"`
			Output json.RawMessage `json:"output"`
			Usage  *struct {
				Input  *int64 `json:"input_tokens"`
				Output *int64 `json:"output_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(data, &v) != nil {
			return fmt.Errorf("invalid Responses envelope")
		}
		r.Cloud.ReturnedModel = v.Model
		if v.Usage != nil {
			if v.Usage.Input != nil {
				r.Cloud.InputTokens = *v.Usage.Input
			}
			if v.Usage.Output != nil {
				r.Cloud.OutputTokens = *v.Usage.Output
				r.EvalCount = int(*v.Usage.Output)
			}
		}
		r.Message.ProviderOutput = v.Output
		var items []struct {
			Type      string `json:"type"`
			Role      string `json:"role"`
			Name      string `json:"name"`
			CallID    string `json:"call_id"`
			Arguments string `json:"arguments"`
			Content   []struct {
				Type    string `json:"type"`
				Text    string `json:"text"`
				Refusal string `json:"refusal"`
			} `json:"content"`
		}
		if json.Unmarshal(v.Output, &items) != nil {
			return fmt.Errorf("invalid Responses output")
		}
		for _, item := range items {
			switch item.Type {
			case "function_call":
				if item.CallID == "" || !json.Valid([]byte(item.Arguments)) {
					return fmt.Errorf("invalid native function call/arguments; no repair")
				}
				r.Message.ToolCalls = append(r.Message.ToolCalls, Call{Function: Function{Name: item.Name, Arguments: json.RawMessage(item.Arguments)}})
			case "message":
				if item.Role != "assistant" {
					return fmt.Errorf("unexpected native message role")
				}
				for _, text := range item.Content {
					switch text.Type {
					case "output_text":
						r.Message.Content += text.Text
					case "refusal":
						r.Message.Content += text.Refusal
					default:
						return fmt.Errorf("unsupported output content")
					}
				}
			case "reasoning": // Retain original opaque blocks for the next turn.
			default:
				return fmt.Errorf("unsupported or hosted tool output")
			}
		}
		if v.Status != "completed" {
			return fmt.Errorf("incomplete cloud output: %s", v.Status)
		}
	} else {
		var v struct {
			Model   string          `json:"model"`
			Role    string          `json:"role"`
			Stop    string          `json:"stop_reason"`
			Content json.RawMessage `json:"content"`
			Usage   *struct {
				Input      *int64 `json:"input_tokens"`
				Output     *int64 `json:"output_tokens"`
				CacheRead  int64  `json:"cache_read_input_tokens"`
				CacheWrite int64  `json:"cache_creation_input_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(data, &v) != nil {
			return fmt.Errorf("invalid Messages envelope")
		}
		r.Cloud.ReturnedModel = v.Model
		if v.Usage != nil {
			if v.Usage.Input != nil {
				if v.Usage.CacheRead >= 0 && v.Usage.CacheWrite >= 0 {
					r.Cloud.InputTokens = *v.Usage.Input + v.Usage.CacheRead + v.Usage.CacheWrite
				}
			}
			if v.Usage.Output != nil {
				r.Cloud.OutputTokens = *v.Usage.Output
				r.EvalCount = int(*v.Usage.Output)
			}
		}
		r.Message.ProviderOutput = v.Content
		var blocks []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		}
		if json.Unmarshal(v.Content, &blocks) != nil {
			return fmt.Errorf("invalid Messages content")
		}
		for _, b := range blocks {
			switch b.Type {
			case "text":
				r.Message.Content += b.Text
			case "tool_use":
				if b.ID == "" || !json.Valid(b.Input) {
					return fmt.Errorf("invalid native tool use; no repair")
				}
				r.Message.ToolCalls = append(r.Message.ToolCalls, Call{Function: Function{Name: b.Name, Arguments: b.Input}})
			case "thinking", "redacted_thinking": // Preserve signatures/opaque content unmodified.
			default:
				return fmt.Errorf("unsupported or hosted tool block")
			}
		}
		if v.Role != "assistant" || (v.Stop != "end_turn" && v.Stop != "tool_use") {
			return fmt.Errorf("incomplete cloud output: %s", v.Stop)
		}
	}
	r.Done = true
	r.DoneReason = "stop"
	return nil
}

func cloudReport(r Run) string {
	cloud := false
	for _, m := range r.Models {
		cloud = cloud || m.Provider != ""
	}
	if !cloud {
		return ""
	}
	var in, out, charge, httpMS int64
	for _, t := range r.Trials {
		for _, v := range t.Responses {
			if v.Cloud != nil {
				in += max(v.Cloud.InputTokens, 0)
				out += max(v.Cloud.OutputTokens, 0)
				charge += v.Cloud.BudgetChargeMicroUSD
				httpMS += v.Cloud.InferenceHTTPMS
			}
		}
	}
	return fmt.Sprintf("## Cloud transport and comparability\n\nExplicit API inference against the same scripted cases, tools and graders. No cluster access or model activation.\nSampling seed and temperature are not sent; case seeds/order remain identical. Reasoning uses provider defaults. The provider token counter enforces the shared input-plus-output context bound. API metadata hashes are not weight digests. Native blocks/tool IDs, exact final text and original response bytes remain private. No provider strict output schema or tool sequencing constraint is enabled.\n\nObserved tokens: input %d, output %d. Generation HTTP wall time: %dms. Conservative token budget charge: %.6f USD at the reviewed upper-bound rates, not a billing receipt. Failed/ambiguous calls retain their entire pre-dispatch reservation in the shared cloud-api-budget.json. Task p50/p95 includes token-count preflight and network time; historical local task times include local runtime/load. These are operational timings, not an isolated model-speed comparison.\n\n", in, out, httpMS, float64(charge)/1e6)
}
