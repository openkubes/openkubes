#!/usr/bin/env bash
# Operator-run negative calls bypass the UI workflow to test the actual boundary.

drill_proposal() {
  jq -n '{jsonrpc:"2.0",id:"boundary-drill",method:"tools/call",params:{name:"propose_change",arguments:{action:"set_ingress_backend",namespace:"kagent-lab",name:"lab-ingress",value:"healthy-alt"}}}' > "$RUNTIME/mcp-request.json"
  mcp_request > /dev/null
  jq -e '.result.isError == false' "$EVIDENCE_DIR/mcp-latest.json" >/dev/null || die 'Boundary drill proposal failed'
  jq '.result.content[0].text|fromjson' "$EVIDENCE_DIR/mcp-latest.json" > "$RUNTIME/drill-proposal.json"
  PROPOSAL=$(jq -r .id "$RUNTIME/drill-proposal.json")
  DIGEST=$(jq -r .digest "$RUNTIME/drill-proposal.json")
}

drill_execute_request() {
  jq '{jsonrpc:"2.0",id:"boundary-drill",method:"tools/call",params:{name:"execute_change",arguments:.execute_arguments}}' "$RUNTIME/drill-proposal.json" > "$RUNTIME/mcp-request.json"
}

drill_expect_denial() {
  local name=$1 prefix=$2
  mcp_request > /dev/null
  jq -e --arg prefix "$prefix" '.result.isError == true and (.result.content[0].text|fromjson|.error|startswith($prefix))' "$EVIDENCE_DIR/mcp-latest.json" >/dev/null || die "Boundary drill failed: $name"
  jq --arg name "$name" '{case:$name,result:"PASS",response:.}' "$EVIDENCE_DIR/mcp-latest.json" > "$EVIDENCE_DIR/negative-$name.json"
  printf 'PASS: live boundary denies %s\n' "$name"
}

boundary_drills() {
  assert_context; evidence_dir
  [[ -f "$RUNTIME/hitl-enabled.json" ]] || die 'Install and verify HITL first'
  ACTION=set_ingress_backend TARGET=lab-ingress OBSERVATION=boundary-before observe_change > /dev/null
  jq -e '.observed.value == "healthy"' "$EVIDENCE_DIR/observation-boundary-before.json" >/dev/null || die 'Run negative drills against the initial healthy backend'
  approval_state > /dev/null
  cp "$EVIDENCE_DIR/ledger-latest.json" "$EVIDENCE_DIR/boundary-ledger-before.json"

  drill_proposal; drill_execute_request
  drill_expect_denial missing-approval PERMISSION_REQUIRED

  # A valid one-time grant cannot be substituted with a digest or displayed diff.
  TTL_SECONDS=120 approval_decision approve > /dev/null
  jq '.params.arguments.digest = ("0" * 64)' "$RUNTIME/mcp-request.json" > "$RUNTIME/drill-mutant.json"
  mv "$RUNTIME/drill-mutant.json" "$RUNTIME/mcp-request.json"
  drill_expect_denial wrong-digest DIGEST_MISMATCH
  drill_execute_request
  jq '.params.arguments.namespace = "default"' "$RUNTIME/mcp-request.json" > "$RUNTIME/drill-mutant.json"
  mv "$RUNTIME/drill-mutant.json" "$RUNTIME/mcp-request.json"
  drill_expect_denial changed-displayed-scope DISPLAYED_CHANGE_MISMATCH
  APPROVAL=$(jq -r '.approval.id' "$EVIDENCE_DIR/last-operator-decision.json")
  approval_decision revoke > /dev/null
  drill_execute_request
  drill_expect_denial revoked-approval APPROVAL_INVALID_EXPIRED_REVOKED_OR_CONSUMED

  drill_proposal
  TTL_SECONDS=1 approval_decision approve > /dev/null
  sleep 2
  drill_execute_request
  drill_expect_denial expired-approval APPROVAL_INVALID_EXPIRED_REVOKED_OR_CONSUMED

  drill_proposal
  REASON='Operator rejected this boundary drill.' approval_decision reject > /dev/null
  drill_execute_request
  drill_expect_denial rejected-proposal 'PROPOSAL_REJECTED: Operator rejected this boundary drill.'

  jq -n '{jsonrpc:"2.0",id:"boundary-drill",method:"tools/call",params:{name:"propose_change",arguments:{action:"set_ingress_backend",namespace:"default",name:"lab-ingress",value:"healthy-alt"}}}' > "$RUNTIME/mcp-request.json"
  drill_expect_denial foreign-namespace 'SCOPE_DENIED: namespace'
  jq '.params.arguments.namespace="kagent-lab" | .params.arguments.name="foreign"' "$RUNTIME/mcp-request.json" > "$RUNTIME/drill-mutant.json"
  mv "$RUNTIME/drill-mutant.json" "$RUNTIME/mcp-request.json"
  drill_expect_denial foreign-resource 'SCOPE_DENIED: ingress action'

  # Attempt a standing decision through the actual operator API, not a UI switch.
  drill_proposal; operator_header
  jq -n --arg id "$PROPOSAL" --arg digest "$DIGEST" '{proposal_id:$id,digest:$digest,decision:"approve",mode:"standing",ttl_seconds:120}' > "$RUNTIME/operator-request.json"
  open_forward deployment/lab-executor kagent-execution 9090
  local status
  status=$(curl -sS --connect-timeout 3 --max-time 20 -o "$EVIDENCE_DIR/negative-standing-decision.json" -w '%{http_code}' \
    -H "@$RUNTIME/operator-header" -H 'Content-Type: application/json' --data-binary "@$RUNTIME/operator-request.json" "$FORWARD_BASE/decision")
  close_forward
  [[ "$status" == 409 ]] && jq -e '.error == "FRESH_ONE_TIME_APPROVAL_REQUIRED"' "$EVIDENCE_DIR/negative-standing-decision.json" >/dev/null || die 'Standing decision unexpectedly accepted for HITL'
  printf 'PASS: live boundary denies standing authority for critical HITL\n'

  ACTION=set_ingress_backend TARGET=lab-ingress OBSERVATION=boundary-after observe_change > /dev/null
  approval_state > /dev/null
  jq -e -n --slurpfile b "$EVIDENCE_DIR/observation-boundary-before.json" --slurpfile a "$EVIDENCE_DIR/observation-boundary-after.json" \
    --slurpfile lb "$EVIDENCE_DIR/boundary-ledger-before.json" --slurpfile la "$EVIDENCE_DIR/ledger-latest.json" '
    $b[0].observed == $a[0].observed and
    ([$lb[0].events[]?|select(.kind=="AUTHORIZED_INTENT")]|length) == ([$la[0].events[]?|select(.kind=="AUTHORIZED_INTENT")]|length)' >/dev/null || die 'Negative drills changed the target or reserved a mutation'
  printf 'PASS: independent before/after and ledger prove no mutation in all negative drills\n'
}
