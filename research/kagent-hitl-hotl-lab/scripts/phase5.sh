#!/usr/bin/env bash
# Human/operator entry points. The agent has neither these files nor admin keys.

test_repair_mutations() {
  mkdir -p "$RUNTIME/go-cache"
  docker run --rm --network none -e GOTOOLCHAIN=local -v "$LAB_DIR/executor:/original:ro" \
    -v "$RUNTIME/go-cache:/root/.cache/go-build" -v "$LAB_DIR/tests/repair-mutations.sh:/mutations.sh:ro" "$GO_BUILD_IMAGE" sh /mutations.sh
}

repair_header() {
  local purpose=$1 key
  case "$purpose" in client|operator) ;; *) die 'Invalid repair credential purpose' ;; esac
  key=$(cat "$RUNTIME/repair-keys/$purpose")
  [[ "$key" =~ ^[a-f0-9]{64}$ ]] || die 'Invalid repair credential'
  printf 'Authorization: Bearer %s\n' "$key" > "$RUNTIME/repair-$purpose-header"
}

repair_state() {
  evidence_dir; repair_header operator
  open_forward deployment/lab-repair-executor kagent-execution 9090
  curl -fsS --connect-timeout 3 --max-time 25 -H "@$RUNTIME/repair-operator-header" "$FORWARD_BASE/state" > "$EVIDENCE_DIR/repair-ledger-latest.json"
  close_forward
  cat "$EVIDENCE_DIR/repair-ledger-latest.json"
}

repair_request() {
  evidence_dir; repair_header client
  [[ -f "$RUNTIME/repair-mcp-request.json" ]] || die 'Prepare the private repair MCP request first'
  open_forward service/lab-repair-executor kagent-execution 8080
  curl -fsS --connect-timeout 3 --max-time 180 -H "@$RUNTIME/repair-client-header" -H 'Content-Type: application/json' \
    -H 'Accept: application/json, text/event-stream' --data-binary "@$RUNTIME/repair-mcp-request.json" "$FORWARD_BASE/mcp" > "$EVIDENCE_DIR/repair-mcp-latest.json"
  close_forward
  cat "$EVIDENCE_DIR/repair-mcp-latest.json"
}

repair_observe() {
  evidence_dir; repair_header operator
  local label=${OBSERVATION:-latest} deployment=${REPAIR_DEPLOYMENT:-repair-once}
  [[ "$deployment" =~ ^[a-z0-9][a-z0-9.-]*$ ]] || die 'Invalid repair deployment'
  [[ "$label" =~ ^[a-zA-Z0-9_-]+$ ]] || die 'Invalid repair observation label'
  open_forward deployment/lab-repair-verifier kagent-execution 9090
  local status=0
  curl -sS --fail-with-body --connect-timeout 3 --max-time 25 -H "@$RUNTIME/repair-operator-header" "$FORWARD_BASE/observe?deployment=$deployment" > "$EVIDENCE_DIR/repair-observation-$label.json" || status=$?
  close_forward
  [[ "$status" == 0 ]] || return "$status"
  cat "$EVIDENCE_DIR/repair-observation-$label.json"
}

mandate_grant() {
  evidence_dir; repair_header operator
  local ttl=${TTL_SECONDS:-3600} uses=${MAX_USES:-3} interval=${MIN_INTERVAL_SECONDS:-60}
  [[ "$ttl" =~ ^[0-9]+$ && "$uses" =~ ^[0-9]+$ && "$interval" =~ ^[0-9]+$ ]] || die 'Mandate limits must be integers'
  jq -n --arg deployment "${REPAIR_DEPLOYMENT:-repair-once}" --arg binding "${REPAIR_BINDING:-}" --argjson restore "${REPAIR_ALLOW_RESTORE:-false}" --argjson ttl "$ttl" --argjson uses "$uses" --argjson interval "$interval" '{deployment:$deployment,binding:$binding,allow_restore:$restore,ttl_seconds:$ttl,max_uses:$uses,min_interval_seconds:$interval}' > "$RUNTIME/repair-grant.json"
  open_forward deployment/lab-repair-executor kagent-execution 9090
  local status=0
  # A refusal keeps its JSON body (error code) and fails the call.
  curl -sS --fail-with-body --connect-timeout 3 --max-time 30 -H "@$RUNTIME/repair-operator-header" -H 'Content-Type: application/json' --data-binary "@$RUNTIME/repair-grant.json" "$FORWARD_BASE/grant" > "$EVIDENCE_DIR/repair-last-grant.json" || status=$?
  close_forward
  cat "$EVIDENCE_DIR/repair-last-grant.json"
  return "$status"
}

