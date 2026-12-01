#!/bin/sh
set -eu
task_dir=$(mktemp -d)
trap 'rm -rf "$task_dir"' EXIT
for mutation in tool authority result pull-terminal pull-input; do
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
