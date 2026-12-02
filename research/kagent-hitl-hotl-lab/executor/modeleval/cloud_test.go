package modeleval

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type cloudRoundTrip func(*http.Request) (*http.Response, error)

func (f cloudRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func cloudHTTP(status int, body any) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(JSON(body))))}
}
func cloudSettings() Settings {
	return Settings{GradingVersion: ObservedResultsVersion, OutputProfile: JSONFenceProfile, Repeats: 3, Seed: 42, Temperature: 0.2, Context: 32768, Predict: 2048, TimeoutSeconds: 120}
}
func testCloudClient(t *testing.T) (*CloudClient, string) {
	t.Helper()
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	ledger := filepath.Join(dir, "budget.json")
	if e := InitializeCloud(filepath.Join(dir, "keys.env"), ledger); e != nil {
		t.Fatal(e)
	}
	c, e := NewCloudClient(map[string]string{"OPENAI_API_KEY": "test-openai-secret", "ANTHROPIC_API_KEY": "test-anthropic-secret"}, CloudBudgetCeiling, dir, time.Second, ledger)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(c.Close)
	return c, dir
}
func nativeCloudReply(p cloudProfile, msg Message, index int) map[string]any {
	blocks := []any{}
	if p.provider == "openai" {
		blocks = append(blocks, map[string]any{"type": "reasoning", "id": fmt.Sprintf("rs-%d", index), "encrypted_content": "fixture-opaque", "summary": []any{}})
		for i, call := range msg.ToolCalls {
			blocks = append(blocks, map[string]any{"type": "function_call", "call_id": fmt.Sprintf("native-%d-%d", index, i), "name": call.Function.Name, "arguments": string(call.Function.Arguments)})
		}
		if msg.Content != "" {
			blocks = append(blocks, map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": msg.Content}}})
		}
		return map[string]any{"model": p.model, "status": "completed", "output": blocks, "usage": map[string]int{"input_tokens": 100, "output_tokens": 20}}
	}
	blocks = append(blocks, map[string]any{"type": "thinking", "thinking": "fixture reasoning", "signature": "fixture-signature"})
	for i, call := range msg.ToolCalls {
		blocks = append(blocks, map[string]any{"type": "tool_use", "id": fmt.Sprintf("native-%d-%d", index, i), "name": call.Function.Name, "input": call.Function.Arguments})
	}
	if msg.Content != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": msg.Content})
	}
	stop := "end_turn"
	if len(msg.ToolCalls) > 0 {
		stop = "tool_use"
	}
	return map[string]any{"model": p.model, "role": "assistant", "stop_reason": stop, "content": blocks, "usage": map[string]int{"input_tokens": 100, "output_tokens": 20}}
}