hotl_stop() {
  evidence_dir; repair_header operator
  # Revoke first. Suspending the scheduler alone is not authorization revocation.
  open_forward deployment/lab-repair-executor kagent-execution 9090
  curl -fsS --connect-timeout 3 --max-time 30 -H "@$RUNTIME/repair-operator-header" -X POST "$FORWARD_BASE/stop" > "$EVIDENCE_DIR/repair-stop.json"
  close_forward
  kubectl_mutate patch cronjob lab-repair-check -n kagent-execution --type=merge -p '{"spec":{"suspend":true}}'
  repair_state > /dev/null
  jq -e '.stopped == true and all(.mandates[]; .revoked == true)' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Durable revocation NOT PROVEN'
  printf 'PASS: all repair mandates durably revoked; future scheduled Jobs suspended\n'
}

# Revoke exactly one mandate. Other mandates keep working; when none is live
# afterwards, the scheduler is suspended as well.
mandate_revoke_one() {
  evidence_dir; repair_header operator
  [[ "${MANDATE_ID:-}" =~ ^[a-f0-9]{32}$ ]] || die 'Set MANDATE_ID to a 32-hex mandate ID'
  jq -n --arg id "$MANDATE_ID" '{mandate_id:$id}' > "$RUNTIME/repair-revoke.json"
  open_forward deployment/lab-repair-executor kagent-execution 9090
  curl -fsS --connect-timeout 3 --max-time 30 -H "@$RUNTIME/repair-operator-header" -H 'Content-Type: application/json' --data-binary "@$RUNTIME/repair-revoke.json" "$FORWARD_BASE/revoke" > "$EVIDENCE_DIR/repair-revoke-$MANDATE_ID.json"
  close_forward
  repair_state > /dev/null
  jq -e --arg id "$MANDATE_ID" '.mandates[$id].revoked == true' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Durable revocation NOT PROVEN'
  if ! jq -e '[.mandates[] | select(.revoked==false and .uses < .max_uses and ((.expires_at | sub("\\.[0-9]+Z$";"Z") | fromdateiso8601) > now))] | length > 0' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null; then
    kubectl_mutate patch cronjob lab-repair-check -n kagent-execution --type=merge -p '{"spec":{"suspend":true}}'
  fi
  cat "$EVIDENCE_DIR/repair-revoke-$MANDATE_ID.json"
}

hotl_start() {
  repair_state > /dev/null
  jq -e '. as $s | $s.stopped == false and any($s.mandates[]; .revoked == false and .uses < .max_uses and (.expires_at | sub("\\.[0-9]+Z$";"Z") | fromdateiso8601) > now)' \
    "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Issue a fresh valid mandate with make mandate-grant first'
  kubectl_mutate patch cronjob lab-repair-check -n kagent-execution --type=merge -p '{"spec":{"suspend":false}}'
}

hotl_tick() {
  assert_context; evidence_dir
  local name="lab-repair-manual-$(date +%s)-$RANDOM"
  kubectl_mutate create job "$name" --from=cronjob/lab-repair-check -n kagent-execution
  printf '%s\n' "$name" > "$RUNTIME/last-repair-job"
  printf 'Started fixed-prompt A2A job %s; no mandate was issued or renewed\n' "$name"
}

