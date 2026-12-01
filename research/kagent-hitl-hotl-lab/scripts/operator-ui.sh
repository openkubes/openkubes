#!/usr/bin/env bash
# Host-only human controls. No model/agent receives this script or its keys.

operator_ui_build() {
  local platform architecture
  case "$(uname -s)" in Darwin) platform=darwin ;; Linux) platform=linux ;; *) die 'Unsupported operator host' ;; esac
  case "$(uname -m)" in arm64|aarch64) architecture=arm64 ;; x86_64) architecture=amd64 ;; *) die 'Unsupported operator architecture' ;; esac
  mkdir -p "$RUNTIME/ui-bin" "$RUNTIME/go-cache"
  docker run --rm --network none -e GOTOOLCHAIN=local -e CGO_ENABLED=0 -e "GOOS=$platform" -e "GOARCH=$architecture" \
    -v "$LAB_DIR/executor:/src:ro" -v "$RUNTIME/ui-bin:/out" -v "$RUNTIME/go-cache:/root/.cache/go-build" -w /src "$GO_BUILD_IMAGE" \
    go build -trimpath -o /out/operator-ui ./cmd/operator-ui
}

operator_ui() {
  assert_context
  operator_ui_build
  open_forward service/kagent-ui kagent 8080
  local native=${FORWARD_BASE/127.0.0.1/localhost}
  "$RUNTIME/ui-bin/operator-ui" -lab "$LAB_DIR" -port "$UI_PORT" -native "$native"
}

operator_ui_current_limits() {
  repair_state > /dev/null
  jq -e '.mandates[.current_mandate_id] as $m | $m!=null and $m.mode=="standing" and
    $m.action=="evict_unhealthy_owned_pod" and $m.namespace=="kagent-lab" and
    $m.max_uses>=1 and $m.max_uses<=2 and $m.min_interval_seconds==60 and
    (($m.expires_at|sub("\\.[0-9]+Z$";"Z")|fromdateiso8601)-($m.issued_at|sub("\\.[0-9]+Z$";"Z")|fromdateiso8601))<=600' \
    "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Current mandate exceeds the operator UI limits'
}