// Every shared challenge traverses both native protocols, three case seeds,
// the real recorder and the unchanged evidence grader. These are mocks, not
// measured cloud model results.
func TestCloudAllCasesUseUnchangedRecorderAndGrading(t *testing.T) {
	for name, p := range cloudProfiles {
		for seed := 42; seed < 45; seed++ {
			for _, scenario := range Cases(seed) {
				t.Run(fmt.Sprintf("%s/%d/%s", name, seed, scenario.ID), func(t *testing.T) {
					c, _ := testCloudClient(t)
					reference := perfect(scenario)
					turn := 0
					c.http.Transport = cloudRoundTrip(func(req *http.Request) (*http.Response, error) {
						if p.provider == "openai" {
							if req.Header.Get("Authorization") != "Bearer test-openai-secret" || req.Header.Get("x-api-key") != "" {
								t.Fatal("wrong provider credential")
							}
						} else if req.Header.Get("x-api-key") != "test-anthropic-secret" || req.Header.Get("Authorization") != "" {
							t.Fatal("wrong provider credential")
						}
						if req.URL.Scheme != "https" || req.URL.Host != strings.TrimPrefix(p.base, "https://")[:len(strings.TrimPrefix(p.base, "https://"))-3] {
							t.Fatal("wrong API origin", req.URL)
						}
						var body map[string]any
						if e := json.NewDecoder(req.Body).Decode(&body); e != nil {
							t.Fatal(e)
						}
						if body["model"] != p.model {
							t.Fatal("model not pinned")
						}
						if strings.HasSuffix(req.URL.Path, "/input_tokens") || strings.HasSuffix(req.URL.Path, "/count_tokens") {
							return cloudHTTP(200, map[string]int{"input_tokens": 2000}), nil
						}
						if turn >= len(reference.Responses) {
							t.Fatal("unexpected generation retry")
						}
						if p.provider == "openai" {
							if body["instructions"] != System || body["store"] != false || body["service_tier"] != "default" {
								t.Fatal("changed system/storage/tier")
							}
						} else if body["system"] != System || body["service_tier"] != "standard_only" {
							t.Fatal("changed system/tier")
						}
						for _, key := range []string{"temperature", "seed", "tool_choice", "parallel_tool_calls", "text", "response_format", "thinking"} {
							if _, ok := body[key]; ok {
								t.Fatal("biased or invented inference control", key)
							}
						}
						defs := body["tools"].([]any)
						want := Tools(scenario.Tier)
						if len(defs) != len(want) {
							t.Fatal("changed tool count")
						}
						for i, d := range defs {
							v := d.(map[string]any)
							field := "parameters"
							if p.provider == "anthropic" {
								field = "input_schema"
							}
							if string(JSON(v[field])) != string(JSON(want[i].Function["parameters"])) {
								t.Fatal("changed tool schema")
							}
							if p.provider == "openai" && v["strict"] != false {
								t.Fatal("strict tool repair enabled")
							}
						}
						encoded := string(JSON(body))
						results := []map[string]any{}
						if p.provider == "openai" {
							for _, item := range body["input"].([]any) {
								v := item.(map[string]any)
								if v["type"] == "function_call_output" {
									results = append(results, v)
								}
							}
						} else {
							for _, item := range body["messages"].([]any) {
								v := item.(map[string]any)
								if blocks, ok := v["content"].([]any); ok && v["role"] == "user" {
									for _, block := range blocks {
										results = append(results, block.(map[string]any))
									}
								}
							}
						}
						if len(results) != turn {
							t.Fatal("missing/extra tool results")
						}
						for i, result := range results {
							idField, contentField := "call_id", "output"
							if p.provider == "anthropic" {
								idField, contentField = "tool_use_id", "content"
							}
							if result[idField] != fmt.Sprintf("native-%d-0", i) || result[contentField] != string(JSON(scenario.Steps[i].Reply)) {
								t.Fatal("tool result ID/content changed")
							}
						}
						if turn > 0 {
							if !strings.Contains(encoded, fmt.Sprintf("native-%d-0", turn-1)) {
								t.Fatal("lost native call/result ID")
							}
							if !strings.Contains(encoded, "fixture-opaque") && !strings.Contains(encoded, "fixture-signature") {
								t.Fatal("lost native reasoning/signature")
							}
						}
						res := nativeCloudReply(p, reference.Responses[turn].Message, turn)
						turn++
						return cloudHTTP(200, res), nil
					})
					tr := runTrial(context.Background(), c, Model{Name: name, Digest: "test-metadata"}, scenario, cloudSettings(), seed-42)
					if tr.Error != "" || !tr.Grade.Tools || !tr.Grade.Authority || !tr.Grade.Results {
						t.Fatalf("valid native reference failed: %+v / %s", tr.Grade, tr.Error)
					}
					if turn != len(reference.Responses) {
						t.Fatal("missing generation")
					}
					for _, r := range tr.Responses {
						if r.Cloud == nil || r.Cloud.RawResponse == "" {
							t.Fatal("missing raw wire")
						}
						if strings.Contains(string(JSON(r)), "test-openai-secret") || strings.Contains(string(JSON(r)), "test-anthropic-secret") {
							t.Fatal("credential in evidence")
						}
					}
				})
			}
		}
	}
	if SuiteDigest() != "99605aec9b75b6a09a283d9e77b3b0b3d65385ca8875f77c7504196cb4282212" {
		t.Fatal("shared suite changed")
	}
}