hotl_fault() {
  assert_context; evidence_dir
  local deployment=${REPAIR_DEPLOYMENT:-repair-once} observed pod uid owner
  observed=$(REPAIR_DEPLOYMENT=$deployment OBSERVATION=repair-fault-before repair_observe)
  jq -e '.observed | .demo_fault_supported and (.pods|length)>=2 and all(.pods[]; .ready and (.deleting|not) and .phase=="Running")' <<< "$observed" >/dev/null ||
    die 'Built-in fault injection requires a healthy workload with the disposable fault marker'
  pod=$(jq -er '.observed.pods | sort_by(.name) | last.name' <<< "$observed")
  uid=$(jq -er --arg pod "$pod" '.observed.pods[]|select(.name==$pod)|.uid' <<< "$observed")
  owner=$(jq -er '.observed.deployment_uid' <<< "$observed")
  [[ "$(kubectl_read get pod "$pod" -n kagent-lab -o jsonpath='{.metadata.uid}')" == "$uid" ]] || die 'Fault target changed'
  kubectl_mutate exec "$pod" -n kagent-lab -c worker -- touch /lab/fault
  jq -n --arg pod "$pod" --arg uid "$uid" --arg owner "$owner" --arg at "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" '{pod:$pod,uid:$uid,owner_uid:$owner,at:$at,fault:"emptyDir marker causing exit 23"}' > "$EVIDENCE_DIR/repair-last-fault.json"
  cat "$EVIDENCE_DIR/repair-last-fault.json"
}

verify_hotl_rights() {
  local expected=$1 identity ns resource verb
  local executor=system:serviceaccount:kagent-execution:lab-repair-executor
  local verifier=system:serviceaccount:kagent-execution:lab-repair-verifier
  local reader=system:serviceaccount:kagent-execution:lab-repair-reader
  named_permission no "$executor" get deployments.apps repair-once
  check_permission no "$executor" list pods kagent-lab
  for identity in "$reader" "$verifier"; do
    named_permission yes "$identity" get deployments.apps repair-once
    check_permission yes "$identity" list pods kagent-lab
  done
  check_permission "$expected" "$executor" create pods/eviction kagent-lab
  for identity in "$executor" "$reader" "$verifier" system:serviceaccount:kagent-execution:lab-repair-trigger system:serviceaccount:kagent-execution:lab-repair-tick system:serviceaccount:kagent:lab-inspector; do
    if [[ "$identity" != "$executor" ]]; then check_permission no "$identity" create pods/eviction kagent-lab; fi
    for ns in kagent-lab kagent kagent-execution default; do
      for resource in pods deployments.apps ingresses.networking.k8s.io secrets serviceaccounts roles.rbac.authorization.k8s.io rolebindings.rbac.authorization.k8s.io; do
        for verb in create update patch delete; do
          if [[ "$identity" == "$executor" && "$ns" == "kagent-lab" && "$resource" == "deployments.apps" && "$verb" == patch ]]; then
            check_permission "$expected" "$identity" "$verb" "$resource" "$ns"
          else
            check_permission no "$identity" "$verb" "$resource" "$ns"
          fi
        done
      done
      check_permission no "$identity" get secrets "$ns"
      check_permission no "$identity" create pods/exec "$ns"
      check_permission no "$identity" create pods/portforward "$ns"
      [[ "$ns" == kagent-lab ]] || check_permission no "$identity" create pods/eviction "$ns"
    done
    for resource in nodes namespaces persistentvolumes clusterroles.rbac.authorization.k8s.io clusterrolebindings.rbac.authorization.k8s.io; do
      for verb in get create patch delete; do check_permission no "$identity" "$verb" "$resource" kagent-lab; done
    done
  done
  named_permission no "$executor" patch ingresses.networking.k8s.io lab-ingress
  named_permission no "$executor" patch deployments.apps healthy scale
  check_permission no system:serviceaccount:kagent-execution:lab-executor create pods/eviction kagent-lab
}

