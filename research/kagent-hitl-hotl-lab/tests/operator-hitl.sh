#!/usr/bin/env bash
set -euo pipefail
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)
TEMP=$(mktemp -d)
trap 'rm -rf "$TEMP"' EXIT

jq -n '
  {proposal_id:("a"*32),digest:("b"*64),action:"set_deployment_replicas",
    namespace:"kagent-lab",name:"healthy",value:"2"} as $args |
  {id:"task",contextId:"session",status:{state:"input-required",message:{
    taskId:"task",contextId:"session",role:"agent",parts:[
      {kind:"data",data:{name:"adk_request_confirmation",args:{
        toolConfirmation:{confirmed:false,payload:null},
        originalFunctionCall:{id:"tool",name:"execute_change",args:$args}}}}]}}}
' > "$TEMP/task.json"
jq -n '
  {task:"task",session:"session",before:{generation:1,value:1},
    change:{action:"set_deployment_replicas",namespace:"kagent-lab",name:"healthy",value:"2"}}
' > "$TEMP/case.json"
jq -n --slurpfile run "$TEMP/case.json" '
  ("a"*32) as $id |
  {proposals:{($id):{id:$id,digest:("b"*64),risk:"HITL",status:"PENDING",
    expires_at:((now+300)|todateiso8601),before:$run[0].before,
    change:{action:"set_deployment_replicas",namespace:"kagent-lab",name:"healthy",replicas:2}}},events:[]}
' > "$TEMP/ledger.json"

match() {
  jq -e --argjson case "$(cat "$TEMP/case.json")" --slurpfile ledger "$TEMP/ledger.json" \
    -f "$ROOT/scripts/operator-hitl.jq"
}
match < "$TEMP/task.json" > /dev/null
for mutation in '.id="other-task"' \
  '.contextId="other-session"' \
  '.status.state="completed"' \
  '.status.message.parts += .status.message.parts' \
  '.status.message.parts[0].data.args.originalFunctionCall.name="get_proposal"' \
  '.status.message.parts[0].data.args.originalFunctionCall.args.value="1"' \
  '.status.message.parts[0].data.args.originalFunctionCall.args.digest=("c"*64)'; do
  jq "$mutation" "$TEMP/task.json" > "$TEMP/mutant.json"
  if match < "$TEMP/mutant.json" > /dev/null; then
    printf 'FAIL: unmatched native request accepted (%s)\n' "$mutation" >&2
    exit 1
  fi
done
jq '.proposals[].before.generation=2' "$TEMP/ledger.json" > "$TEMP/changed.json"
mv "$TEMP/changed.json" "$TEMP/ledger.json"
if match < "$TEMP/task.json" > /dev/null; then
  printf 'FAIL: proposal with changed baseline accepted\n' >&2
  exit 1
fi
printf 'PASS: one pending native call bound to the exact independent proposal and baseline\n'

(
  source "$ROOT/scripts/operator-hitl.sh"
  RUNTIME="$TEMP"
  mkdir "$RUNTIME/keys"
  printf '%064d\n' 0 > "$RUNTIME/keys/diagnose"
  open_forward() { FORWARD_BASE=http://127.0.0.1:2000; }
  curl() {
    jq -e '.params == {name:"inspect_deployment",arguments:{name:"crashloop"}}' >/dev/null
    jq -n --arg name "$REPLY_TARGET" '{result:{isError:false,content:[
      {text:({name:$name,desired:2,ready:0}|tojson)}]}}'
  }
  REPLY_TARGET=crashloop operator_hitl_inspect_target crashloop | jq -e '.ready==0' >/dev/null
  if REPLY_TARGET=kagent-lab operator_hitl_inspect_target crashloop >/dev/null; then
    printf 'FAIL: accepted diagnostic evidence for the wrong Deployment\n' >&2
    exit 1
  fi
)
printf 'PASS: incident diagnosis uses the exact Deployment name and rejects mismatched evidence\n'