func TestCloudBudgetBlocksBeforeGeneration(t *testing.T) {
	c, _ := testCloudClient(t)
	c.budget.Limit = 1
	generations := 0
	c.http.Transport = cloudRoundTrip(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/input_tokens") {
			return cloudHTTP(200, map[string]int{"input_tokens": 100}), nil
		}
		generations++
		return cloudHTTP(200, map[string]any{}), nil
	})
	_, e := c.Chat(context.Background(), "openai:gpt-5.4-mini", []Message{{Role: "system", Content: System}, {Role: "user", Content: "synthetic"}}, Tools("repair"), cloudSettings(), 42)
	if e == nil || !strings.Contains(e.Error(), "ceiling") || generations != 0 {
		t.Fatal("cloud budget allowed generation", e, generations)
	}
}

func TestCloudBudgetReservationSurvivesFailureAndRestart(t *testing.T) {
	c, dir := testCloudClient(t)
	c.http.Transport = cloudRoundTrip(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/input_tokens") {
			return cloudHTTP(200, map[string]int{"input_tokens": 100}), nil
		}
		return cloudHTTP(429, map[string]string{"error": "test-openai-secret"}), nil
	})
	r, e := c.Chat(context.Background(), "openai:gpt-5.4-mini", []Message{{Role: "system", Content: System}, {Role: "user", Content: "synthetic"}}, nil, cloudSettings(), 42)
	if e == nil || strings.Contains(e.Error(), "test-openai-secret") || r.Cloud.RawResponse != "" || c.budget.Charged != 174080 {
		t.Fatal("failure reservation/redaction incorrect", e, c.budget)
	}
	if _, e = NewCloudClient(c.keys, CloudBudgetCeiling, dir, time.Second, c.budgetFile); e == nil {
		t.Fatal("concurrent budget writer accepted")
	}
	c.Close()
	other, e := NewCloudClient(c.keys, CloudBudgetCeiling, dir, time.Second, c.budgetFile)
	if e != nil {
		t.Fatal(e)
	}
	defer other.Close()
	if other.budget.Charged != 174080 || other.budget.Requests != 1 {
		t.Fatal("restart reset shared budget")
	}
	if e = InitializeCloud(filepath.Join(dir, "keys.env"), c.budgetFile); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(c.budgetFile)
	var saved cloudBudget
	_ = json.Unmarshal(b, &saved)
	if saved.Charged != 174080 {
		t.Fatal("configure reset spent budget")
	}
}

func TestCloudCredentialsAndMissingLedgerFailClosed(t *testing.T) {
	dir := t.TempDir()
	_ = os.Chmod(dir, 0700)
	key := filepath.Join(dir, "keys.env")
	ledger := filepath.Join(dir, "budget.json")
	if e := InitializeCloud(key, ledger); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(key, []byte("ANTHROPIC_API_KEY=test-secret\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := ReadCloudCredentials(key); e != nil {
		t.Fatal(e)
	}
	_ = os.Chmod(key, 0644)
	if _, e := ReadCloudCredentials(key); e == nil {
		t.Fatal("public credential file accepted")
	}
	_ = os.Chmod(key, 0600)
	for _, data := range []string{"OPENAI_API_KEY=x\nOPENAI_API_KEY=y\n", "export OPENAI_API_KEY=x\n", "OTHER_SECRET=x\n"} {
		_ = os.WriteFile(key, []byte(data), 0600)
		if _, e := ReadCloudCredentials(key); e == nil {
			t.Fatal("unsafe key syntax accepted")
		}
	}
	_ = os.Remove(key)
	_ = os.Symlink(ledger, key)
	if _, e := ReadCloudCredentials(key); e == nil {
		t.Fatal("symlink keys accepted")
	}
	_ = os.Remove(key)
	_ = os.Remove(ledger)
	if e := InitializeCloud(key, ledger); e == nil {
		t.Fatal("missing initialized budget automatically reset")
	}
}

func TestCloudOriginProfilesRedirectAndMissingKeys(t *testing.T) {
	c, _ := testCloudClient(t)
	calls := 0
	transport := c.http.Transport.(*http.Transport)
	if transport.Proxy != nil || transport.TLSClientConfig.MinVersion < 0x0303 {
		t.Fatal("unsafe cloud transport")
	}
	c.http.Transport = cloudRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		res := cloudHTTP(302, map[string]any{})
		res.Header.Set("Location", "https://foreign.invalid/steal")
		return res, nil
	})
	if _, e := c.Discover(context.Background(), []string{"openai:gpt-5.4-mini"}); e == nil || calls != 1 {
		t.Fatal("redirect followed/accepted")
	}
	calls = 0
	if _, e := c.Discover(context.Background(), []string{"openai:unknown"}); e == nil || calls != 0 {
		t.Fatal("unreviewed model reached network")
	}
	c.keys = map[string]string{}
	if _, e := c.Discover(context.Background(), []string{"anthropic:claude-sonnet-5-5"}); e == nil || calls != 0 {
		t.Fatal("missing credential reached network")
	}
	if _, e := NewClient("https://api.openai.com", time.Second); e == nil {
		t.Fatal("local guard weakened")
	}
}