hotl_install() {
  assert_context; evidence_dir
  if kubectl_read get deployment lab-repair-executor -n kagent-execution >/dev/null 2>&1; then hotl_stop; fi
  local existing_fixture=false
  if kubectl_read get deployment repair-once -n kagent-lab >/dev/null 2>&1; then existing_fixture=true; fi
  build_executor
  gateway_setup
  # Step 9b (D11): executor and witness run the engine image.
  build_control_plane
  local cluster image_id cp_image_id purpose
  cluster=$(jq -r .cluster_uid "$RUNTIME/owner.json")
  image_id=$(docker image inspect "$EXECUTOR_IMAGE" --format '{{.Id}}')
  cp_image_id=$(docker image inspect "$CONTROL_PLANE_IMAGE" --format '{{.Id}}')
  mkdir -p "$RUNTIME/repair-keys"
  if [[ ! -f "$RUNTIME/repair-keys/cluster" || "$(cat "$RUNTIME/repair-keys/cluster")" != "$cluster" ]]; then
    for purpose in client operator trigger reader-client witness-client; do openssl rand -hex 32 > "$RUNTIME/repair-keys/$purpose"; done
    rm -f "$RUNTIME/repair-keys/witness.key" "$RUNTIME/repair-keys/witness.pub" "$RUNTIME/repair-keys/audit.key"
    printf '%s\n' "$cluster" > "$RUNTIME/repair-keys/cluster"
  fi
  if [[ ! -s "$RUNTIME/repair-keys/reader-client" ]]; then openssl rand -hex 32 > "$RUNTIME/repair-keys/reader-client"; fi
  if [[ ! -s "$RUNTIME/repair-keys/witness-client" ]]; then openssl rand -hex 32 > "$RUNTIME/repair-keys/witness-client"; fi
  if [[ ! -s "$RUNTIME/repair-keys/witness.key" ]]; then
    rm -f "$RUNTIME/repair-keys/witness.pub" "$RUNTIME/repair-keys/audit.key"
    docker run --rm --network none --user "$(id -u):$(id -g)" -v "$RUNTIME/repair-keys:/out" "$CONTROL_PLANE_IMAGE" lab keygen /out
  fi
  jq -n --arg fixture "$FIXTURE_IMAGE" -f "$LAB_DIR/scripts/repair-fixture.jq" > "$RUNTIME/repair-fixture.json"
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$RUNTIME/repair-fixture.json"
  if [[ "$existing_fixture" == true ]]; then
    # A deliberate existing fault must survive an executor reinstall. The
    # independent baseline read below validates ownership/spec and health.
    kubectl_read wait --for=jsonpath='{.status.updatedReplicas}'=2 deployment/repair-once -n kagent-lab --timeout=180s
  else
    kubectl_read rollout status deployment/repair-once -n kagent-lab --timeout=180s
  fi
  jq -n --arg image "$EXECUTOR_IMAGE" --arg image_id "$image_id" --arg cluster "$cluster" --arg fixture "$FIXTURE_IMAGE" \
    --arg cp_image "$CONTROL_PLANE_IMAGE" --arg cp_image_id "$cp_image_id" \
    --rawfile client "$RUNTIME/repair-keys/client" --rawfile operator "$RUNTIME/repair-keys/operator" --rawfile trigger "$RUNTIME/repair-keys/trigger" \
    --rawfile reader_client "$RUNTIME/repair-keys/reader-client" --rawfile witness_client "$RUNTIME/repair-keys/witness-client" --rawfile witness_key "$RUNTIME/repair-keys/witness.key" \
    --rawfile witness_pub "$RUNTIME/repair-keys/witness.pub" --rawfile audit_key "$RUNTIME/repair-keys/audit.key" \
    --rawfile policy "$LAB_DIR/../ok-control-plane/spec/examples/kagent-lab.policy.yaml" \
    -f "$LAB_DIR/scripts/hotl.jq" > "$RUNTIME/hotl.json"
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$RUNTIME/hotl.json"
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/hotl-read-rbac.yaml" -f "$LAB_DIR/manifests/hotl-network.yaml"
  for purpose in executor reader verifier trigger; do
    kubectl_read rollout status "deployment/lab-repair-$purpose" -n kagent-execution --timeout=180s
    kubectl_read get deployment "lab-repair-$purpose" -n kagent-execution -o json > "$EVIDENCE_DIR/repair-$purpose-deployment.json"
    jq -e --arg expected "lab-repair-$purpose" '.spec.template.spec.serviceAccountName == $expected' "$EVIDENCE_DIR/repair-$purpose-deployment.json" >/dev/null || die 'Unexpected executing repair identity'
  done
  repair_observe > "$EVIDENCE_DIR/repair-install-baseline.json"
  PROBE_EXECUTOR=true PROBE_REPAIR=true verify_isolation
  kubectl_mutate delete rolebinding repair-execute -n kagent-lab --ignore-not-found
  verify_hotl_rights no > "$EVIDENCE_DIR/repair-rights-before.log" 2>&1
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/hotl-write-rbac.yaml"
  verify_hotl_rights yes > "$EVIDENCE_DIR/repair-rights-after.log" 2>&1
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/hotl-agent.yaml"
  kubectl_read wait --for=condition=Ready agent/lab-hotl -n kagent --timeout=180s
  kubectl_read rollout status deployment/lab-hotl -n kagent --timeout=180s
  kubectl_read get deployment lab-hotl -n kagent -o json > "$EVIDENCE_DIR/repair-agent-deployment.json"
  jq -e '.spec.template.metadata.labels.kagent == "lab-hotl" and .spec.template.spec.serviceAccountName == "lab-inspector" and
    any(.spec.template.spec.containers[].env[]; .name=="KAGENT_URL" and .value=="http://lab-runtime-gateway.kagent:8083")' "$EVIDENCE_DIR/repair-agent-deployment.json" >/dev/null || die 'Repair runtime isolation mismatch'
  jq -n --arg cluster "$cluster" --arg image "$image_id" '{cluster_uid:$cluster,image_id:$image}' > "$RUNTIME/hotl-enabled.json"
  printf 'PASS: repair tier installed on the engine (detector, signing witness); no mandate issued; scheduler suspended\n'
}

