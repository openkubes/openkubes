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
  open_forward service/kagent-ui kagent 8080 25
  local native=${FORWARD_BASE/127.0.0.1/localhost}
  "$RUNTIME/ui-bin/operator-ui" -lab "$LAB_DIR" -port "$UI_PORT" -native "$native"
}

operator_ui_current_limits() {
  repair_state > /dev/null
  # Every live mandate is checked by the scheduler, so every one must be within the UI limits.
  jq -e '[.mandates[] | select(.revoked==false)] as $live | ($live|length)>=1 and all($live[]; . as $m | $m.mode=="standing" and
    $m.action=="evict_unhealthy_owned_pod" and $m.namespace=="kagent-lab" and
    $m.max_uses>=1 and $m.max_uses<=10 and $m.min_interval_seconds==60 and
    (($m.expires_at|sub("\\.[0-9]+Z$";"Z")|fromdateiso8601)-($m.issued_at|sub("\\.[0-9]+Z$";"Z")|fromdateiso8601))<=3600)' \
    "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'A live mandate exceeds the operator UI limits'
}

operator_ui_repair_selection() {
  local file="$RUNTIME/operator-ui/repair-selection"
  if [[ -f "$file" && ! -L "$file" ]]; then cat "$file"; return; fi
  jq -r '.mandates[.current_mandate_id].deployment_name // "repair-once"' "$EVIDENCE_DIR/repair-ledger-latest.json"
}

