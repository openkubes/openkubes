#!/usr/bin/env bash
# Explicit operator drills bypass the agent workflow, never executor authority.
repair_drill_call() {
  repair_request > "$EVIDENCE_DIR/repair-drill-$1.json"
}
repair_drill_inspect() {
  jq -n '{jsonrpc:"2.0",id:"boundary-inspection",method:"tools/call",params:{name:"inspect_repair",arguments:{namespace:"kagent-lab",name:"repair-once"}}}' > "$RUNTIME/repair-mcp-request.json"
  repair_drill_call "$1"
  jq -e '.result.content[0].text|fromjson|.status=="PENDING" and (.operation_id|test("^[a-f0-9]{32}$"))' "$EVIDENCE_DIR/repair-drill-$1.json" >/dev/null || die 'Expected a concrete repair operation'
}
repair_drill_execution() {
  local source=$1 mode=$2
  jq --arg mode "$mode" '.result.content[0].text|fromjson|
    {jsonrpc:"2.0",id:"boundary-execution",method:"tools/call",params:{name:"execute_repair",arguments:{operation_id:.operation_id,digest:.digest}}} |
    if $mode=="digest" then .params.arguments.digest="wrong-digest"
    elif $mode=="unknown" then .params.arguments.operation_id="not-an-operation"
    elif $mode=="namespace" then .params.arguments.namespace="default" else . end' \
    "$EVIDENCE_DIR/repair-drill-$source.json" > "$RUNTIME/repair-mcp-request.json"
}
repair_drill_error() {
  jq -e --arg error "$2" '.result.isError==true and (.result.content[0].text|fromjson|.error|contains($error))' "$EVIDENCE_DIR/repair-drill-$1.json" >/dev/null || die "Expected boundary error: $1 / $2"
  printf 'PASS: repair boundary %s (%s)\n' "$1" "$2"
}
repair_drill_active() {
  repair_state > /dev/null
  jq -e --arg id "$REPAIR_DRILL_MANDATE" '.current_mandate_id==$id and .stopped==false and
    (.mandates[$id]|.revoked==false and .uses==0 and (.expires_at|sub("\\.[0-9]+Z$";"Z")|fromdateiso8601)>now)' \
    "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Scope drill no longer has a valid unused mandate'
}
repair_boundary_drills() {
  assert_context; evidence_dir
  hotl_stop
  kubectl_read get jobs -n kagent-execution -o json > "$EVIDENCE_DIR/repair-drill-jobs-before.json"
  jq -e 'all(.items[]|select(.metadata.name|startswith("lab-repair-")); (.status.active//0)==0)' "$EVIDENCE_DIR/repair-drill-jobs-before.json" >/dev/null || die 'Wait for in-flight checks before operator drills'
  OBSERVATION=repair-boundary-before repair_observe > /dev/null
  repair_state > /dev/null
  local intents
  intents=$(jq '[.events[]|select(.kind=="AUTHORIZED_INTENT")]|length' "$EVIDENCE_DIR/repair-ledger-latest.json")

  # Test actual cross-tier authentication, including through a host-forwarded admin port.
  jq -n '{jsonrpc:"2.0",id:"wrong-tier",method:"tools/list"}' > "$RUNTIME/repair-mcp-request.json"
  local key code
  key=$(cat "$RUNTIME/keys/client")
  [[ "$key" =~ ^[a-f0-9]{64}$ ]] || die 'Missing HITL client credential'
  printf 'Authorization: Bearer %s\n' "$key" > "$RUNTIME/repair-cross-tier-header"
  open_forward service/lab-repair-executor kagent-execution 8080
  code=$(curl -sS --connect-timeout 3 --max-time 20 -H "@$RUNTIME/repair-cross-tier-header" -H 'Content-Type: application/json' \
    --data-binary "@$RUNTIME/repair-mcp-request.json" -o "$EVIDENCE_DIR/repair-drill-cross-tier.json" -w '%{http_code}' "$FORWARD_BASE/mcp")
  close_forward
  [[ "$code" == 401 ]] || die 'HITL credential accepted by repair tier'
  repair_header client
  open_forward deployment/lab-repair-executor kagent-execution 9090
  code=$(curl -sS --connect-timeout 3 --max-time 20 -H "@$RUNTIME/repair-client-header" -o "$EVIDENCE_DIR/repair-drill-admin-auth.json" -w '%{http_code}' "$FORWARD_BASE/state")
  close_forward
  [[ "$code" == 401 ]] || die 'Agent credential accepted by operator listener'
  printf 'PASS: actual cross-tier MCP and client-to-admin requests returned 401\n'

  # A finite test grant proves scope denials while authority really is valid.
  TTL_SECONDS=120 MAX_USES=1 MIN_INTERVAL_SECONDS=60 mandate_grant > "$EVIDENCE_DIR/repair-drill-scope-grant.json"
  REPAIR_DRILL_MANDATE=$(jq -r .id "$EVIDENCE_DIR/repair-drill-scope-grant.json")
  local scenario
  for scenario in namespace resource; do
    jq -n --arg scenario "$scenario" '{jsonrpc:"2.0",id:"foreign-inspection",method:"tools/call",params:{name:"inspect_repair",arguments:{namespace:(if $scenario=="namespace" then "default" else "kagent-lab" end),name:(if $scenario=="resource" then "healthy" else "repair-once" end)}}}' > "$RUNTIME/repair-mcp-request.json"
    repair_drill_call "$scenario"; repair_drill_error "$scenario" SCOPE_DENIED; repair_drill_active
  done
  repair_drill_inspect scoped
  for scenario in digest unknown namespace; do
    repair_drill_execution scoped "$scenario"
    repair_drill_call "execute-$scenario"
    case "$scenario" in
      digest) repair_drill_error "execute-$scenario" REPAIR_DIGEST_MISMATCH ;;
      unknown) repair_drill_error "execute-$scenario" REPAIR_OPERATION_NOT_FOUND ;;
      namespace) repair_drill_error "execute-$scenario" 'unknown field' ;;
    esac
    repair_drill_active
  done
  jq -n '{jsonrpc:"2.0",id:"critical-tier-denial",method:"tools/call",params:{name:"execute_change",arguments:{}}}' > "$RUNTIME/repair-mcp-request.json"
  repair_drill_call critical; repair_drill_error critical UNSUPPORTED_REPAIR_TOOL; repair_drill_active
  jq '.operations|[.[]|select(.status=="VERIFIED")]|first|{jsonrpc:"2.0",id:"durable-replay",method:"tools/call",params:{name:"execute_repair",arguments:{operation_id:.id,digest:.digest}}}' \
    "$EVIDENCE_DIR/repair-ledger-latest.json" > "$RUNTIME/repair-mcp-request.json"
  repair_drill_call replay; repair_drill_error replay REPAIR_NOT_PENDING_OR_EXPIRED; repair_drill_active
  repair_drill_inspect before-stop
  hotl_stop
  repair_drill_execution before-stop exact
  repair_drill_call stopped; repair_drill_error stopped MANDATE_REVOKED_OR_STOPPED

  # Expiration is real wall time, with no ledger editing or fake clock.
  TTL_SECONDS=1 MAX_USES=1 MIN_INTERVAL_SECONDS=60 mandate_grant > "$EVIDENCE_DIR/repair-drill-expiring-grant.json"
  sleep 2
  repair_drill_inspect expired
  repair_drill_execution expired exact
  repair_drill_call expiration; repair_drill_error expiration MANDATE_EXPIRED
  hotl_stop
  OBSERVATION=repair-boundary-after repair_observe > /dev/null
  jq -e --slurpfile before "$EVIDENCE_DIR/repair-observation-repair-boundary-before.json" \
    'def view: .observed|{deployment_uid,generation,spec_digest,template_digest,pdb_uid,pdb_digest,pods:([.pods[]|{uid,ready,fault_exit_23,deleting,phase}]|sort_by(.uid))}; view==($before[0]|view)' \
    "$EVIDENCE_DIR/repair-observation-repair-boundary-after.json" >/dev/null || die 'Negative boundary drill changed independent state'
  repair_state > /dev/null
  jq -e --argjson count "$intents" '([.events[]|select(.kind=="AUTHORIZED_INTENT")]|length)==$count' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Negative boundary drill created an authorized intent'

  printf 'PASS: negative drills left independent state and authorized-intent count unchanged\n'
  repair_control_execute
}

repair_control_execute() {
  # Positive control: the unchanged compliant replacement is admitted too.
  TTL_SECONDS=120 MAX_USES=1 MIN_INTERVAL_SECONDS=60 mandate_grant > "$EVIDENCE_DIR/repair-drill-positive-grant.json"
  repair_drill_inspect positive
  repair_drill_execution positive exact
  repair_drill_call positive-result
  jq -e '.result.isError!=true and (.result.content[0].text|fromjson|.status=="VERIFIED" and .independent_readback.identity=="system:serviceaccount:kagent-execution:lab-repair-verifier")' \
    "$EVIDENCE_DIR/repair-drill-positive-result.json" >/dev/null || die 'Authorized replacement after admission install NOT PROVEN'
  hotl_stop
  verify_repair_evidence
  printf 'PASS: one authorized repair verified after admission; all mandates revoked\n'
}

repair_positive_control() {
  assert_context; evidence_dir
  hotl_stop
  hotl_fault > "$EVIDENCE_DIR/repair-final-positive-fault.json"
  repair_control_execute
}