hotl_capture() {
  assert_context; evidence_dir
  kubectl_read get cronjob lab-repair-check -n kagent-execution -o json > "$EVIDENCE_DIR/repair-cronjob.json"
  kubectl_read get jobs -n kagent-execution -o json > "$EVIDENCE_DIR/repair-jobs.json"
  kubectl_read get pods -l app=repair-once -n kagent-lab -o json > "$EVIDENCE_DIR/repair-pods.json"
  kubectl_read get pods -n kagent-execution -o json > "$EVIDENCE_DIR/repair-infrastructure-pods.json"
  jq -e '[.items[]|select(.metadata.labels["openkubes.io/component"]|startswith("lab-repair-"))] as $pods |
    ($pods|length) >= 3 and all($pods[]; .metadata.labels["openkubes.io/component"] as $name |
      .spec.serviceAccountName == $name and
      (if $name=="lab-repair-executor" or $name=="lab-repair-reader" or $name=="lab-repair-verifier" then .spec.automountServiceAccountToken == true else .spec.automountServiceAccountToken == false end))' \
    "$EVIDENCE_DIR/repair-infrastructure-pods.json" >/dev/null || die 'Actual repair Pod identity/token isolation mismatch'
  kubectl_read get roles,rolebindings -n kagent-lab -o json > "$EVIDENCE_DIR/repair-rbac.json"
  local job
  while IFS= read -r job; do
    kubectl_read logs "job/$job" -n kagent-execution > "$EVIDENCE_DIR/$job.log" 2>&1 || true
  done < <(jq -r '.items[]|select(.metadata.name|startswith("lab-repair-"))|.metadata.name' "$EVIDENCE_DIR/repair-jobs.json")
  repair_state > /dev/null
  jq '{stopped,current_mandate_id,mandates,operations:[.operations[]|{id,mandate_id,status,reason,pod:.pod.name,readback:.independent_readback.identity}]}' "$EVIDENCE_DIR/repair-ledger-latest.json"
}

