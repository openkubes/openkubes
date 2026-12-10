#!/usr/bin/env bash
# Explicit operator drills bypass the agent workflow, never executor authority.
# Step 9b (D11): the engine's detector is the only writer. The agent reads
# (inspect_repair); every write tool is refused. Drills prove that refusals,
# stop and expiry leave the independently observed state unchanged.
repair_drill_call() {
  repair_request > "$EVIDENCE_DIR/repair-drill-$1.json"
}
repair_drill_tool() {
  jq -n --arg tool "$1" --argjson args "$2" '{jsonrpc:"2.0",id:"boundary",method:"tools/call",params:{name:$tool,arguments:$args}}' > "$RUNTIME/repair-mcp-request.json"
}
repair_drill_error() {
  jq -e --arg error "$2" '.result.isError==true and (.result.content[0].text|(fromjson? // {error:.})|.error|contains($error))' "$EVIDENCE_DIR/repair-drill-$1.json" >/dev/null || die "Expected boundary error: $1 / $2"
  printf 'PASS: repair boundary %s (%s)\n' "$1" "$2"
}
repair_drill_active() {
  repair_state > /dev/null
  jq -e --arg id "$REPAIR_DRILL_MANDATE" '.current_mandate_id==$id and .stopped==false and
    (.mandates[$id]|.status=="ACTIVE" and .uses==0 and (.expires_at|sub("\\.[0-9]+Z$";"Z")|fromdateiso8601)>now)' \
    "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Scope drill no longer has a valid unused mandate'
}
repair_drill_unchanged() {
  # Two independent observations of the fixture: identical intent and Pods.
  OBSERVATION="$1-after" repair_observe > /dev/null
  jq -e --slurpfile before "$EVIDENCE_DIR/repair-observation-$1-before.json" \
    'def view: .observed|{deployment_uid,generation,spec_digest,template_digest,pdb_uid,pdb_digest,pods:([.pods[]|{uid,ready,fault_exit_23,deleting,phase}]|sort_by(.uid))}; view==($before[0]|view)' \
    "$EVIDENCE_DIR/repair-observation-$1-after.json" >/dev/null || die "Drill $1 changed independent state"
}
repair_intents() {
  repair_state > /dev/null
  jq '[.events[]|select(.kind=="AUTHORIZED_INTENT")]|length' "$EVIDENCE_DIR/repair-ledger-latest.json"
}
# Polls the private ledger until the detector's operation under the mandate
# is VERIFIED by the witness; UNVERIFIED or timeout is NOT PROVEN.
repair_wait_verified() {
  local mandate=$1 deadline=$((SECONDS + ${REPAIR_WAIT_SECONDS:-240}))
  while ((SECONDS < deadline)); do
    repair_state > /dev/null
    if jq -e --arg m "$mandate" 'any(.operations[];.mandate_id==$m and .status=="VERIFIED")' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null; then
      return 0
    fi
    jq -e --arg m "$mandate" 'any(.operations[];.mandate_id==$m and (.status=="UNVERIFIED" or .status=="UNKNOWN"))' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null &&
      die "Detector repair under $mandate ended UNVERIFIED/UNKNOWN"
    sleep 5
  done
  die "No witness-verified detector repair under $mandate within the wait"
}

