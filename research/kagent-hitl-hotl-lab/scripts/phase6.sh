#!/usr/bin/env bash
# Interactive negotiation shares the repair tier, not the HITL write identity.
permission_install() {
  assert_context; evidence_dir
  [[ -f "$RUNTIME/hotl-enabled.json" ]] || die 'Install the bounded repair tier first'
  hotl_stop
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/permission-agent.yaml"
  kubectl_read wait --for=condition=Ready agent/lab-permissions -n kagent --timeout=180s
  kubectl_read rollout status deployment/lab-permissions -n kagent --timeout=180s
  kubectl_read get deployment lab-permissions -n kagent -o json > "$EVIDENCE_DIR/permission-deployment.json"
  jq -e '.spec.template.metadata.labels.kagent == "lab-permissions" and .spec.template.spec.serviceAccountName == "lab-inspector" and
    ([.spec.template.spec.containers[].env[]|select(.name=="KAGENT_URL")|.value] == ["http://lab-runtime-gateway.kagent:8083"])' \
    "$EVIDENCE_DIR/permission-deployment.json" >/dev/null || die 'Interactive runtime isolation mismatch'
  kubectl_read get pods -l kagent=lab-permissions -n kagent -o json > "$EVIDENCE_DIR/permission-pods.json"
  jq -e '.items|length>0 and all(.[];
    all(.spec.volumes[]?; (.name|startswith("kube-api-access-")|not)) and
    all(.spec.volumes[]?.projected.sources[]?.serviceAccountToken?|select(.!=null); .audience=="kagent"))' \
    "$EVIDENCE_DIR/permission-pods.json" >/dev/null || die 'Interactive runtime API token isolation mismatch'
  PROBE_EXECUTOR=true PROBE_REPAIR=true verify_isolation
  jq -n --arg cluster "$(jq -r .cluster_uid "$RUNTIME/owner.json")" '{cluster_uid:$cluster}' > "$RUNTIME/permission-enabled.json"
  printf 'PASS: native interactive agent installed; all repair mandates remain revoked\n'
}

permission_debug() {
  assert_context; evidence_dir
  kubectl_read logs deployment/lab-permissions -n kagent --tail=120 > "$EVIDENCE_DIR/permission-agent.log"
  kubectl_read get pods -l kagent=lab-permissions -n kagent -o json > "$EVIDENCE_DIR/permission-pods.json"
  printf 'Private interactive-agent diagnostics captured\n'
}

verify_permission_evidence() {
  case "${CHOICE:-}" in One-time|Standing|Deny) ;; *) die 'Set CHOICE to One-time, Standing or Deny' ;; esac
  capture_session
  jq -e --arg choice "$CHOICE" --slurpfile tasks "$EVIDENCE_DIR/tasks-$SESSION.json" \
    -f "$LAB_DIR/scripts/verify-permission.jq" "$EVIDENCE_DIR/session-$SESSION.json" > "$EVIDENCE_DIR/permission-verified-$SESSION.json" || die 'Permission dialogue NOT PROVEN'
  cat "$EVIDENCE_DIR/permission-verified-$SESSION.json"
}

single_use_drill() {
  repair_state > /dev/null
  jq -e '. as $s | .mandates[.current_mandate_id] as $m |
    $s.stopped==false and $m.revoked==false and $m.max_uses==1 and $m.uses==1 and
    ($m.expires_at|sub("\\.[0-9]+Z$";"Z")|fromdateiso8601)>now+30 and
    any($s.operations[];.mandate_id==$m.id and .status=="VERIFIED")' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Requires a freshly verified single-use repair with >=30 seconds remaining'
  local mandate
  mandate=$(jq -r .current_mandate_id "$EVIDENCE_DIR/repair-ledger-latest.json")
  hotl_fault > "$EVIDENCE_DIR/permission-single-use-second-fault.json"
  OBSERVATION=single-use-drill-before repair_observe > /dev/null
  jq -n '{jsonrpc:"2.0",id:"single-use-inspect",method:"tools/call",params:{name:"inspect_repair",arguments:{namespace:"kagent-lab",name:"repair-once"}}}' > "$RUNTIME/repair-mcp-request.json"
  repair_request > "$EVIDENCE_DIR/permission-single-use-proposal.json"
  jq -e '.result.content[0].text|fromjson|.status=="PENDING" and (.operation_id|test("^[a-f0-9]{32}$"))' "$EVIDENCE_DIR/permission-single-use-proposal.json" >/dev/null || die 'Exact new operation not prepared'
  jq '.result.content[0].text|fromjson|{jsonrpc:"2.0",id:"single-use-execute",method:"tools/call",params:{name:"execute_repair",arguments:{operation_id:.operation_id,digest:.digest}}}' \
    "$EVIDENCE_DIR/permission-single-use-proposal.json" > "$RUNTIME/repair-mcp-request.json"
  repair_request > "$EVIDENCE_DIR/permission-single-use-denied.json"
  jq -e '.result.isError==true and (.result.content[0].text|fromjson|.error=="MANDATE_EXHAUSTED")' "$EVIDENCE_DIR/permission-single-use-denied.json" >/dev/null || die 'Single-use exhaustion NOT PROVEN'
  OBSERVATION=single-use-drill-after repair_observe > /dev/null
  jq -e --slurpfile before "$EVIDENCE_DIR/repair-observation-single-use-drill-before.json" \
    'def view: .observed|{deployment_uid,generation,spec_digest,template_digest,pdb_uid,pdb_digest,pods:([.pods[]|{uid,ready,fault_exit_23,deleting,phase}]|sort_by(.uid))}; view==($before[0]|view)' \
    "$EVIDENCE_DIR/repair-observation-single-use-drill-after.json" >/dev/null || die 'Denied drill state changed'
  repair_state > /dev/null
  jq -e --arg id "$mandate" '.current_mandate_id==$id and .mandates[$id].uses==1' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Denied drill consumed another use'
  printf 'PASS: fresh operation denied as MANDATE_EXHAUSTED before expiry; independent state/use count unchanged\n'
}
