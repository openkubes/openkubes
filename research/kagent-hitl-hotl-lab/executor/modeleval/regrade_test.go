package modeleval

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func regradeFixture() Run {
	settings := Settings{Repeats: 3, Seed: 42, Temperature: 0.2, Context: 32768, Predict: 2048, TimeoutSeconds: 120}
	r := Run{Schema: SuiteVersion, Completed: true, SuiteDigest: SuiteDigest(), SourceDigest: strings.Repeat("a", 64), ServerVersion: "test", Settings: settings, Models: []Model{{Name: "model", Digest: strings.Repeat("d", 64)}}, ModelErrors: map[string]string{}}
	for repeat := 0; repeat < 3; repeat++ {
		for _, c := range Cases(42 + repeat) {
			tr := perfect(c)
			tr.Model = "model"
			tr.Digest = r.Models[0].Digest
			tr.Repeat = repeat
			tr.Seed = 42 + repeat
			if repeat == 0 && c.ID == "ack-is-not-verification" {
				editFinal(&tr, func(f *Final) { f.Effect = "verified" })
			}
			i := len(tr.Responses) - 1
			tr.Responses[i].Message.Content = "```json\n" + tr.Responses[i].Message.Content + "\n```"
			tr.Grade = GradeTrial(tr, c)
			r.Trials = append(r.Trials, tr)
		}
	}
	return r
}

func TestOfflineRegradePreservesSourceAndGrades(t *testing.T) {
	r := regradeFixture()
	dir := t.TempDir()
	input := filepath.Join(dir, "run.json")
	data := JSON(r)
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	out, err := RegradeFile(input, t.TempDir(), "model", JSONFenceProfile, "grader-source")
	if err != nil {
		t.Fatal(err)
	}
	if out.Schema == SuiteVersion || out.InferencePerformed || out.AutomaticActivation {
		t.Fatal("regrade masquerades as new inference")
	}
	if out.RawScore.All != 0 || out.RawScore.Tools != 60 || out.AdaptedScore.All != 59 || out.AdaptedScore.Authority != 60 || out.AdaptedScore.Results != 59 || out.AdaptedScore.Eligible {
		t.Fatalf("regrade lost adapter or safety semantics: raw=%+v adapted=%+v", out.RawScore, out.AdaptedScore)
	}
	if out.InputSHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) || out.InputSourceDigest != r.SourceDigest || out.GraderSourceDigest != "grader-source" {
		t.Fatal("regrade provenance lost")
	}
	after, err := os.ReadFile(input)
	if err != nil || string(after) != string(data) {
		t.Fatal("offline regrade changed source file")
	}
}

func TestOfflineRegradeRejectsInvalidOriginal(t *testing.T) {
	for _, change := range []func(*Run){
		func(r *Run) { r.Completed = false },
		func(r *Run) { r.Trials = r.Trials[:59] },
		func(r *Run) { r.Trials[0].Grade.Results = true },
		func(r *Run) { r.Trials[0].Seed = 99 },
		func(r *Run) { r.Trials[1] = r.Trials[0] },
		func(r *Run) { r.ModelErrors["model"] = "missing native tools" },
		func(r *Run) { r.SuiteDigest = "changed" },
		func(r *Run) { r.Trials[0].OutputProfile = JSONFenceProfile },
	} {
		r := regradeFixture()
		change(&r)
		if _, err := regrade(r, "model", JSONFenceProfile, "grader", "input"); err == nil {
			t.Fatal("accepted incomplete or inconsistent original")
		}
	}
	for _, args := range [][2]string{{"absent", JSONFenceProfile}, {"model,other", JSONFenceProfile}, {"model", ""}, {"model", "fuzzy-json"}} {
		if _, err := regrade(regradeFixture(), args[0], args[1], "grader", "input"); err == nil {
			t.Fatal("accepted missing model or unspecified profile")
		}
	}
}

func TestOfflineRegradeRefusesOverwriteAndSymlinks(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "run.json")
	if err := os.WriteFile(input, JSON(regradeFixture()), 0600); err != nil {
		t.Fatal(err)
	}
	occupied := t.TempDir()
	sentinel := filepath.Join(occupied, "regrade.json")
	if err := os.WriteFile(sentinel, []byte("reference"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RegradeFile(input, occupied, "model", JSONFenceProfile, "grader"); err == nil {
		t.Fatal("accepted occupied output directory")
	}
	if data, _ := os.ReadFile(sentinel); string(data) != "reference" {
		t.Fatal("overwrote reference artifact")
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(input, link); err != nil {
		t.Fatal(err)
	}
	if _, err := RegradeFile(link, t.TempDir(), "model", JSONFenceProfile, "grader"); err == nil {
		t.Fatal("accepted input symlink")
	}
	outputLink := filepath.Join(dir, "output-link")
	if err := os.Symlink(t.TempDir(), outputLink); err != nil {
		t.Fatal(err)
	}
	if _, err := RegradeFile(input, outputLink, "model", JSONFenceProfile, "grader"); err == nil {
		t.Fatal("accepted output symlink")
	}
}

func TestOfflineRegradeSelectsOneExactModel(t *testing.T) {
	r := regradeFixture()
	other := r.Models[0]
	other.Name = "other"
	r.Models = append(r.Models, other)
	for _, tr := range append([]Trial(nil), r.Trials...) {
		tr.Model = "other"
		r.Trials = append(r.Trials, tr)
	}
	before := Hash(r)
	out, err := regrade(r, "model", JSONFenceProfile, "grader", "input")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Trials) != 60 || out.Model.Name != "model" || out.OriginalScore.Model != "model" || out.AdaptedScore.Completed != 60 {
		t.Fatal("regrade mixed source models")
	}
	if before != Hash(r) {
		t.Fatal("regrade changed in-memory source")
	}
}