repair_boundary_drills() {
  assert_context; evidence_dir
  hotl_stop
  kubectl_read get jobs -n kagent-execution -o json > "$EVIDENCE_DIR/repair-drill-jobs-before.json"
  jq -e 'all(.items[]|select(.metadata.name|startswith("lab-repair-")); (.status.active//0)==0)' "$EVIDENCE_DIR/repair-drill-jobs-before.json" >/dev/null || die 'Wait for in-flight checks before operator drills'
  OBSERVATION=repair-boundary-before repair_observe > /dev/null
  jq -e '.observed|(.pods|length)>=2 and all(.pods[];.ready and (.fault_exit_23|not))' "$EVIDENCE_DIR/repair-observation-repair-boundary-before.json" >/dev/null ||
    die 'Boundary drills need a healthy repair-once (make demo-workloads)'
  local intents
  intents=$(repair_intents)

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

  # The agent's tool list is exactly the read tool.
  jq -n '{jsonrpc:"2.0",id:"tools",method:"tools/list"}' > "$RUNTIME/repair-mcp-request.json"
  repair_drill_call tools
  jq -e '[.result.tools[].name]==["inspect_repair"]' "$EVIDENCE_DIR/repair-drill-tools.json" >/dev/null || die 'Agent sees more than inspect_repair'
  printf 'PASS: the agent is offered only inspect_repair\n'

  # Grant refusals are made by the engine before any mandate exists.
  local body
  for body in '{"ttl_seconds":3601,"max_uses":1,"min_interval_seconds":60}' '{"ttl_seconds":60,"max_uses":11,"min_interval_seconds":60}' \
              '{"ttl_seconds":60,"max_uses":1,"min_interval_seconds":59}'; do
    if TTL_SECONDS=$(jq .ttl_seconds <<< "$body") MAX_USES=$(jq .max_uses <<< "$body") MIN_INTERVAL_SECONDS=$(jq .min_interval_seconds <<< "$body") \
      mandate_grant > "$EVIDENCE_DIR/repair-drill-limits.json" 2>/dev/null; then die "Grant beyond limits accepted: $body"; fi
    jq -e '.error=="MANDATE_LIMITS_DENIED"' "$EVIDENCE_DIR/repair-drill-limits.json" >/dev/null || die "Unexpected limit refusal: $body"
  done
  if REPAIR_BINDING=$(printf '0%.0s' {1..64}) TTL_SECONDS=60 MAX_USES=1 mandate_grant > "$EVIDENCE_DIR/repair-drill-stale.json" 2>/dev/null; then
    die 'Grant against a stale review accepted'
  fi
  jq -e '.error|startswith("MANDATE_REVIEW_CHANGED")' "$EVIDENCE_DIR/repair-drill-stale.json" >/dev/null || die 'Unexpected stale-review refusal'
  repair_state > /dev/null
  jq -e '.stopped and all(.mandates[];.status!="ACTIVE")' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'A refused grant left an active mandate'
  printf 'PASS: grants beyond TTL/use/interval limits or against a stale review were refused\n'

  # A finite test grant proves scope denials while authority really is valid.
  TTL_SECONDS=120 MAX_USES=1 MIN_INTERVAL_SECONDS=60 mandate_grant > "$EVIDENCE_DIR/repair-drill-scope-grant.json"
  REPAIR_DRILL_MANDATE=$(jq -r .id "$EVIDENCE_DIR/repair-drill-scope-grant.json")
  repair_drill_tool inspect_repair '{"namespace":"default","name":"repair-once"}'; repair_drill_call namespace; repair_drill_error namespace SCOPE_DENIED; repair_drill_active
  repair_drill_tool inspect_repair '{"namespace":"kagent-lab","name":"healthy"}'; repair_drill_call resource; repair_drill_error resource SCOPE_DENIED; repair_drill_active
  local tool
  for tool in execute_repair propose_rollout_restore execute_change; do
    repair_drill_tool "$tool" '{"operation_id":"00000000000000000000000000000000","digest":"0000000000000000000000000000000000000000000000000000000000000000"}'
    repair_drill_call "$tool"; repair_drill_error "$tool" UNSUPPORTED_REPAIR_TOOL; repair_drill_active
  done
  repair_drill_tool inspect_repair '{"namespace":"kagent-lab","name":"selected"}'; repair_drill_call inspect
  jq -e '.result.isError!=true and (.result.content[0].text|fromjson|.status=="HEALTHY")' "$EVIDENCE_DIR/repair-drill-inspect.json" >/dev/null || die 'Healthy inspection under a mandate failed'
  hotl_stop
  repair_drill_tool inspect_repair '{"namespace":"kagent-lab","name":"selected"}'; repair_drill_call stopped; repair_drill_error stopped NO_ACTIVE_MANDATE

  # Stop: a fault after revocation is not repaired, for longer than one interval.
  hotl_fault > "$EVIDENCE_DIR/repair-drill-stop-fault.json"
  sleep 75
  OBSERVATION=repair-stop-before repair_observe > /dev/null
  sleep 15
  repair_drill_unchanged repair-stop
  printf 'PASS: no repair after stop (a fault stayed unrepaired across a full interval)\n'

  # Expiration is real wall time, with no ledger editing or fake clock. The
  # faulted fixture blocks a fresh grant, so restore it first.
  kubectl_mutate rollout restart deployment/repair-once -n kagent-lab
  kubectl_read rollout status deployment/repair-once -n kagent-lab --timeout=180s
  sleep 5
  # The store's shortest mandate is 60 s; the fault comes after it expired.
  TTL_SECONDS=60 MAX_USES=1 MIN_INTERVAL_SECONDS=60 mandate_grant > "$EVIDENCE_DIR/repair-drill-expiring-grant.json"
  sleep 65
  hotl_fault > "$EVIDENCE_DIR/repair-drill-expiry-fault.json"
  sleep 20
  OBSERVATION=repair-expiry-before repair_observe > /dev/null
  sleep 15
  repair_drill_unchanged repair-expiry
  repair_state > /dev/null
  jq -e --arg id "$(jq -r .id "$EVIDENCE_DIR/repair-drill-expiring-grant.json")" '.stopped and .mandates[$id].revoked and .mandates[$id].uses==0' \
    "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Expired mandate still live or used'
  printf 'PASS: an expired mandate authorized nothing\n'
  hotl_stop
  [[ "$(repair_intents)" == "$intents" ]] || die 'Negative boundary drill created an authorized intent'

  printf 'PASS: negative drills left independent state and authorized-intent count unchanged\n'
  kubectl_mutate rollout restart deployment/repair-once -n kagent-lab
  kubectl_read rollout status deployment/repair-once -n kagent-lab --timeout=180s
  sleep 5
  repair_control_execute
}

repair_control_execute() {
  # Positive control: one single-use grant, one fault, one detector repair,
  # verified by the separate signing witness.
  TTL_SECONDS=600 MAX_USES=1 MIN_INTERVAL_SECONDS=60 mandate_grant > "$EVIDENCE_DIR/repair-drill-positive-grant.json"
  local mandate
  mandate=$(jq -er '.id|select(test("^[a-f0-9]{32}$"))' "$EVIDENCE_DIR/repair-drill-positive-grant.json")
  hotl_fault > "$EVIDENCE_DIR/repair-drill-positive-fault.json"
  repair_wait_verified "$mandate"
  jq -e --arg m "$mandate" '.mandates[$m]|.uses==1 and .status=="EXHAUSTED"' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Single-use mandate not exhausted'
  EXPECT=verified verify_repair_evidence
  printf 'PASS: one detector repair verified by the witness; single-use mandate exhausted\n'
}

repair_positive_control() {
  assert_context; evidence_dir
  hotl_stop
  repair_control_execute
  hotl_stop
}