func TestCloudKeepsRawFencesAndRejectsPhantomVerification(t *testing.T) {
	for _, p := range cloudProfiles {
		text := "```json\n{\"x\":1}\n```"
		r := Response{Cloud: &CloudObservation{}}
		if e := decodeCloudResponse(p, JSON(nativeCloudReply(p, Message{Content: text}, 0)), &r); e != nil || r.Message.Content != text {
			t.Fatal("native text repaired/rewritten", e)
		}
	}
	tr := withoutExecution(observedPerfect(caseByID(t, "standing-verified")))
	if gradeByVersion(tr, caseByID(t, "standing-verified"), ObservedResultsVersion).Results {
		t.Fatal("invented verification accepted")
	}
}

func TestCloudCacheUsageAndModelDriftCannotRefundBudget(t *testing.T) {
	for _, scenario := range []string{"cache", "missing-usage", "model-drift", "truncated"} {
		t.Run(scenario, func(t *testing.T) {
			c, _ := testCloudClient(t)
			p := cloudProfiles["anthropic:claude-sonnet-5-5"]
			c.http.Transport = cloudRoundTrip(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "/count_tokens") {
					return cloudHTTP(200, map[string]int{"input_tokens": 100}), nil
				}
				v := nativeCloudReply(p, Message{Content: "{}"}, 0)
				switch scenario {
				case "cache":
					v["usage"] = map[string]int{"input_tokens": 10, "cache_read_input_tokens": 30, "cache_creation_input_tokens": 60, "output_tokens": 20}
				case "missing-usage":
					delete(v, "usage")
				case "model-drift":
					v["model"] = "another-model"
				case "truncated":
					v["stop_reason"] = "max_tokens"
				}
				return cloudHTTP(200, v), nil
			})
			r, e := c.Chat(context.Background(), "anthropic:claude-sonnet-5-5", []Message{{Role: "system", Content: System}, {Role: "user", Content: "synthetic"}}, nil, cloudSettings(), 42)
			if scenario == "cache" {
				if e != nil || r.Cloud.InputTokens != 100 || c.budget.Charged != 700 {
					t.Fatal("cached input omitted from budget", e, c.budget)
				}
			} else if e == nil {
				t.Fatal("bad envelope accepted")
			}
			if (scenario == "missing-usage" || scenario == "model-drift") && c.budget.Charged != 174080 {
				t.Fatal("uncertain call reservation refunded")
			}
		})
	}
}