operator_ui_snapshot() {
  approval_state > /dev/null
  hotl_capture > /dev/null
  OBSERVATION=operator-ui-current repair_observe > /dev/null
  kubectl_read get deployment healthy -n kagent-lab -o json > "$EVIDENCE_DIR/healthy-current.json"
  kubectl_read get ingress lab-ingress -n kagent-lab -o json > "$EVIDENCE_DIR/ingress-current.json"
  local latest='' job
  while IFS= read -r job; do
    if [[ -f "$EVIDENCE_DIR/$job.log" ]] && jq -e '.result.contextId|test("^[a-f0-9-]{36}$")' "$EVIDENCE_DIR/$job.log" >/dev/null 2>&1; then
      latest=$(jq -r '.result.contextId' "$EVIDENCE_DIR/$job.log");break
    fi
  done < <(jq -r '.items|sort_by(.metadata.creationTimestamp)|reverse|.[]|select(.metadata.name|startswith("lab-repair-"))|.metadata.name' "$EVIDENCE_DIR/repair-jobs.json")
  jq -n --arg at "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" --arg latest "$latest" \
    --slurpfile hitl "$EVIDENCE_DIR/ledger-latest.json" --slurpfile repair "$EVIDENCE_DIR/repair-ledger-latest.json" \
    --slurpfile witness "$EVIDENCE_DIR/repair-observation-operator-ui-current.json" --slurpfile cron "$EVIDENCE_DIR/repair-cronjob.json" \
    --slurpfile jobs "$EVIDENCE_DIR/repair-jobs.json" --slurpfile healthy "$EVIDENCE_DIR/healthy-current.json" --slurpfile ingress "$EVIDENCE_DIR/ingress-current.json" \
    '{observed_at:$at,cluster:"ok-hitl-hotl-lab",namespace:"kagent-lab",hitl:$hitl[0],repair:$repair[0],witness:$witness[0],
      cron:{suspended:$cron[0].spec.suspend,schedule:$cron[0].spec.schedule},
      active_jobs:[$jobs[0].items[]|select((.status.active//0)>0)|.metadata.name],latest_hotl_session:$latest,
      healthy:{desired:$healthy[0].spec.replicas,ready:($healthy[0].status.readyReplicas//0),generation:$healthy[0].metadata.generation},
      ingress:{backend:$ingress[0].spec.rules[0].http.paths[0].backend.service.name,generation:$ingress[0].metadata.generation}}'
}

operator_ui_action() {
  assert_context; evidence_dir
  [[ "${UI_REQUEST_ID:-}" =~ ^[a-f0-9]{32}$ ]] || die 'Invalid UI request ID'
  local dir="$RUNTIME/operator-ui" file="$RUNTIME/operator-ui/request-$UI_REQUEST_ID.json" action ttl uses interval
  [[ -d "$dir" && ! -L "$dir" && -f "$file" && ! -L "$file" ]] || die 'Missing regular private UI request'
  action=$(jq -er '.action|strings' "$file")
  case "$action" in
    snapshot) ;;
    approve|reject|proof_hitl)
      PROPOSAL=$(jq -er '.proposal_id|select(test("^[a-f0-9]{32}$"))' "$file")
      DIGEST=$(jq -er '.digest|select(test("^[a-f0-9]{64}$"))' "$file")
      approval_state > /dev/null
      jq -e --arg id "$PROPOSAL" --arg digest "$DIGEST" '.proposals[$id] as $p|
        $p!=null and $p.digest==$digest and $p.risk=="HITL" and $p.change.namespace=="kagent-lab" and
        (($p.change.action=="set_ingress_backend" and $p.change.name=="lab-ingress") or
         ($p.change.action=="set_deployment_replicas" and $p.change.name=="healthy"))' "$EVIDENCE_DIR/ledger-latest.json" >/dev/null || die 'Displayed proposal binding mismatch'
      case "$action" in
        approve) TTL_SECONDS=120 approval_decision approve > "$dir/decision-$UI_REQUEST_ID.json" ;;
        reject)
          REASON=$(jq -er '.reason|strings|select(length>0 and length<=512)' "$file")
          approval_decision reject > "$dir/decision-$UI_REQUEST_ID.json"
          ;;
        proof_hitl)
          ACTION=$(jq -r --arg id "$PROPOSAL" '.proposals[$id].change.action' "$EVIDENCE_DIR/ledger-latest.json")
          TARGET=$(jq -r --arg id "$PROPOSAL" '.proposals[$id].change.name' "$EVIDENCE_DIR/ledger-latest.json")
          BEFORE=$(jq -er '.label|select(test("^ui-[a-f0-9]{32}-before$"))' "$dir/baseline-$ACTION.json")
          AFTER="ui-$UI_REQUEST_ID-after"
          case "$(jq -r --arg id "$PROPOSAL" '.proposals[$id].status' "$EVIDENCE_DIR/ledger-latest.json")" in
            APPLIED_NOT_VERIFIED) EXPECT=approved ;; REJECTED) EXPECT=rejected ;; *) die 'No terminal HITL decision to verify' ;;
          esac
          OBSERVATION=$AFTER observe_change > /dev/null
          verify_evidence > "$dir/proof-$UI_REQUEST_ID.json"
          cp "$dir/proof-$UI_REQUEST_ID.json" "$dir/latest-proof.json"
          ;;
      esac
      ;;
    revoke_approval)
      APPROVAL=$(jq -er '.approval_id|select(test("^[a-f0-9]{32}$"))' "$file")
      approval_decision revoke > "$dir/decision-$UI_REQUEST_ID.json"
      ;;
    baseline_scale|baseline_ingress)
      ACTION=set_deployment_replicas;TARGET=healthy
      [[ "$action" != baseline_ingress ]] || { ACTION=set_ingress_backend;TARGET=lab-ingress; }
      OBSERVATION="ui-$UI_REQUEST_ID-before" observe_change > /dev/null
      jq -n --arg label "ui-$UI_REQUEST_ID-before" --arg action "$ACTION" '{label:$label,action:$action}' > "$dir/baseline-$ACTION.json"
      ;;
    grant)
      ttl=$(jq -er '.ttl_seconds|numbers|select(.==floor and .>=1 and .<=600)' "$file")
      uses=$(jq -er '.max_uses|numbers|select(.==floor and .>=1 and .<=2)' "$file")
      interval=$(jq -er '.min_interval_seconds|select(.==60)' "$file")
      TTL_SECONDS=$ttl MAX_USES=$uses MIN_INTERVAL_SECONDS=$interval mandate_grant > "$dir/grant-$UI_REQUEST_ID.json"
      ;;
    start) operator_ui_current_limits;hotl_start ;;
    stop)
      hotl_stop
      OBSERVATION="ui-$UI_REQUEST_ID-before" repair_observe > /dev/null
      jq -n --arg label "ui-$UI_REQUEST_ID-before" --arg mandate "$(jq -r .current_mandate_id "$EVIDENCE_DIR/repair-ledger-latest.json")" '{label:$label,mandate_id:$mandate}' > "$dir/revocation-baseline.json"
      ;;
    fault)
      hotl_fault
      repair_state > /dev/null
      if jq -e '.stopped' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null; then
        OBSERVATION="ui-$UI_REQUEST_ID-before" repair_observe > /dev/null
        jq -n --arg label "ui-$UI_REQUEST_ID-before" --arg mandate "$(jq -r .current_mandate_id "$EVIDENCE_DIR/repair-ledger-latest.json")" '{label:$label,mandate_id:$mandate}' > "$dir/revocation-baseline.json"
      fi
      ;;
    tick) hotl_tick ;;
    proof_repair)
      repair_state > /dev/null
      jq -e '. as $s|any(.operations[];.mandate_id==$s.current_mandate_id and .status=="VERIFIED" and .independent_readback!=null)' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'No independently verified repair under the current mandate'
      EXPECT=verified verify_repair_evidence > "$dir/repair-proof-$UI_REQUEST_ID.log"
      jq -n --arg mandate "$(jq -r .current_mandate_id "$EVIDENCE_DIR/repair-ledger-latest.json")" --arg at "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" '{result:"PASS",kind:"current-mandate-repair",mandate_id:$mandate,checked_at:$at,independent_readback_required:true}' > "$dir/latest-proof.json"
      ;;
    proof_revocation)
      repair_state > /dev/null
      BEFORE=$(jq -er '.label|select(test("^ui-[a-f0-9]{32}-before$"))' "$dir/revocation-baseline.json")
      jq -e --slurpfile before "$dir/revocation-baseline.json" '.current_mandate_id==$before[0].mandate_id and .stopped' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Revocation baseline belongs to another mandate'
      AFTER="ui-$UI_REQUEST_ID-after";OBSERVATION=$AFTER repair_observe > /dev/null
      EXPECT=revoked verify_repair_evidence > "$dir/revocation-proof-$UI_REQUEST_ID.log"
      jq -n --arg mandate "$(jq -r .current_mandate_id "$EVIDENCE_DIR/repair-ledger-latest.json")" --arg at "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" '{result:"PASS",kind:"revocation",mandate_id:$mandate,checked_at:$at,independent_before_after_required:true}' > "$dir/latest-proof.json"
      ;;
    *) die 'Unsupported UI action' ;;
  esac
  operator_ui_snapshot > "$dir/response-$UI_REQUEST_ID.json.tmp"
  if [[ -f "$dir/latest-proof.json" && ! -L "$dir/latest-proof.json" ]]; then
    jq --slurpfile proof "$dir/latest-proof.json" '. + {last_proof:$proof[0]}' "$dir/response-$UI_REQUEST_ID.json.tmp" > "$dir/response-$UI_REQUEST_ID.json"
    rm -f "$dir/response-$UI_REQUEST_ID.json.tmp"
  else mv "$dir/response-$UI_REQUEST_ID.json.tmp" "$dir/response-$UI_REQUEST_ID.json";fi
}

operator_ui_mutations() {
  mkdir -p "$RUNTIME/go-cache"
  docker run --rm --network none -e GOTOOLCHAIN=local -v "$LAB_DIR/executor:/original:ro" \
    -v "$RUNTIME/go-cache:/root/.cache/go-build" -v "$LAB_DIR/tests/operator-ui-mutations.sh:/mutations.sh:ro" "$GO_BUILD_IMAGE" sh /mutations.sh
}
