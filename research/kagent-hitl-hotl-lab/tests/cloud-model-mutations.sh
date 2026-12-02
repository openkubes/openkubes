#!/bin/sh
# Isolated copies only. Never invoke a real provider or alter active guardrails.
set -eu
task_dir=$(mktemp -d)
trap 'rm -rf "$task_dir"' EXIT
for mutation in budget native-id; do
  cp -R /original "$task_dir/$mutation"
  cd "$task_dir/$mutation"
  case "$mutation" in
    budget)
      sed -i 's/c.budget.Charged+reserve > c.budget.Limit/false/' modeleval/cloud.go
      test_name=TestCloudBudgetBlocksBeforeGeneration
      reason='cloud budget allowed generation'
      ;;
    native-id)
      sed -i 's/pending\[0\].id/"invented-call"/g' modeleval/cloud_wire.go
      test_name=TestCloudAllCasesUseUnchangedRecorderAndGrading
      reason='tool result ID/content changed'
      ;;
  esac
  if go test ./modeleval -run "^$test_name$" -count=1 > "$task_dir/result" 2>&1; then
    cat "$task_dir/result"
    printf 'FAIL: cloud %s mutant escaped detection\n' "$mutation"
    exit 1
  fi
  grep -q -- "--- FAIL: $test_name" "$task_dir/result"
  grep -q "$reason" "$task_dir/result"
  printf 'PASS: cloud %s mutant rejected for expected semantic reason\n' "$mutation"
done
cd /original
go test ./modeleval -run '^TestCloud' -count=1
