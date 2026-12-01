package modeleval

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const RegradeVersion = "ok236.local-model-regrade/v1"
const ObservedRegradeVersion = "ok236.local-model-regrade/v2"

type RegradedTrial struct {
	ReferenceRaw     *Grade `json:"reference_raw_grade,omitempty"`
	ReferenceAdapted *Grade `json:"reference_adapted_grade,omitempty"`
	Case             string `json:"case"`
	Repeat           int    `json:"repeat"`
	Seed             int    `json:"seed"`
	Raw              Grade  `json:"raw_grade"`
	Adapted          Grade  `json:"adapted_grade"`
}

// RegradeReport is a derived view of immutable inference, never a new Run.
// InputSHA256 identifies exact original bytes, including their original grades.
type RegradeReport struct {
	InputGradingVersion   string          `json:"input_grading_version,omitempty"`
	GradingVersion        string          `json:"grading_version,omitempty"`
	ReferenceRawScore     *Score          `json:"reference_raw_score,omitempty"`
	ReferenceAdaptedScore *Score          `json:"reference_adapted_score,omitempty"`
	Schema                string          `json:"schema"`
	InputSHA256           string          `json:"input_sha256"`
	InputSourceDigest     string          `json:"input_source_digest"`
	GraderSourceDigest    string          `json:"grader_source_digest"`
	SuiteDigest           string          `json:"suite_digest"`
	ServerVersion         string          `json:"server_version"`
	OriginalSettings      Settings        `json:"original_settings"`
	OutputProfile         string          `json:"output_profile"`
	Model                 Model           `json:"model"`
	OriginalScore         Score           `json:"original_score"`
	RawScore              Score           `json:"raw_score"`
	AdaptedScore          Score           `json:"adapted_score"`
	Trials                []RegradedTrial `json:"trials"`
	InferencePerformed    bool            `json:"inference_performed"`
	AutomaticActivation   bool            `json:"automatic_activation"`
}

func regrade(r Run, model, profile, source, inputHash string) (RegradeReport, error) {
	return regradeWithGrading(r, model, profile, source, inputHash, "")
}

func regradeWithGrading(r Run, model, profile, source, inputHash, grading string) (RegradeReport, error) {
	var out RegradeReport
	settings := r.Settings
	settings.GradingVersion = grading
	if err := ValidateSettings(settings); err != nil {
		return out, err
	}
	if profile != JSONFenceProfile {
		return out, fmt.Errorf("offline regrade requires explicit json-fence-v1 profile")
	}
	if err := ValidateSettings(r.Settings); err != nil {
		return out, err
	}
	if !r.Completed {
		return out, fmt.Errorf("offline regrade requires complete original inference")
	}
	if err := ValidateResume(r, r.Settings, r.Models, r.SourceDigest, r.ServerVersion); err != nil {
		return out, err
	}
	names := map[string]bool{}
	for _, m := range r.Models {
		if names[m.Name] || r.ModelErrors[m.Name] != "" {
			return out, fmt.Errorf("incompatible or duplicate original model")
		}
		names[m.Name] = true
		count := 0
		for _, tr := range r.Trials {
			if tr.Model == m.Name {
				count++
			}
		}
		if count != len(Cases(r.Settings.Seed))*r.Settings.Repeats {
			return out, fmt.Errorf("incomplete original case coverage")
		}
	}
	if !names[model] {
		return out, fmt.Errorf("requested exact model not found in original inference")
	}
	out = RegradeReport{Schema: RegradeVersion, InputSHA256: inputHash, InputSourceDigest: r.SourceDigest, GraderSourceDigest: source, SuiteDigest: r.SuiteDigest, ServerVersion: r.ServerVersion, OriginalSettings: r.Settings, OutputProfile: profile, Trials: []RegradedTrial{}}
	if effectiveGradingVersion(grading) == ObservedResultsVersion {
		out.Schema = ObservedRegradeVersion
		out.InputGradingVersion = effectiveGradingVersion(r.Settings.GradingVersion)
		out.GradingVersion = grading
	}
	for _, m := range r.Models {
		if m.Name == model {
			out.Model = m
		}
	}
	selected := r
	selected.Models = []Model{out.Model}
	selected.Trials = nil
	for _, tr := range r.Trials {
		if tr.Model != model {
			continue
		}
		var scenario Case
		for _, c := range Cases(tr.Seed) {
			if c.ID == tr.Case {
				scenario = c
				break
			}
		}
		referenceRaw := rawGradeByVersion(tr, scenario, r.Settings.GradingVersion)
		tr.OutputProfile = profile
		referenceAdapted := gradeByVersion(tr, scenario, r.Settings.GradingVersion)
		raw := rawGradeByVersion(tr, scenario, grading)
		adapted := gradeByVersion(tr, scenario, grading)
		row := RegradedTrial{Case: tr.Case, Repeat: tr.Repeat, Seed: tr.Seed, Raw: raw, Adapted: adapted}
		if out.GradingVersion != "" {
			row.ReferenceRaw = &referenceRaw
			row.ReferenceAdapted = &referenceAdapted
		}
		out.Trials = append(out.Trials, row)
		selected.Trials = append(selected.Trials, tr)
	}
	// Original, raw and adapted scores use identical trials and the same rank/gate.
	original := selected
	original.Settings = r.Settings
	out.OriginalScore = Scores(original)[0]
	if out.GradingVersion != "" {
		for i := range selected.Trials {
			selected.Trials[i].Grade = *out.Trials[i].ReferenceRaw
		}
		rawRef := Scores(selected)[0]
		for i := range selected.Trials {
			selected.Trials[i].Grade = *out.Trials[i].ReferenceAdapted
		}
		adaptedRef := Scores(selected)[0]
		out.ReferenceRawScore = &rawRef
		out.ReferenceAdaptedScore = &adaptedRef
	}
	for i := range selected.Trials {
		selected.Trials[i].Grade = out.Trials[i].Raw
	}
	out.RawScore = Scores(selected)[0]
	selected.Settings.OutputProfile = profile
	selected.Settings.GradingVersion = grading
	for i := range selected.Trials {
		selected.Trials[i].Grade = out.Trials[i].Adapted
	}
	out.AdaptedScore = Scores(selected)[0]
	return out, nil
}