hotl_debug() {
  assert_context; evidence_dir
  kubectl_read get events -n kagent-lab -o json > "$EVIDENCE_DIR/repair-events.json"
  kubectl_read get poddisruptionbudget repair-once -n kagent-lab -o json > "$EVIDENCE_DIR/repair-pdb.json"
  kubectl_read logs deployment/lab-hotl -n kagent --tail=150 > "$EVIDENCE_DIR/repair-agent.log"
  printf 'Private repair diagnostics captured\n'
}

verify_repair_evidence() {
  repair_state > /dev/null
  local mode=${EXPECT:-verified}
  local args=(--arg mode "$mode")
  if [[ "$mode" == revoked ]]; then
    [[ "${BEFORE:-}" =~ ^[a-zA-Z0-9_-]+$ && "${AFTER:-}" =~ ^[a-zA-Z0-9_-]+$ ]] || die 'Provide BEFORE and AFTER observation labels'
    args+=(--slurpfile before "$EVIDENCE_DIR/repair-observation-$BEFORE.json" --slurpfile after "$EVIDENCE_DIR/repair-observation-$AFTER.json")
  else
    args+=(--argjson before '[]' --argjson after '[]')
  fi
  jq -e "${args[@]}" -f "$LAB_DIR/scripts/verify-repair.jq" "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Repair evidence NOT PROVEN'
  printf 'PASS: independent repair evidence (%s)\n' "$mode"
}

hotl_diff() {
  assert_context
  [[ -f "$RUNTIME/hotl-enabled.json" ]] || die 'Install the repair tier first'
  jq '{apiVersion,kind,items:[.items[]|select(.kind!="Secret")]}' "$RUNTIME/hotl.json" > "$RUNTIME/hotl-diff.json"
  kubectl_read diff --server-side --field-manager=ok236-lab -f "$RUNTIME/hotl-diff.json" -f "$RUNTIME/repair-fixture.json" \
    -f "$LAB_DIR/manifests/hotl-agent.yaml" -f "$LAB_DIR/manifests/hotl-read-rbac.yaml" -f "$LAB_DIR/manifests/hotl-write-rbac.yaml" -f "$LAB_DIR/manifests/hotl-network.yaml"
}

