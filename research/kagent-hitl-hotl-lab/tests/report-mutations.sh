#!/usr/bin/env bash
# Mutate copies of actual captured evidence, never live policy or original traces.
set -euo pipefail
umask 077
root=$1 session=$2 tool=$3 checker=$4 adapter=${5:-}
source_file="$root/session-$session.json"
task_file="$root/tasks-$session.json"
temp=$(mktemp -d "$root/report-mutants.XXXXXX")
check() {
 local source=$1
 if [[ -n "$adapter" ]]; then
  jq -e -f "$adapter" "$source" > "$temp/adapted-check.json" || return
  source="$temp/adapted-check.json"
 fi
 jq -e --arg tool "$tool" --slurpfile tasks "$task_file" -f "$checker" "$source"
}
check "$source_file" > "$temp/baseline.json"
original_report=$(jq -er '.final_response' "$temp/baseline.json")
mutations=(status replicas source-id); [[ -z "$adapter" ]] || mutations+=(duplicate extra-field prose); [[ "$adapter" != */adapt-final-report-raw-json.jq ]] || mutations+=(fence); for mutation in "${mutations[@]}"; do
 if [[ "$mutation" == source-id ]]; then
  jq --arg tool "$tool" '.data.events |= map(.data |= (fromjson | .Content.parts |= map(if .functionResponse.name?==$tool then .functionResponse.id="unbound-response" else . end) | tojson))' "$source_file" > "$temp/$mutation.json"
  reason='missing unique final source read or incomplete native task'
 elif [[ "$mutation" == duplicate || "$mutation" == extra-field || "$mutation" == prose || "$mutation" == fence ]]; then
  jq -e -f "$adapter" "$source_file" > "$temp/good-adapted.json"
  jq --arg mutation "$mutation" '([.data.events|to_entries[]|select((.value.data|fromjson|.Content.role)=="model" and any(.value.data|fromjson|.Content.parts[]?; .text?!=null))|.key]|last) as $last | .data.events[$last].data |= (fromjson | .Content.parts |= map(if .text?!=null then .text=(if $mutation=="duplicate" then "{\"final_report\":\"wrong\",\"final_report\":"+(.text|tojson)+"}" elif $mutation=="fence" then "```json\n"+({final_report:.text}|tojson)+"\n```" elif $mutation=="extra-field" then ({final_report:.text,extra:true}|tojson) else "Extra prose: "+({final_report:.text}|tojson) end) else . end) | tojson)' "$temp/good-adapted.json" > "$temp/$mutation.json"
  reason='invalid single-field JSON report envelope'
 else
  if [[ "$mutation" == status ]]; then
   replacement=$(jq -nr --arg report "$original_report" '$report|sub("(?<label>(Proposal|Operation) status: )[A-Z_]+";"\(.label)FORGED_VERIFIED")')
   [[ "$replacement" != "$original_report" ]] || { echo 'FAIL: status mutation did not change the report';exit 1; }
  else
   replacement=$(jq -nr --arg report "$original_report" 'if ($report|test("Deployment desired replicas: [0-9]+")) then $report|sub("(?<label>Deployment desired replicas: )[0-9]+";"\(.label)999") else $report+"\nDeployment desired replicas: 999." end')
  fi
  jq --arg replacement "$replacement" --arg adapter "$adapter" '([.data.events|to_entries[]|select((.value.data|fromjson|.Content.role)=="model" and any(.value.data|fromjson|.Content.parts[]?; .text?!=null))|.key]|last) as $last | .data.events[$last].data |= (fromjson | .Content.parts |= map(if .text?!=null then .text=(if $adapter!="" then {final_report:$replacement}|tojson else $replacement end) else . end) | tojson)' "$source_file" > "$temp/$mutation.json"
  reason='final answer differs from actual tool report'
 fi
 if check "$temp/$mutation.json" > "$temp/$mutation.out" 2>&1; then echo "FAIL: $mutation report mutant escaped";exit 1;fi
 rg -Fq "$reason" "$temp/$mutation.out" || { cat "$temp/$mutation.out";echo 'FAIL: unrelated report mutation failure';exit 1; }
 printf 'PASS: report %s mutant rejected for its semantic reason\n' "$mutation"
done
check "$source_file" > "$temp/restored.json"
cmp "$temp/baseline.json" "$temp/restored.json"
printf 'PASS: original final report restored and unchanged\n'