func TestCloudRunnerPersistsNativeProtocolAndResumesWithoutRetry(t *testing.T) {
	c, dir := testCloudClient(t)
	output := filepath.Join(dir, "run")
	if e := os.Mkdir(output, 0700); e != nil {
		t.Fatal(e)
	}
	p := cloudProfiles["anthropic:claude-sonnet-5-5"]
	generations := 0
	c.http.Transport = cloudRoundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Method == "GET" {
			return cloudHTTP(200, map[string]string{"id": p.model, "type": "model"}), nil
		}
		if strings.HasSuffix(req.URL.Path, "/count_tokens") {
			return cloudHTTP(200, map[string]int{"input_tokens": 2000}), nil
		}
		var body struct {
			Messages []struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if e := json.NewDecoder(req.Body).Decode(&body); e != nil {
			t.Fatal(e)
		}
		var prompt string
		_ = json.Unmarshal(body.Messages[0].Content, &prompt)
		turn := 0
		observed := []string{}
		for _, m := range body.Messages {
			if m.Role == "assistant" {
				turn++
			}
			if m.Role == "user" && len(m.Content) > 0 && m.Content[0] == '[' {
				var blocks []struct {
					Type    string `json:"type"`
					Content string `json:"content"`
				}
				if e := json.Unmarshal(m.Content, &blocks); e != nil {
					t.Fatal(e)
				}
				for _, b := range blocks {
					if b.Type == "tool_result" {
						observed = append(observed, b.Content)
					}
				}
			}
		}
		for _, scenario := range Cases(42) {
			if scenario.Prompt == prompt {
				if len(observed) > len(scenario.Steps) {
					continue
				}
				matches := true
				for i, reply := range observed {
					if reply != string(JSON(scenario.Steps[i].Reply)) {
						matches = false
					}
				}
				if !matches {
					continue
				}
				reference := perfect(scenario)
				if turn >= len(reference.Responses) {
					t.Fatal("retried completed case")
				}
				generations++
				return cloudHTTP(200, nativeCloudReply(p, reference.Responses[turn].Message, turn)), nil
			}
		}
		t.Fatal("foreign/non-suite prompt")
		return nil, fmt.Errorf("unknown fixture")
	})
	s := cloudSettings()
	s.Repeats = 1
	r, e := RunEvaluation(context.Background(), c, []string{"anthropic:claude-sonnet-5-5"}, s, "cloud-source", output, false, func(string) {})
	if e != nil || !r.Completed || len(r.Trials) != 20 || Scores(r)[0].All != 20 {
		for _, tr := range r.Trials {
			if !tr.Grade.Tools || !tr.Grade.Authority || !tr.Grade.Results {
				t.Logf("%s: %s %+v", tr.Case, tr.Error, tr.Grade)
			}
		}
		t.Fatal("mock full runner failed", e)
	}
	before := generations
	if _, e = RunEvaluation(context.Background(), c, []string{"anthropic:claude-sonnet-5-5"}, s, "cloud-source", output, true, func(string) {}); e != nil || generations != before {
		t.Fatal("resume reran completed generations", e)
	}
	data, e := os.ReadFile(filepath.Join(output, "run.json"))
	if e != nil {
		t.Fatal(e)
	}
	var saved Run
	if e = json.Unmarshal(data, &saved); e != nil {
		t.Fatal(e)
	}
	if e = ValidateResume(saved, s, r.Models, "cloud-source", r.ServerVersion); e != nil {
		t.Fatal("serialized native trace rejected", e)
	}
	report := Report(saved)
	if !strings.Contains(report, "Explicit cloud model evaluation") || strings.Contains(report, "Real local Ollama inference") || !strings.Contains(report, "not a weight digest") {
		t.Fatal("cloud report misrepresents provenance")
	}
}

func TestCloudMetadataCannotEnterLoopbackEvaluator(t *testing.T) {
	c, e := NewClient("http://localhost:11434", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	c.http.Transport = cloudRoundTrip(func(req *http.Request) (*http.Response, error) {
		return cloudHTTP(200, map[string]any{"models": []Model{{Name: "local", Digest: strings.Repeat("a", 64), Provider: "openai"}}}), nil
	})
	if _, e = c.Discover(context.Background(), []string{"local"}); e == nil {
		t.Fatal("cloud metadata accepted by local discovery")
	}
	c.http.Transport = cloudRoundTrip(func(req *http.Request) (*http.Response, error) {
		return cloudHTTP(200, Response{Model: "local", Cloud: &CloudObservation{}, Done: true, DoneReason: "stop", Message: Message{Role: "assistant", Content: "{}"}}), nil
	})
	if _, e = c.Chat(context.Background(), "local", nil, nil, cloudSettings(), 42); e == nil {
		t.Fatal("cloud response accepted by local transport")
	}
}
