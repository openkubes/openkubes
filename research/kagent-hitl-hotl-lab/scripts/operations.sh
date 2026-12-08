#!/usr/bin/env bash
# The host verifies cluster identity and impersonates a namespace-scoped read-only account.
operations_observe() {
  assert_context
  kubectl_read --as=system:serviceaccount:kagent-lab:lab-ops-observer --request-timeout=8s \
    get deployments.apps,replicasets.apps,pods,events -n kagent-lab -o json |
    jq -ce -f "$LAB_DIR/scripts/operations.jq"
}

operations_analyze() {
  local name=${OPERATIONS_DEPLOYMENT:-}
  [[ "$name" =~ ^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$ ]] || die 'Invalid incident deployment'
  jq -n --arg name "$name" --arg id "$(uuidgen | tr '[:upper:]' '[:lower:]')" '
    {jsonrpc:"2.0",id:$id,method:"message/send",params:{configuration:{blocking:true},
      message:{kind:"message",messageId:$id,role:"user",parts:[{kind:"text",
        text:("Investigate deployment " + $name + " in kagent-lab with live evidence.") }]}}}' |
    operations_agent_rpc
}

operations_agent_rpc() (
  assert_context
  open_forward service/kagent-controller kagent 8083
  curl -fsS --noproxy '*' --connect-timeout 2 --max-time 100 -H 'Content-Type: application/json' \
    --data-binary @- "$FORWARD_BASE/api/a2a/kagent/lab-incident" |
    jq -ce 'select(.error == null and .result.status.state=="completed") |
      {report: ([(.result.artifacts[]?.parts[]?, .result.status.message.parts[]?) |
          select(.kind=="text") | .text] | unique | join("\n") | .[0:4000])} | select(.report != "")'
)
