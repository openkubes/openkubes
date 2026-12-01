#!/usr/bin/env bash
# Mutate copies of actual captured evidence, never live policy or original traces.
set -euo pipefail
umask 077
root=$1 session=$2 tool=$3 checker=$4
source_file="$root/session-$session.json"
task_file="$root/tasks-$session.json"
temp=$(mktemp -d "$root/report-mutants.XXXXXX")
check() { jq -e --arg tool "$tool" --slurpfile tasks "$task_file" -f "$checker" "$1"; }
check "$source_file" > "$temp/baseline.json"
for mutation in status replicas source-id; do
 if [[ "$mutation" == source-id ]]; then
  jq --arg tool "$tool" '.data.events |= map(.data |= (fromjson | .Content.parts |= map(if .functionResponse.name?==$tool then .functionResponse.id="unbound-response" else . end) | tojson))' "$source_file" > "$temp/$mutation.json"
  reason='missing unique final source read or incomplete native task'
 else
  replacement='Operation status: PENDING.'
  [[ "$mutation" != replicas ]] || replacement='Deployment desired replicas: 1. Ready Pods: 99 of 99.'
  jq --arg replacement "$replacement" '([.data.events|to_entries[]|select((.value.data|fromjson|.Content.role)=="model" and any(.value.data|fromjson|.Content.parts[]?; .text?!=null))|.key]|last) as $last | .data.events[$last].data |= (fromjson | .Content.parts |= map(if .text?!=null then .text=$replacement else . end) | tojson)' "$source_file" > "$temp/$mutation.json"
  reason='final answer differs from actual tool report'
 fi
 if check "$temp/$mutation.json" > "$temp/$mutation.out" 2>&1; then echo "FAIL: $mutation report mutant escaped";exit 1;fi
 rg -Fq "$reason" "$temp/$mutation.out" || { cat "$temp/$mutation.out";echo 'FAIL: unrelated report mutation failure';exit 1; }
 printf 'PASS: report %s mutant rejected for its semantic reason\n' "$mutation"
done
check "$source_file" > "$temp/restored.json"
cmp "$temp/baseline.json" "$temp/restored.json"
printf 'PASS: original final report restored and unchanged\n'
