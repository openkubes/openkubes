#!/usr/bin/env bash
# Historical diagnosis contract exercised by tests/operator-hitl.sh.
operator_hitl_inspect_target() (
  local name=$1 key
  key=$(cat "$RUNTIME/keys/diagnose")
  [[ "$key" =~ ^[a-f0-9]{64}$ ]] || die 'Invalid diagnostic credential'
  open_forward service/lab-executor kagent-execution 8080
  jq -n --arg name "$name" '{jsonrpc:"2.0",id:"inspect-incident",method:"tools/call",
    params:{name:"inspect_deployment",arguments:{name:$name}}}' |
    curl -fsS --noproxy '*' --connect-timeout 2 --max-time 20 \
      -H @<(printf 'Authorization: Bearer %s\n' "$key") -H 'Content-Type: application/json' \
      --data-binary @- "$FORWARD_BASE/diagnose" |
    jq -ce --arg name "$name" '.result | select(.isError==false) |
      .content[0].text | fromjson | select(.name==$name)'
)