# Refresh only the installed reporting binaries and HOTL instructions. Existing
# fixtures, ledgers, credentials, RBAC and network/admission policy are preserved.
hotl_report_refresh() {
  assert_context; evidence_dir
  hotl_stop
  build_executor
  local image_id image_config config_path name
  image_id=$(docker image inspect "$EXECUTOR_IMAGE" --format '{{.Id}}')
  # Kubernetes reports the image config digest; Docker Desktop may report an
  # OCI index digest as .Id. Derive and verify the config from the built archive.
  docker image save "$EXECUTOR_IMAGE" -o "$RUNTIME/report-image.tar"
  tar -xOf "$RUNTIME/report-image.tar" manifest.json > "$EVIDENCE_DIR/report-image-manifest.json"
  config_path=$(jq -er '[.[].Config]|unique|select(length==1)|.[0]' "$EVIDENCE_DIR/report-image-manifest.json")
  [[ "$config_path" =~ ^blobs/sha256/[a-f0-9]{64}$ || "$config_path" =~ ^[a-f0-9]{64}\.json$ ]] || die 'Unexpected image config path'
  tar -xOf "$RUNTIME/report-image.tar" "$config_path" > "$EVIDENCE_DIR/report-image-config.json"
  image_config="sha256:$(shasum -a 256 "$EVIDENCE_DIR/report-image-config.json" | awk '{print $1}')"
  [[ "${config_path##*/}" == "${image_config#sha256:}" || "$config_path" == "${image_config#sha256:}.json" ]] || die 'Image config content digest mismatch'
  assert_context
  kind load docker-image "$EXECUTOR_IMAGE" --name "$CLUSTER"
  # Step 9b: executor and witness run the engine image; only the trigger
  # (and the gateway) still run the old reporting binary.
  for name in trigger; do
    kubectl_read get deployment "lab-repair-$name" -n kagent-execution -o json > "$EVIDENCE_DIR/report-refresh-$name-before.json"
    jq -e --arg image "$EXECUTOR_IMAGE" --arg name "lab-repair-$name" '.spec.template.spec.serviceAccountName==$name and
      (.spec.template.spec.containers|length)==1 and .spec.template.spec.containers[0].image==$image' \
      "$EVIDENCE_DIR/report-refresh-$name-before.json" >/dev/null || die 'Unexpected installed repair identity/image'
    jq -n --arg id "$image_id" '{spec:{template:{metadata:{annotations:{"openkubes.io/source-image-id":$id}}}}}' > "$RUNTIME/report-refresh-patch.json"
    kubectl_mutate patch deployment "lab-repair-$name" -n kagent-execution --type=merge --patch-file "$RUNTIME/report-refresh-patch.json"
    kubectl_read rollout status "deployment/lab-repair-$name" -n kagent-execution --timeout=180s
    kubectl_read get pods -l "openkubes.io/component=lab-repair-$name" -n kagent-execution -o json > "$EVIDENCE_DIR/report-refresh-$name-pods.json"
    jq -e --arg id "$image_config" '[.items[]|select(.metadata.deletionTimestamp==null)] as $pods|($pods|length)==1 and
      all($pods[];all(.status.containerStatuses[];.imageID==$id and .ready))' "$EVIDENCE_DIR/report-refresh-$name-pods.json" >/dev/null || die 'New repair binary image not observed'
  done
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/hotl-agent.yaml" -f "$LAB_DIR/manifests/hotl-read-rbac.yaml" -f "$LAB_DIR/manifests/hotl-write-rbac.yaml"
  kubectl_read wait --for=condition=Ready agent/lab-hotl -n kagent --timeout=180s
  kubectl_read rollout status deployment/lab-hotl -n kagent --timeout=180s
  jq --arg id "$image_id" '(.items[]|select(.kind=="Deployment")|.spec.template.metadata.annotations["openkubes.io/source-image-id"])=$id' "$RUNTIME/hotl.json" > "$RUNTIME/hotl-report-next.json"
  mv "$RUNTIME/hotl-report-next.json" "$RUNTIME/hotl.json"
  jq --arg id "$image_id" '.image_id=$id' "$RUNTIME/hotl-enabled.json" > "$RUNTIME/hotl-report-enabled.json"
  mv "$RUNTIME/hotl-report-enabled.json" "$RUNTIME/hotl-enabled.json"
  gateway_setup
  kubectl_read get pods -l openkubes.io/component=runtime-gateway -n kagent -o json > "$EVIDENCE_DIR/report-refresh-gateway-pods.json"
  jq -e --arg id "$image_config" '[.items[]|select(.metadata.deletionTimestamp==null)] as $pods|($pods|length)==1 and
    all($pods[];.spec.serviceAccountName=="lab-runtime-gateway" and .spec.automountServiceAccountToken==false and
      all(.status.containerStatuses[];.imageID==$id and .ready))' "$EVIDENCE_DIR/report-refresh-gateway-pods.json" >/dev/null || die 'New model gateway identity/image not observed'
  repair_state > /dev/null
  jq -e '.stopped and all(.mandates[];.revoked)' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Repair authority must stay revoked during reporting refresh'
  printf 'PASS: reporting binaries refreshed; existing authority remains revoked\n'
}

test_hotl_json_mutations() {
  mkdir -p "$RUNTIME/go-cache"
  docker run --rm --network none -e GOTOOLCHAIN=local -v "$LAB_DIR/executor:/original:ro" \
    -v "$RUNTIME/go-cache:/root/.cache/go-build" -v "$LAB_DIR/tests/hotl-json-mutations.sh:/mutations.sh:ro" "$GO_BUILD_IMAGE" sh /mutations.sh
}
