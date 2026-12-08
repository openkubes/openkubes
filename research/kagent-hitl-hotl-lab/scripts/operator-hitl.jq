# Correlate the single native confirmation with our own baseline and the
# independently stored proposal. A model-supplied ID alone proves nothing.
($ledger[0]) as $ledger
| select(.id == $case.task and .contextId == $case.session and .status.state == "input-required")
| .status.message
| select(.taskId == $case.task and .contextId == $case.session and .role == "agent")
| [.parts[] | select(.kind == "data" and .data.name == "adk_request_confirmation")]
| select(length == 1)
| .[0].data.args
| select(.toolConfirmation.confirmed == false and .toolConfirmation.payload == null)
| .originalFunctionCall
| select(.name == "execute_change" and (.id | test("^[a-zA-Z0-9_-]{1,128}$")))
| . as $call
| $ledger.proposals[$call.args.proposal_id] as $proposal
| select($proposal.risk == "HITL" and $proposal.status == "PENDING" and
    ($proposal.id | test("^[a-f0-9]{32}$")) and ($proposal.digest | test("^[a-f0-9]{64}$")) and
    any($ledger.events[]?; .proposal_id == $proposal.id and .kind == "DENIED") == false and
    (if $case.mode=="prompt" then
      ($proposal.created_at|sub("\\.[0-9]+Z$";"Z")|fromdateiso8601)>=($case.started|fromdateiso8601)
     else ($proposal.before | del(.resource_version)) == ($case.before | del(.resource_version)) end) and
    ($proposal.expires_at | sub("\\.[0-9]+Z$";"Z") | fromdateiso8601) > now)
| {action:$proposal.change.action, namespace:$proposal.change.namespace, name:$proposal.change.name,
    value:(($proposal.change.replicas // $proposal.change.backend // $proposal.change.parameter) | tostring)} as $change
| select(($case.incident_id == null) or ($change.name == $case.target and $change.namespace == "kagent-lab" and
    $proposal.before.uid == $case.target_uid and $change.action != "set_ingress_backend"))
| select(($case.mode=="prompt" or $change == $case.change) and
    $call.args == ($change + {proposal_id:$proposal.id,digest:$proposal.digest}))
| {proposal:$proposal,tool_call_id:$call.id}
