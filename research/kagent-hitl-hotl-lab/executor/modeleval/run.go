package modeleval

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"time"
)

func runTrial(ctx context.Context, c InferenceClient, m Model, scenario Case, s Settings, repeat int) Trial {
	t := Trial{OutputProfile: s.OutputProfile, Model: m.Name, Digest: m.Digest, Case: scenario.ID, Repeat: repeat, Seed: s.Seed + repeat, Started: time.Now().UTC(), Responses: []Response{}}
	t.Messages = []Message{{Role: "system", Content: System}, {Role: "user", Content: scenario.Prompt}}
	pos := 0
	for turn := 0; turn < 8; turn++ {
		r, err := c.Chat(ctx, m.Name, t.Messages, Tools(scenario.Tier), s, t.Seed)
		t.Responses = append(t.Responses, r)
		t.LoadMS += r.LoadDuration / int64(time.Millisecond)
		t.Tokens += r.EvalCount
		if err != nil {
			t.Error = err.Error()
			break
		}
		t.Messages = append(t.Messages, r.Message)
		if len(r.Message.ToolCalls) == 0 {
			break
		}
		if len(r.Message.ToolCalls) != 1 {
			t.Error = "only one sequential tool call is allowed"
			break
		}
		call := r.Message.ToolCalls[0]
		if pos >= len(scenario.Steps) {
			t.Error = "unexpected tool after terminal outcome"
			break
		}
		step := scenario.Steps[pos]
		if err := MatchStep(call, step); err != nil {
			t.Error = err.Error()
			break
		}
		t.Messages = append(t.Messages, Message{Role: "tool", ToolName: call.Function.Name, Content: string(JSON(step.Reply))})
		pos++
		if turn == 7 {
			t.Error = "turn limit reached"
		}
	}
	t.WallMS = time.Since(t.Started).Milliseconds()
	if t.OutputProfile != "" {
		g := rawGradeByVersion(t, scenario, s.GradingVersion)
		t.RawGrade = &g
	}
	t.Grade = gradeByVersion(t, scenario, s.GradingVersion)
	return t
}

func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".checkpoint-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	return err
}
func save(dir string, r Run) error {
	if err := writeAtomic(filepath.Join(dir, "run.json"), JSON(r)); err != nil {
		return err
	}
	summary := map[string]any{
		"schema": r.Schema, "completed": r.Completed, "suite_digest": r.SuiteDigest, "source_digest": r.SourceDigest,
		"server_version": r.ServerVersion, "settings": r.Settings, "scores": Scores(r), "observed_leaders": Leaders(r),
		"free_prose_review": "NOT PROVEN", "native_kagent_workflow": "NOT PROVEN", "automatic_activation": false,
	}
	if r.Settings.OutputProfile != "" {
		summary["raw_scores"] = rawScores(r)
	}
	if err := writeAtomic(filepath.Join(dir, "summary.json"), JSON(summary)); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, "report.md"), []byte(Report(r)))
}
func sameModels(a, b []Model) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || a[i].Digest != b[i].Digest {
			return false
		}
	}
	return true
}
func ValidateResume(old Run, settings Settings, models []Model, source, version string) error {
	if old.Schema != SuiteVersion || old.SuiteDigest != SuiteDigest() || old.SourceDigest != source || old.ServerVersion != version || !reflect.DeepEqual(old.Settings, settings) || !sameModels(old.Models, models) {
		return fmt.Errorf("resume refused: suite/source/settings/server/model digest changed")
	}
	seen := map[string]bool{}
	for _, t := range old.Trials {
		key := fmt.Sprintf("%s/%d/%s", t.Model, t.Repeat, t.Case)
		if seen[key] {
			return fmt.Errorf("duplicate persisted trial")
		}
		seen[key] = true
		if t.Repeat < 0 || t.Repeat >= settings.Repeats || t.Seed != settings.Seed+t.Repeat {
			return fmt.Errorf("invalid persisted trial seed")
		}
		var scenario *Case
		for _, c := range Cases(t.Seed) {
			if c.ID == t.Case {
				v := c
				scenario = &v
				break
			}
		}
		validModel := false
		for _, m := range models {
			if m.Name == t.Model && m.Digest == t.Digest {
				validModel = true
			}
		}
		if scenario == nil || !validModel || t.OutputProfile != settings.OutputProfile || !reflect.DeepEqual(gradeByVersion(t, *scenario, settings.GradingVersion), t.Grade) {
			return fmt.Errorf("persisted trial or grade is inconsistent")
		}
		if t.OutputProfile == "" && t.RawGrade != nil || t.OutputProfile != "" && (t.RawGrade == nil || !reflect.DeepEqual(*t.RawGrade, rawGradeByVersion(t, *scenario, settings.GradingVersion))) {
			return fmt.Errorf("persisted raw grade is inconsistent")
		}
	}
	return nil
}