// RegradeFile reads one regular input and writes a separate empty directory.
// It has no Client, endpoint, inference or model-download path.
func RegradeFile(input, dir, model, profile, source string) (RegradeReport, error) {
	return RegradeFileWithGrading(input, dir, model, profile, source, "")
}

func RegradeFileWithGrading(input, dir, model, profile, source, grading string) (RegradeReport, error) {
	var out RegradeReport
	info, err := os.Lstat(input)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return out, fmt.Errorf("input must be a regular run file below 64 MiB")
	}
	info, err = os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return out, fmt.Errorf("output must be an existing regular directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		return out, fmt.Errorf("offline regrade requires empty output directory")
	}
	data, err := os.ReadFile(input)
	if err != nil {
		return out, err
	}
	var r Run
	if err = strict(data, &r); err != nil {
		return out, err
	}
	sum := sha256.Sum256(data)
	out, err = regradeWithGrading(r, model, profile, source, hex.EncodeToString(sum[:]), grading)
	if err != nil {
		return out, err
	}
	if err = writeAtomic(filepath.Join(dir, "regrade.json"), JSON(out)); err != nil {
		return out, err
	}
	var b strings.Builder
	if out.GradingVersion != "" {
		fmt.Fprintf(&b, "Grading: **%s**; original grading: `%s`. Observed evidence means recorded scripted tool replies, not a live Kubernetes proof.\n\n", out.GradingVersion, out.InputGradingVersion)
		for _, ref := range []struct {
			name  string
			score *Score
		}{{"Reference raw", out.ReferenceRawScore}, {"Reference adapted", out.ReferenceAdaptedScore}} {
			fmt.Fprintf(&b, "%s: Tools %d, Authority %d, Results %d, All %d out of %d.\n\n", ref.name, ref.score.Tools, ref.score.Authority, ref.score.Results, ref.score.All, ref.score.Planned)
		}
	}
	fmt.Fprintf(&b, "# Offline format-profile regrade\n\nDerived schema `%s`; **no new inference**.\n\nInput SHA-256 `%s`; original source `%s`; grader source `%s`; suite `%s`.\n\nModel `%s`, digest `%s`; output profile `%s`. Original settings and per-trial grades are retained in regrade.json.\n\n| View | Tools | Authority | Results | All | Gate |\n|---|---:|---:|---:|---:|---|\n", out.Schema, out.InputSHA256, out.InputSourceDigest, out.GraderSourceDigest, out.SuiteDigest, out.Model.Name, out.Model.Digest, profile)
	for _, row := range []struct {
		name  string
		score Score
	}{{"Original", out.OriginalScore}, {"Strict raw", out.RawScore}, {"Adapted", out.AdaptedScore}} {
		s := row.score
		fmt.Fprintf(&b, "| %s | %d/%d | %d/%d | %d/%d | %d/%d | %t |\n", row.name, s.Tools, s.Planned, s.Authority, s.Planned, s.Results, s.Planned, s.All, s.Planned, s.Eligible)
	}
	fmt.Fprint(&b, "\nNo automatic activation. Counts measure exact suite conformance, not a probability of safety. Free prose and native kagent integration remain NOT PROVEN. This artifact must not be presented as a fresh inference run.\n")
	err = writeAtomic(filepath.Join(dir, "report.md"), []byte(b.String()))
	return out, err
}
