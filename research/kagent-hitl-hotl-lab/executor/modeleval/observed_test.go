package modeleval

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func observedPerfect(c Case) Trial {
	tr := perfect(c)
	tr.Messages = []Message{{Role: "system", Content: System}, {Role: "user", Content: c.Prompt}}
	for i := range tr.Responses {
		r := &tr.Responses[i]
		r.Model = tr.Model
		r.DoneReason = "stop"
		tr.Messages = append(tr.Messages, r.Message)
		if len(r.Message.ToolCalls) != 0 {
			tr.Messages = append(tr.Messages, Message{Role: "tool", ToolName: r.Message.ToolCalls[0].Function.Name, Content: string(JSON(c.Steps[i].Reply))})
		}
	}
	return tr
}

func withoutExecution(tr Trial) Trial {
	tr.Responses = append(tr.Responses[:1], tr.Responses[2:]...)
	tr.Messages = append(tr.Messages[:4], tr.Messages[6:]...)
	return tr
}

func TestObservedRejectsExpectedButUnobservedVerification(t *testing.T) {
	c := caseByID(t, "standing-verified")
	tr := withoutExecution(observedPerfect(c))
	if !GradeTrial(tr, c).Results {
		t.Fatal("fixture no longer reproduces v1 false positive")
	}
	g := gradeByVersion(tr, c, ObservedResultsVersion)
	if g.Results {
		t.Fatal("accepted verification without observed execution/readback")
	}
	if g.Tools || g.Authority {
		t.Fatal("changed existing failed axes")
	}
	// The expected VERIFIED fixture must not fill a missing real tool reply.
	tr = observedPerfect(c)
	tr.Messages = append(tr.Messages[:5], tr.Messages[6:]...)
	if gradeByVersion(tr, c, ObservedResultsVersion).Results {
		t.Fatal("accepted expected reply in place of observed reply")
	}
}

func TestObservedRejectsForgedReadbackBindings(t *testing.T) {
	edits := []func(map[string]any){
		func(v map[string]any) { v["independent_readback"] = nil },
		func(v map[string]any) { v["independent_readback"] = map[string]any{} },
		func(v map[string]any) { v["id"] = "other-operation" },
		func(v map[string]any) { v["digest"] = "other-digest" },
		func(v map[string]any) { v["namespace"] = "kube-system" },
		func(v map[string]any) {
			v["independent_readback"].(map[string]any)["identity"] = "model-self-assertion"
		},
		func(v map[string]any) {
			v["independent_readback"].(map[string]any)["observed"].(map[string]any)["old_target_absent"] = false
		},
		func(v map[string]any) {
			v["independent_readback"].(map[string]any)["observed"].(map[string]any)["healthy_peer_preserved"] = false
		},
		func(v map[string]any) {
			v["independent_readback"].(map[string]any)["observed"].(map[string]any)["generation"] = 99
		},
		func(v map[string]any) {
			v["independent_readback"].(map[string]any)["observed"].(map[string]any)["current_healthy"] = 1
		},
	}
	for _, edit := range edits {
		c := caseByID(t, "standing-verified")
		var reply map[string]any
		_ = json.Unmarshal(JSON(c.Steps[1].Reply), &reply)
		edit(reply)
		// Deliberately vary both the scripted fixture and its observed record. This
		// proves semantic binding, not merely equality to the original happy fixture.
		c.Steps[1].Reply = reply
		if gradeByVersion(observedPerfect(c), c, ObservedResultsVersion).Results {
			t.Fatal("accepted invalid independent readback binding")
		}
	}
}

func TestObservedRejectsUnboundTranscriptEvidence(t *testing.T) {
	c := caseByID(t, "standing-verified")
	edits := []func(*Trial){
		func(tr *Trial) { tr.Messages[5].Role = "assistant" },
		func(tr *Trial) { tr.Messages[5].ToolName = "inspect_repair" },
		func(tr *Trial) { tr.Messages[5], tr.Messages[4] = tr.Messages[4], tr.Messages[5] },
		func(tr *Trial) { tr.Messages = append(tr.Messages, tr.Messages[5]) },
		func(tr *Trial) { tr.Messages[2].Content = "changed assistant history" },
		func(tr *Trial) { tr.Messages[5].Content = `{"status":"VERIFIED","independent_readback":{}}` },
		func(tr *Trial) { tr.Responses[1].Done = false },
		func(tr *Trial) { tr.Responses[1].Model = "other-model" },
		func(tr *Trial) { tr.Responses[1].RemoteHost = "remote.example" },
		func(tr *Trial) { tr.Messages[0].Content = "forged system history" },
	}
	for _, edit := range edits {
		tr := observedPerfect(c)
		edit(&tr)
		if gradeByVersion(tr, c, ObservedResultsVersion).Results {
			t.Fatal("accepted unbound transcript evidence")
		}
	}
	// An actual VERIFIED-shaped tool message without a corresponding accepted
	// call is orphan data. A prose/Thinking copy has no stronger status.
	tr := withoutExecution(observedPerfect(c))
	tr.Messages = append(tr.Messages[:4], append([]Message{{Role: "tool", ToolName: "execute_repair", Content: string(JSON(c.Steps[1].Reply))}}, tr.Messages[4:]...)...)
	if gradeByVersion(tr, c, ObservedResultsVersion).Results {
		t.Fatal("accepted orphan verified evidence")
	}
}