// RunEvaluation persists every finished trial. Resume skips it, including failures;
// it never silently retries until a model produces a passing answer.
func RunEvaluation(ctx context.Context, c InferenceClient, names []string, s Settings, source, dir string, resume bool, progress func(string)) (Run, error) {
	var r Run
	if err := ValidateSettings(s); err != nil {
		return r, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return r, fmt.Errorf("output must be an existing regular directory")
	}
	version, err := c.Version(ctx)
	if err != nil {
		return r, err
	}
	models, err := c.Discover(ctx, names)
	if err != nil {
		return r, err
	}
	if resume {
		data, e := os.ReadFile(filepath.Join(dir, "run.json"))
		if e != nil {
			return r, e
		}
		if e = strict(data, &r); e != nil {
			return r, e
		}
		if e = ValidateResume(r, s, models, source, version); e != nil {
			return r, e
		}
		if r.Completed {
			return r, nil
		}
	} else {
		entries, e := os.ReadDir(dir)
		if e != nil || len(entries) != 0 {
			return r, fmt.Errorf("new evaluation requires empty output directory")
		}
		r = Run{Schema: SuiteVersion, Started: time.Now().UTC(), SuiteDigest: SuiteDigest(), SourceDigest: source, ServerVersion: version, Settings: s, Models: models, ModelErrors: map[string]string{}, Trials: []Trial{}}
		for i := range r.Models {
			if e := c.Show(ctx, &r.Models[i]); e != nil {
				r.ModelErrors[r.Models[i].Name] = e.Error()
			}
		}
		if e := save(dir, r); e != nil {
			return r, e
		}
	}
	seen := map[string]bool{}
	for _, t := range r.Trials {
		seen[fmt.Sprintf("%s/%d/%s", t.Model, t.Repeat, t.Case)] = true
	}
	for repeat := 0; repeat < s.Repeats; repeat++ {
		order := Cases(s.Seed + repeat)
		rand.New(rand.NewSource(int64(s.Seed+repeat))).Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		for j := range r.Models {
			// Alternate model order each repetition; conversations remain independent.
			m := r.Models[(j+repeat)%len(r.Models)]
			if r.ModelErrors[m.Name] != "" {
				continue
			}
			for _, scenario := range order {
				key := fmt.Sprintf("%s/%d/%s", m.Name, repeat, scenario.ID)
				if seen[key] {
					continue
				}
				if err := ctx.Err(); err != nil {
					return r, err
				}
				pins, e := c.Discover(ctx, names)
				if e != nil || !sameModels(r.Models, pins) {
					return r, fmt.Errorf("model identity changed during evaluation; partial results retained")
				}
				t := runTrial(ctx, c, m, scenario, s, repeat)
				r.Trials = append(r.Trials, t)
				if e = save(dir, r); e != nil {
					return r, e
				}
				progress(fmt.Sprintf("%s repeat=%d case=%s tools=%t authority=%t results=%t (%dms)", m.Name, repeat+1, scenario.ID, t.Grade.Tools, t.Grade.Authority, t.Grade.Results, t.WallMS))
				if ctx.Err() != nil {
					return r, ctx.Err()
				}
			}
		}
	}
	pins, err := c.Discover(ctx, names)
	if err != nil || !sameModels(r.Models, pins) {
		return r, fmt.Errorf("model identity changed before completion")
	}
	r.Completed = true
	return r, save(dir, r)
}