operator_ui_prepare_pdb() {
  local deployment=$1 label="ui-$UI_REQUEST_ID-pdb-before" work budget
  if REPAIR_DEPLOYMENT=$deployment OBSERVATION=$label repair_observe >/dev/null; then
    die 'This deployment already has verified disruption protection'
  fi
  jq -e '.error | startswith("PDB_MISSING:")' "$EVIDENCE_DIR/repair-observation-$label.json" >/dev/null ||
    die 'Cannot add disruption protection until the deployment is eligible'
  work=$(kubectl_read get deployment "$deployment" -n kagent-lab -o json)
  budget=$(jq -e '
    select(.metadata.deletionTimestamp==null and .spec.replicas>=2 and
      .status.observedGeneration==.metadata.generation and
      .status.updatedReplicas==.spec.replicas and .status.readyReplicas==.spec.replicas and
      (.spec.selector | has("matchLabels") and (keys|length)==1 and (.matchLabels|length)>0)) |
    {apiVersion:"policy/v1",kind:"PodDisruptionBudget",metadata:{name:.metadata.name,namespace:"kagent-lab",
      ownerReferences:[{apiVersion:"apps/v1",kind:"Deployment",name:.metadata.name,uid:.metadata.uid}]},
     spec:{minAvailable:1,unhealthyPodEvictionPolicy:"IfHealthyBudget",selector:.spec.selector}}' <<< "$work") ||
    die 'The deployment must still have all replicas Ready before configuring disruption protection'
  kubectl_mutate create -f - <<< "$budget"
}

operator_ui_proof_hitl() {
  local dir=$1 id=$2 target="$1/proof-target-$UI_REQUEST_ID.json" incident baseline result rollout
  local BEFORE AFTER EXPECT
  baseline=$(jq -er --arg id "$id" 'select(.proposal_id==$id) | .baseline | select(test("^ui-[a-f0-9]{32}-before$"))' "$dir/hitl-current.json")
  BEFORE=$baseline
  AFTER="ui-$UI_REQUEST_ID-after"
  incident=$(jq -r '.incident_id // ""' "$dir/hitl-current.json")
  jq -er --arg id "$id" '.proposals[$id]' "$EVIDENCE_DIR/ledger-latest.json" > "$target"
  case "$(jq -r '.status' "$target")" in
    APPLIED_NOT_VERIFIED|VERIFIED) EXPECT=approved ;;
    REJECTED) EXPECT=rejected ;;
    *) die 'No terminal HITL decision to verify' ;;
  esac
  if [[ -n "$incident" && "$EXPECT" == approved ]]; then
    rollout=$(kubectl_read --as=system:serviceaccount:kagent-lab:lab-ops-observer --request-timeout=8s \
      get deployment "$(jq -er '.change.name' "$target")" -n kagent-lab -o json |
      jq -ce --slurpfile p "$target" 'select(.metadata.uid == $p[0].before.uid and
          .status.observedGeneration == .metadata.generation and
          .metadata.generation == ($p[0].before.generation + 1) and
          (.status.updatedReplicas // 0) == .spec.replicas and (.status.readyReplicas // 0) == .spec.replicas) |
        {uid:.metadata.uid,generation:.metadata.generation,ready:(.status.readyReplicas // 0),desired:.spec.replicas}') || return 1
  fi
  OBSERVE_PROPOSAL_FILE=$target OBSERVATION=$AFTER observe_change > /dev/null || return 1
  result=$(PROPOSAL=$id verify_evidence) || return 1
  jq --arg incident "$incident" --argjson rollout "${rollout:-null}" '
      . + (if $incident=="" then {} else {incident_id:$incident,recovery:$rollout} end)' <<< "$result" \
    > "$dir/proof-$UI_REQUEST_ID.json"
  cp "$dir/proof-$UI_REQUEST_ID.json" "$dir/latest-proof.json"
  if [[ -n "$incident" ]]; then
    cp "$dir/proof-$UI_REQUEST_ID.json" "$dir/incident-proof-$incident.json"
  fi
}

operator_ui_snapshot() {
  approval_state > /dev/null
  repair_state > /dev/null
  kubectl_read get cronjob lab-repair-check -n kagent-execution -o json > "$EVIDENCE_DIR/repair-cronjob.json"
  kubectl_read get jobs -n kagent-execution -o json > "$EVIDENCE_DIR/repair-jobs.json"
  local selection witness
  selection=$(operator_ui_repair_selection)
  if ! witness=$(REPAIR_DEPLOYMENT=$selection OBSERVATION=operator-ui-current repair_observe); then
    witness=$(jq -ce 'select(.error|type=="string")' "$EVIDENCE_DIR/repair-observation-operator-ui-current.json" 2>/dev/null) ||
      witness='{"error":"The independent verifier could not read this workload."}'
  fi
  kubectl_read get deployments -n kagent-lab -o json > "$EVIDENCE_DIR/operator-ui-deployments.json"
  kubectl_read get deployment healthy -n kagent-lab --ignore-not-found -o json > "$EVIDENCE_DIR/healthy-current.json"
  kubectl_read get ingress lab-ingress -n kagent-lab --ignore-not-found -o json > "$EVIDENCE_DIR/ingress-current.json"
  local latest='' job hitl_demo
  while IFS= read -r job; do
    latest=$(kubectl_read --request-timeout=4s logs "job/$job" -n kagent-execution 2>/dev/null |
      jq -er '.result.contextId | select(test("^[a-f0-9-]{36}$"))') || latest=''
    [[ -z "$latest" ]] || break
  done < <(jq -r '[.items[] | select(.metadata.name|startswith("lab-repair-")) |
      select((.status.succeeded // 0) > 0)] | sort_by(.metadata.creationTimestamp) | reverse | .[:2][].metadata.name' \
      "$EVIDENCE_DIR/repair-jobs.json")
  hitl_demo=$(operator_hitl_snapshot "$RUNTIME/operator-ui/hitl-current.json")
  jq -n --arg at "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" --arg latest "$latest" --argjson demo "$hitl_demo" --arg selection "$selection" --argjson witness "$witness" \
    --slurpfile hitl "$EVIDENCE_DIR/ledger-latest.json" --slurpfile repair "$EVIDENCE_DIR/repair-ledger-latest.json" \
    --slurpfile deployments "$EVIDENCE_DIR/operator-ui-deployments.json" --slurpfile cron "$EVIDENCE_DIR/repair-cronjob.json" \
    --slurpfile jobs "$EVIDENCE_DIR/repair-jobs.json" --slurpfile healthy "$EVIDENCE_DIR/healthy-current.json" --slurpfile ingress "$EVIDENCE_DIR/ingress-current.json" \
    '{observed_at:$at,cluster:"ok-hitl-hotl-lab",namespace:"kagent-lab",hitl:$hitl[0],hitl_demo:$demo,repair:$repair[0],witness:$witness,repair_selection:$selection,repair_targets:([$deployments[0].items[].metadata.name]|sort), scale_targets:([$deployments[0].items[]|{name:.metadata.name,desired:.spec.replicas,ready:(.status.readyReplicas//0)}]|sort_by(.name)),
      cron:{suspended:$cron[0].spec.suspend,schedule:$cron[0].spec.schedule},
      active_jobs:[$jobs[0].items[]|select((.status.active//0)>0)|.metadata.name],latest_hotl_session:$latest,
      healthy:{desired:($healthy[0].spec.replicas//"unavailable"),ready:($healthy[0].status.readyReplicas//0),generation:$healthy[0].metadata.generation},
      ingress:{backend:($ingress[0].spec.rules[0].http.paths[0].backend.service.name//"unavailable"),generation:$ingress[0].metadata.generation}}'
}

operator_ui_action() {
  assert_context; evidence_dir
  [[ "${UI_REQUEST_ID:-}" =~ ^[a-f0-9]{32}$ ]] || die 'Invalid UI request ID'
  local dir="$RUNTIME/operator-ui" file="$RUNTIME/operator-ui/request-$UI_REQUEST_ID.json" action ttl uses interval deployment binding
  [[ -d "$dir" && ! -L "$dir" && -f "$file" && ! -L "$file" ]] || die 'Missing regular private UI request'
  action=$(jq -er '.action|strings' "$file")
  case "$action" in
    snapshot) ;;
    verify_incident)
      local id expected
      id=$(jq -er '.incident_id | select(test("^[a-f0-9]{32}$"))' "$file")
      expected=$(jq -er --arg id "$id" 'select(.incident_id==$id and .decision=="approve" and .delivery=="sent") |
          .proposal_id | select(test("^[a-f0-9]{32}$"))' "$dir/hitl-current.json") || return 1
      if [[ ! -f "$dir/incident-proof-$id.json" ]]; then
        approval_state > /dev/null
        operator_ui_proof_hitl "$dir" "$expected" || return 1
      fi
      printf '{"confirmed":true}\n' > "$dir/response-$UI_REQUEST_ID.json"
      return
      ;;
    approve|reject|proof_hitl)
      PROPOSAL=$(jq -er '.proposal_id|select(test("^[a-f0-9]{32}$"))' "$file")
      DIGEST=$(jq -er '.digest|select(test("^[a-f0-9]{64}$"))' "$file")
      approval_state > /dev/null
      jq -e --arg id "$PROPOSAL" --arg digest "$DIGEST" '.proposals[$id] as $p|
        $p!=null and $p.digest==$digest and $p.risk=="HITL" and $p.change.namespace=="kagent-lab" and
        (($p.change.action=="set_ingress_backend" and $p.change.name=="lab-ingress") or
         ((["set_deployment_replicas","set_deployment_image","restore_deployment_rollout"]|index($p.change.action))!=null and ($p.change.name|test("^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$"))))' "$EVIDENCE_DIR/ledger-latest.json" >/dev/null || die 'Displayed proposal binding mismatch'
      case "$action" in
        approve) operator_hitl_decide "$dir" approve ;;
        reject)
          REASON=$(jq -er '.reason|strings|select(length>0 and length<=512)' "$file")
          operator_hitl_decide "$dir" reject
          ;;
        proof_hitl)
          operator_ui_proof_hitl "$dir" "$PROPOSAL"
          ;;
      esac
      ;;
    revoke_mandate)
      MANDATE_ID=$(jq -er '.mandate_id|select(test("^[a-f0-9]{32}$"))' "$file") mandate_revoke_one > "$dir/revoke-$UI_REQUEST_ID.json"
      ;;
    revoke_approval)
      APPROVAL=$(jq -er '.approval_id|select(test("^[a-f0-9]{32}$"))' "$file")
      approval_decision revoke > "$dir/decision-$UI_REQUEST_ID.json"
      ;;
    baseline_scale|baseline_ingress|ask_hitl)
      operator_hitl_start "$dir" "$action" "$file"
      ;;
    select_repair|prepare_pdb|grant)
      deployment=$(jq -er '.deployment | strings | select(test("^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$"))' "$file")
      kubectl_read get deployment "$deployment" -n kagent-lab -o name >/dev/null
      if [[ "$action" == select_repair ]]; then
        printf '%s\n' "$deployment" > "$dir/repair-selection"
      elif [[ "$action" == prepare_pdb ]]; then
        operator_ui_prepare_pdb "$deployment"
        printf '%s\n' "$deployment" > "$dir/repair-selection"
      else
        binding=$(jq -er '.binding | select(test("^[a-f0-9]{64}$"))' "$file")
        ttl=$(jq -er '.ttl_seconds|numbers|select(.==floor and .>=60 and .<=3600)' "$file")
        uses=$(jq -er '.max_uses|numbers|select(.==floor and .>=1 and .<=10)' "$file")
        interval=$(jq -er '.min_interval_seconds|select(.==60)' "$file")
        local allow_restore
        allow_restore=$(jq -r 'has("allow_restore") and .allow_restore==true' "$file")
        REPAIR_DEPLOYMENT=$deployment REPAIR_BINDING=$binding REPAIR_ALLOW_RESTORE=$allow_restore TTL_SECONDS=$ttl MAX_USES=$uses MIN_INTERVAL_SECONDS=$interval mandate_grant > "$dir/grant-$UI_REQUEST_ID.json"
        printf '%s\n' "$deployment" > "$dir/repair-selection"
      fi
      ;;
    start) operator_ui_current_limits;hotl_start ;;
    stop)
      hotl_stop
      rm -f "$dir/revocation-baseline.json"
      ;;
    fault)
      repair_state > /dev/null
      deployment=$(operator_ui_repair_selection)
      REPAIR_DEPLOYMENT=$deployment hotl_fault
      ;;
    tick)
      repair_state > /dev/null
      if jq -e '.stopped and (.current_mandate_id | length)>0' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null; then
        deployment=$(jq -r '.mandates[.current_mandate_id].deployment_name // "repair-once"' "$EVIDENCE_DIR/repair-ledger-latest.json")
        REPAIR_DEPLOYMENT=$deployment OBSERVATION="ui-$UI_REQUEST_ID-before" repair_observe > /dev/null
        jq -n --arg label "ui-$UI_REQUEST_ID-before" --arg mandate "$(jq -r .current_mandate_id "$EVIDENCE_DIR/repair-ledger-latest.json")" \
          '{label:$label,mandate_id:$mandate}' > "$dir/revocation-baseline.json"
      fi
      hotl_tick
      ;;
    proof_repair)
      repair_state > /dev/null
      # With parallel mandates, prove the latest mandate of the selected deployment.
      local mandate
      deployment=$(operator_ui_repair_selection)
      mandate=$(jq -er --arg d "$deployment" '[.mandates[]|select((.deployment_name//"repair-once")==$d)]|sort_by(.issued_at)|last|.id|strings' "$EVIDENCE_DIR/repair-ledger-latest.json") || die "No mandate recorded for $deployment"
      jq -e --arg m "$mandate" 'any(.operations[];.mandate_id==$m and .status=="VERIFIED" and .independent_readback!=null)' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die "No independently verified repair under the mandate for $deployment"
      EXPECT=verified verify_repair_evidence > "$dir/repair-proof-$UI_REQUEST_ID.log"
      jq -n --arg mandate "$mandate" --arg deployment "$deployment" --arg at "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" '{result:"PASS",kind:"current-mandate-repair",deployment:$deployment,mandate_id:$mandate,checked_at:$at,independent_readback_required:true}' > "$dir/latest-proof.json"
      ;;
    proof_revocation)
      repair_state > /dev/null
      BEFORE=$(jq -er '.label|select(test("^ui-[a-f0-9]{32}-before$"))' "$dir/revocation-baseline.json")
      jq -e --slurpfile before "$dir/revocation-baseline.json" '.current_mandate_id==$before[0].mandate_id and .stopped' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Revocation baseline belongs to another mandate'
      deployment=$(jq -r '.mandates[.current_mandate_id].deployment_name // "repair-once"' "$EVIDENCE_DIR/repair-ledger-latest.json")
      AFTER="ui-$UI_REQUEST_ID-after";REPAIR_DEPLOYMENT=$deployment OBSERVATION=$AFTER repair_observe > /dev/null
      EXPECT=revoked verify_repair_evidence > "$dir/revocation-proof-$UI_REQUEST_ID.log"
      jq -n --arg mandate "$(jq -r .current_mandate_id "$EVIDENCE_DIR/repair-ledger-latest.json")" --arg at "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" '{result:"PASS",kind:"revocation",mandate_id:$mandate,checked_at:$at,independent_before_after_required:true}' > "$dir/latest-proof.json"
      ;;
    *) die 'Unsupported UI action' ;;
  esac
  operator_ui_snapshot > "$dir/response-$UI_REQUEST_ID.json.tmp"
  local incident proposal
  incident=$(jq -r '.hitl_demo.incident_id // ""' "$dir/response-$UI_REQUEST_ID.json.tmp")
  if [[ "$incident" =~ ^[a-f0-9]{32}$ && ! -f "$dir/incident-proof-$incident.json" ]]; then
    if proposal=$(jq -er '.hitl_demo.proposal | select(.status=="APPLIED_NOT_VERIFIED") | .id' "$dir/response-$UI_REQUEST_ID.json.tmp"); then
      # Read-only and idempotent. An incomplete rollout remains unverified.
      operator_ui_proof_hitl "$dir" "$proposal" >/dev/null 2>&1 || true
    fi
  fi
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
