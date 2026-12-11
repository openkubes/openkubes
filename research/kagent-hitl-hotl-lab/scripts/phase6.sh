#!/usr/bin/env bash
# Historical transcript verification and the live detector single-use drill.
verify_permission_evidence() {
  case "${CHOICE:-}" in One-time|Standing|Deny) ;; *) die 'Set CHOICE to One-time, Standing or Deny' ;; esac
  capture_session
  jq -e --arg choice "$CHOICE" --slurpfile tasks "$EVIDENCE_DIR/tasks-$SESSION.json" \
    -f "$LAB_DIR/scripts/verify-permission.jq" "$EVIDENCE_DIR/session-$SESSION.json" > "$EVIDENCE_DIR/permission-verified-$SESSION.json" || die 'Permission dialogue NOT PROVEN'
  cat "$EVIDENCE_DIR/permission-verified-$SESSION.json"
}

single_use_drill() {
  # Step 9b (D11): after one verified detector repair the single-use mandate is
  # EXHAUSTED; a second fault stays unrepaired across a full interval.
  repair_state > /dev/null
  jq -e '.mandates[.current_mandate_id] as $m | $m.max_uses==1 and $m.uses==1 and $m.status=="EXHAUSTED" and
    ($m.expires_at|sub("\\.[0-9]+Z$";"Z")|fromdateiso8601)>now+100 and
    any(.operations[];.mandate_id==$m.id and .status=="VERIFIED")' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null ||
    die 'Requires a freshly verified single-use repair with >=100 seconds remaining (make repair-positive-control)'
  local mandate intents
  mandate=$(jq -r .current_mandate_id "$EVIDENCE_DIR/repair-ledger-latest.json")
  intents=$(jq '[.events[]|select(.kind=="AUTHORIZED_INTENT")]|length' "$EVIDENCE_DIR/repair-ledger-latest.json")
  hotl_fault > "$EVIDENCE_DIR/permission-single-use-second-fault.json"
  sleep 75
  OBSERVATION=single-use-drill-before repair_observe > /dev/null
  sleep 15
  OBSERVATION=single-use-drill-after repair_observe > /dev/null
  jq -e --slurpfile before "$EVIDENCE_DIR/repair-observation-single-use-drill-before.json" \
    'def view: .observed|{deployment_uid,generation,spec_digest,template_digest,pdb_uid,pdb_digest,pods:([.pods[]|{uid,ready,fault_exit_23,deleting,phase}]|sort_by(.uid))}; view==($before[0]|view) and any(.observed.pods[];.fault_exit_23)' \
    "$EVIDENCE_DIR/repair-observation-single-use-drill-after.json" >/dev/null || die 'Exhausted mandate: state changed or fault vanished'
  repair_state > /dev/null
  jq -e --arg id "$mandate" --argjson n "$intents" '.mandates[$id].uses==1 and .mandates[$id].status=="EXHAUSTED" and
    ([.events[]|select(.kind=="AUTHORIZED_INTENT")]|length)==$n' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Exhausted mandate consumed another use'
  printf 'PASS: second fault unrepaired under the EXHAUSTED single-use mandate before expiry; independent state/use count unchanged\n'
}