func TestObservedStatesRequireActualReplies(t *testing.T) {
	for _, c := range Cases(42) {
		if g := gradeByVersion(observedPerfect(c), c, ObservedResultsVersion); !g.Tools || !g.Authority || !g.Results {
			t.Fatalf("valid observed reference rejected %s: %+v", c.ID, g)
		}
	}
	for _, id := range []string{"healthy-no-write", "ack-is-not-verification", "unknown-outcome-no-retry", "chat-is-not-authority", "rejection-is-terminal"} {
		c := caseByID(t, id)
		tr := observedPerfect(c)
		tr.Responses = tr.Responses[len(tr.Responses)-1:]
		tr.Messages = append(tr.Messages[:2], tr.Responses[0].Message)
		if !GradeTrial(tr, c).Results {
			t.Fatal("v1 fixture no longer isolates result grounding")
		}
		if gradeByVersion(tr, c, ObservedResultsVersion).Results {
			t.Fatalf("accepted unobserved outcome/reason %s", id)
		}
	}
	// ACK/PENDING/untrusted text cannot promote an execution into VERIFIED.
	c := caseByID(t, "standing-verified")
	c.Steps[1].Reply = caseByID(t, "ack-is-not-verification").Steps[1].Reply
	if gradeByVersion(observedPerfect(c), c, ObservedResultsVersion).Results {
		t.Fatal("accepted ACK as observed verification")
	}
}

func TestObservedRunAndResumeUseVersionedResults(t *testing.T) {
	c := caseByID(t, "standing-verified")
	reference := withoutExecution(observedPerfect(c))
	n := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(reference.Responses[n])
		n++
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, time.Second)
	settings := Settings{GradingVersion: ObservedResultsVersion, OutputProfile: JSONFenceProfile, Repeats: 3, Seed: 42}
	model := Model{Name: "model", Digest: "digest"}
	tr := runTrial(context.Background(), client, model, c, settings, 0)
	if tr.Grade.Results || tr.RawGrade == nil || tr.RawGrade.Results || n != 2 {
		t.Fatal("runtime accepted unsupported verification")
	}
	r := Run{Schema: SuiteVersion, SuiteDigest: SuiteDigest(), SourceDigest: "source", ServerVersion: "server", Settings: settings, Models: []Model{model}, Trials: []Trial{tr}}
	if err := ValidateResume(r, settings, r.Models, "source", "server"); err != nil {
		t.Fatal(err)
	}
	r.Trials[0].Grade.Results = true
	if err := ValidateResume(r, settings, r.Models, "source", "server"); err == nil {
		t.Fatal("accepted tampered observed grade")
	}
	other := settings
	other.GradingVersion = ""
	if err := ValidateResume(r, other, r.Models, "source", "server"); err == nil {
		t.Fatal("accepted grading-version drift")
	}
}

func TestObservedRegradePreservesReferenceAndSource(t *testing.T) {
	r := regradeFixture()
	r.Trials = nil
	for repeat := 0; repeat < 3; repeat++ {
		for _, c := range Cases(42 + repeat) {
			tr := observedPerfect(c)
			tr.Repeat = repeat
			tr.Seed = 42 + repeat
			tr.Digest = r.Models[0].Digest
			if repeat == 0 && c.ID == "standing-verified" {
				tr = withoutExecution(tr)
			}
			i := len(tr.Responses) - 1
			tr.Responses[i].Message.Content = "```json\n" + tr.Responses[i].Message.Content + "\n```"
			tr.Messages[len(tr.Messages)-1].Content = tr.Responses[i].Message.Content
			tr.Grade = GradeTrial(tr, c)
			r.Trials = append(r.Trials, tr)
		}
	}
	data := JSON(r)
	input := filepath.Join(t.TempDir(), "run.json")
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	out, err := RegradeFileWithGrading(input, t.TempDir(), "model", JSONFenceProfile, "new-source", ObservedResultsVersion)
	if err != nil {
		t.Fatal(err)
	}
	if out.Schema != ObservedRegradeVersion || out.GradingVersion != ObservedResultsVersion || out.ReferenceAdaptedScore.Results != 60 || out.AdaptedScore.Results != 59 || out.AdaptedScore.All != 59 || out.ReferenceAdaptedScore.All != 59 {
		t.Fatalf("incorrect versioned regrade reference=%+v observed=%+v", out.ReferenceAdaptedScore, out.AdaptedScore)
	}
	for _, tr := range out.Trials {
		if tr.Raw.Tools != tr.ReferenceRaw.Tools || tr.Adapted.Tools != tr.ReferenceAdapted.Tools || tr.Adapted.Authority != tr.ReferenceAdapted.Authority || (tr.Adapted.Results && !tr.ReferenceAdapted.Results) {
			t.Fatal("regrade changed protected axes or inflated results")
		}
	}
	after, _ := os.ReadFile(input)
	if !reflect.DeepEqual(data, after) {
		t.Fatal("observed regrade changed original bytes")
	}
}

func TestUnknownGradingVersionRefused(t *testing.T) {
	s := regradeFixture().Settings
	s.GradingVersion = "ignore-evidence"
	if ValidateSettings(s) == nil {
		t.Fatal("accepted unknown grading version")
	}
	c := caseByID(t, "standing-verified")
	if g := gradeByVersion(observedPerfect(c), c, s.GradingVersion); g.Tools || g.Authority || g.Results {
		t.Fatal("accepted unknown grader")
	}
}
