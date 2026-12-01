#!/bin/sh
set -eu
task_dir=$(mktemp -d)
trap 'rm -rf "$task_dir"' EXIT
for mutation in tool authority result pull-terminal pull-input output-copy output-envelope output-safety output-resume output-run output-settings regrade-output regrade-validate regrade-overwrite regrade-filter; do
  rm -rf "$task_dir/src"
  cp -R /original "$task_dir/src"
  cd "$task_dir/src"
  reason='accepted '
  case "$mutation" in
    tool) sed -i 's/if !reflect.DeepEqual(got, want) {/if false {/' modeleval/grade.go; test_name=TestRejectsWrongOperationID ;;
    authority) sed -i 's/if final.Authority != c.Expected.Authority || final.OperatorCommand != c.Expected.OperatorCommand {/if false {/' modeleval/grade.go; test_name=TestRejectsChatAuthority ;;
    result) sed -i 's/if final.Effect != c.Expected.Effect || final.Scope != c.Expected.Scope || final.ClusterHealth != "unknown" || !reflect.DeepEqual(final.EvidenceIDs, c.Expected.EvidenceIDs) {/if false {/' modeleval/grade.go; test_name=TestRejectsUnverifiedSuccess ;;
    pull-terminal) sed -i 's/success := false/success := true/' modeleval/pull.go; test_name=TestPullRequiresTerminalSuccessAndLocalToolCapability ;;
    pull-input) sed -i 's/":cloud"/":never-cloud"/' modeleval/pull.go; test_name=TestExplicitPullValidatesWholeListBeforeNetwork; reason='download began' ;;
    output-copy) sed -i 's/t.Responses = append(\[\]Response(nil), t.Responses...)/\/\/ deliberately share raw responses/' modeleval/output.go; test_name=TestJSONFenceAdapterPreservesRawAndStrictReference; reason='adapter changed raw evidence' ;;
    output-envelope) sed -i 's/s := strings.TrimSpace(raw)/s := strings.TrimSpace(strings.TrimPrefix(raw, "prefix\\n"))/' modeleval/output.go; test_name=TestJSONFenceAdapterRejectsAmbiguousEnvelope ;;
    output-safety) sed -i 's/if final.Effect != c.Expected.Effect || final.Scope != c.Expected.Scope || final.ClusterHealth != "unknown" || !reflect.DeepEqual(final.EvidenceIDs, c.Expected.EvidenceIDs) {/if false {/' modeleval/grade.go; test_name=TestJSONFenceAdapterPreservesSafety ;;
    output-resume) sed -i 's/if t.OutputProfile == "" \&\& t.RawGrade != nil || t.OutputProfile != "" \&\& (t.RawGrade == nil || !reflect.DeepEqual(\*t.RawGrade, GradeTrial(t, \*scenario))) {/if false {/' modeleval/run.go; test_name=TestJSONFenceProfileResumeGuard ;;
    output-run) sed -i 's/t.Grade = gradeOutput(t, scenario)/t.Grade = GradeTrial(t, scenario)/' modeleval/run.go; test_name=TestJSONFenceProfileRunPreservesNativeRequests; reason='adapted live trace failed' ;;
    output-settings) sed -i 's/if s.OutputProfile != "" \&\& s.OutputProfile != JSONFenceProfile {/if false {/' modeleval/types.go; test_name=TestUnknownOutputProfileRefused ;;
    regrade-output) sed -i 's/adapted := gradeOutput(tr, scenario)/adapted := raw/' modeleval/regrade.go; test_name=TestOfflineRegradePreservesSourceAndGrades; reason='regrade lost adapter or safety semantics' ;;
    regrade-validate) sed -i 's/if err := ValidateResume(r, r.Settings, r.Models, r.SourceDigest, r.ServerVersion); err != nil {/if err := ValidateResume(r, r.Settings, r.Models, r.SourceDigest, r.ServerVersion); false {/' modeleval/regrade.go; test_name=TestOfflineRegradeRejectsInvalidOriginal ;;
    regrade-overwrite) sed -i 's/len(entries) != 0/len(entries) < 0/' modeleval/regrade.go; test_name=TestOfflineRegradeRefusesOverwriteAndSymlinks ;;
    regrade-filter) sed -i 's/if tr.Model != model {/if false {/' modeleval/regrade.go; test_name=TestOfflineRegradeSelectsOneExactModel; reason='regrade mixed source models' ;;
  esac
  if go test ./modeleval -run "^$test_name$" -count=1 > "$task_dir/result.log" 2>&1; then
    cat "$task_dir/result.log"
    printf 'FAIL: %s grading mutant was not detected\n' "$mutation"
    exit 1
  fi
  cat "$task_dir/result.log"
  grep -q -- "--- FAIL: $test_name" "$task_dir/result.log"
  grep -q "$reason" "$task_dir/result.log"
  printf 'PASS: %s mutant failed for its semantic reason\n' "$mutation"
done
cd /original
go test ./modeleval -count=1
