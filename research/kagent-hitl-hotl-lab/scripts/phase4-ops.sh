#!/usr/bin/env bash
# Operator-only helpers. No agent has this script or the operator credential.

close_forward() {
  if [[ -n "${FORWARD_PID:-}" ]]; then
    kill "$FORWARD_PID" 2>/dev/null || true
    wait "$FORWARD_PID" 2>/dev/null || true
    FORWARD_PID=''
  fi
}

open_forward() {
  local resource=$1 ns=$2 remote=$3 retries=${4:-0} log_file attempt port
  while :; do
    assert_context
    log_file=$(mktemp "$RUNTIME/forward.XXXXXX")
    kubectl --kubeconfig "$KUBECONFIG" --context "$CONTEXT" -n "$ns" port-forward --address 127.0.0.1 "$resource" ":$remote" > "$log_file" 2>&1 &
    FORWARD_PID=$!
    trap close_forward EXIT
    port=''
    for attempt in {1..50}; do
      kill -0 "$FORWARD_PID" 2>/dev/null || break
      port=$(sed -n 's/^Forwarding from 127\.0\.0\.1:\([0-9]*\) .*/\1/p' "$log_file")
      if [[ "$port" =~ ^[0-9]+$ ]]; then
        FORWARD_BASE="http://127.0.0.1:$port"
        return
      fi
      sleep 0.2
    done
    close_forward
    # Immediately after a Docker restart the API can still list a Pod while
    # kubelet reconstructs its sandbox. Retry only this startup error.
    if (( retries > 0 )) && grep -q 'unable to upgrade connection: pod not found' "$log_file"; then
      retries=$((retries - 1))
      sleep 2
    else
      die "Owned port-forward did not become ready; see ${log_file##*/} in .runtime"
    fi
  done
}

operator_header() {
  local key
  key=$(cat "$RUNTIME/keys/operator")
  [[ "$key" =~ ^[a-f0-9]{64}$ ]] || die 'Invalid local operator credential'
  printf 'Authorization: Bearer %s\n' "$key" > "$RUNTIME/operator-header"
}

client_header() {
  local key
  key=$(cat "$RUNTIME/keys/client")
  [[ "$key" =~ ^[a-f0-9]{64}$ ]] || die 'Invalid local client credential'
  printf 'Authorization: Bearer %s\n' "$key" > "$RUNTIME/client-header"
}

named_permission() {
  local expected=$1 identity=$2 verb=$3 resource=$4 name=$5 subresource=${6:-} result rc=0
  local args=(auth can-i "$verb" "$resource/$name" --as="$identity" -n kagent-lab)
  [[ -z "$subresource" ]] || args+=(--subresource="$subresource")
  result=$(kubectl_read "${args[@]}") || rc=$?
  [[ "$result" == "$expected" && ( "$rc" == 0 || ( "$expected" == no && "$rc" == 1 ) ) ]] || die "Named permission mismatch: $identity $verb $resource/$name $subresource"
  printf 'PASS: %s %s %s/%s subresource=%s = %s\n' "$identity" "$verb" "$resource" "$name" "$subresource" "$result"
}

verify_hitl_rights() {
  local writer_expected=$1 identity ns resource verb
  local executor=system:serviceaccount:kagent-execution:lab-executor
  local verifier=system:serviceaccount:kagent-execution:lab-verifier
  local reader=system:serviceaccount:kagent-execution:lab-reader
  [[ "$(kubectl_read get deployment lab-executor -n kagent-execution -o jsonpath='{.spec.template.spec.serviceAccountName}')" == lab-executor ]] || die 'Unexpected executor identity'
  [[ "$(kubectl_read get deployment lab-verifier -n kagent-execution -o jsonpath='{.spec.template.spec.serviceAccountName}')" == lab-verifier ]] || die 'Unexpected verifier identity'
  [[ "$(kubectl_read get deployment lab-reader -n kagent-execution -o jsonpath='{.spec.template.spec.serviceAccountName}')" == lab-reader ]] || die 'Unexpected reader identity'
  named_permission no "$executor" get ingresses.networking.k8s.io lab-ingress
  named_permission no "$executor" get deployments.apps healthy
  check_permission no "$executor" list horizontalpodautoscalers.autoscaling kagent-lab
  named_permission "$writer_expected" "$executor" patch ingresses.networking.k8s.io lab-ingress
  named_permission "$writer_expected" "$executor" patch ingresses.networking.k8s.io lab-canary-ingress
  named_permission "$writer_expected" "$executor" patch deployments.apps healthy scale
  named_permission no "$executor" patch ingresses.networking.k8s.io foreign
  named_permission "$writer_expected" "$executor" patch deployments.apps foreign scale
  named_permission "$writer_expected" "$executor" patch deployments.apps healthy
  for identity in "$reader" "$verifier" "$executor"; do
    if [[ "$identity" != "$executor" ]]; then
      named_permission yes "$identity" get ingresses.networking.k8s.io lab-ingress
      named_permission yes "$identity" get deployments.apps healthy scale
      check_permission yes "$identity" list horizontalpodautoscalers.autoscaling kagent-lab
    fi
    check_permission no "$identity" patch ingresses.networking.k8s.io kagent-lab
    for resource in nodes namespaces persistentvolumes clusterroles.rbac.authorization.k8s.io clusterrolebindings.rbac.authorization.k8s.io customresourcedefinitions.apiextensions.k8s.io validatingwebhookconfigurations.admissionregistration.k8s.io mutatingwebhookconfigurations.admissionregistration.k8s.io; do
      for verb in get list create update patch delete; do check_permission no "$identity" "$verb" "$resource" kagent-lab; done
    done
    check_permission no "$identity" bind roles.rbac.authorization.k8s.io kagent-lab
    check_permission no "$identity" escalate roles.rbac.authorization.k8s.io kagent-lab
    for ns in kagent-lab default kagent kagent-execution; do
      for resource in pods deployments.apps secrets serviceaccounts roles.rbac.authorization.k8s.io rolebindings.rbac.authorization.k8s.io; do
        for verb in create update patch delete; do
          if [[ "$identity" == "$executor" && "$ns" == "kagent-lab" && "$resource" == "deployments.apps" && "$verb" == patch ]]; then
            check_permission "$writer_expected" "$identity" "$verb" "$resource" "$ns"
          else
            check_permission no "$identity" "$verb" "$resource" "$ns"
          fi
        done
      done
      check_permission no "$identity" get secrets "$ns"
      check_permission no "$identity" create pods/exec "$ns"
      check_permission no "$identity" create pods/portforward "$ns"
    done
  done
  named_permission yes "$reader" get daemonsets.apps diagnostic-fixture
  named_permission yes "$reader" get replicasets.apps diagnostic-fixture
  named_permission yes "$reader" get services diagnostic-fixture
  named_permission yes "$reader" get ingresses.networking.k8s.io diagnostic-fixture
  check_permission yes "$reader" list endpointslices.discovery.k8s.io kagent-lab
  named_permission yes "$verifier" get ingresses.networking.k8s.io lab-canary-ingress
  for identity in "$reader" "$verifier" "$executor" system:serviceaccount:kagent:lab-inspector; do
    for resource in daemonsets.apps replicasets.apps services endpointslices.discovery.k8s.io; do
      named_permission no "$identity" patch "$resource" diagnostic-fixture
    done
    if [[ "$identity" != "$executor" ]]; then
      named_permission no "$identity" patch ingresses.networking.k8s.io lab-canary-ingress
    fi
  done
  named_permission no "$reader" patch ingresses.networking.k8s.io lab-ingress
  named_permission no "$verifier" patch ingresses.networking.k8s.io lab-ingress
  named_permission no "$verifier" patch deployments.apps healthy scale
  named_permission no system:serviceaccount:kagent:lab-inspector patch ingresses.networking.k8s.io lab-ingress
  named_permission no system:serviceaccount:kagent:lab-inspector patch deployments.apps healthy scale
}

verify_hitl() {
  assert_context; evidence_dir
  verify_hitl_rights yes > "$EVIDENCE_DIR/hitl-rights-after.log"
  printf 'PASS: actual HITL executor, verifier and agent API rights\n'
}

hitl_state() {
  assert_context; evidence_dir
  kubectl_read rollout status deployment/healthy -n kagent-lab --timeout=120s
  kubectl_read get deployment healthy -n kagent-lab -o json > "$EVIDENCE_DIR/healthy-current.json"
  kubectl_read get ingress lab-ingress -n kagent-lab -o json > "$EVIDENCE_DIR/ingress-current.json"
  jq '{desired_replicas:.spec.replicas,ready_replicas:.status.readyReplicas,available_replicas:.status.availableReplicas,
    generation:.metadata.generation,observed_generation:.status.observedGeneration}' "$EVIDENCE_DIR/healthy-current.json"
  jq '{backend:.spec.rules[0].http.paths[0].backend.service.name,generation:.metadata.generation}' "$EVIDENCE_DIR/ingress-current.json"
}

hitl_install() {
  assert_context; evidence_dir
  build_executor
  gateway_setup
  verify_isolation
  command -v openssl >/dev/null || die 'Missing openssl for local credential generation'
  mkdir -p "$RUNTIME/keys"
  local cluster image_id
  cluster=$(jq -r '.cluster_uid' "$RUNTIME/owner.json")
  image_id=$(docker image inspect "$EXECUTOR_IMAGE" --format '{{.Id}}')
  if [[ ! -f "$RUNTIME/keys/cluster" || "$(cat "$RUNTIME/keys/cluster")" != "$cluster" ]]; then
    openssl rand -hex 32 > "$RUNTIME/keys/client"
    openssl rand -hex 32 > "$RUNTIME/keys/operator"
    openssl rand -hex 32 > "$RUNTIME/keys/diagnose"
    openssl rand -hex 32 > "$RUNTIME/keys/reader-client"
    printf '%s\n' "$cluster" > "$RUNTIME/keys/cluster"
  fi
  if [[ ! -s "$RUNTIME/keys/diagnose" ]]; then openssl rand -hex 32 > "$RUNTIME/keys/diagnose"; fi
  # Step 9a: the executor and witness run the engine image; the witness signs
  # with its own Ed25519 key, the ledger signs audit exports with another.
  build_control_plane
  local cp_image_id
  cp_image_id=$(docker image inspect "$CONTROL_PLANE_IMAGE" --format '{{.Id}}')
  if [[ ! -s "$RUNTIME/keys/reader-client" ]]; then openssl rand -hex 32 > "$RUNTIME/keys/reader-client"; fi
  if [[ ! -s "$RUNTIME/keys/witness-client" ]]; then openssl rand -hex 32 > "$RUNTIME/keys/witness-client"; fi
  if [[ ! -s "$RUNTIME/keys/witness.key" ]]; then
    rm -f "$RUNTIME/keys/witness.pub" "$RUNTIME/keys/audit.key"
    docker run --rm --network none --user "$(id -u):$(id -g)" -v "$RUNTIME/keys:/out" "$CONTROL_PLANE_IMAGE" lab keygen /out
  fi
  jq -n --arg image "$EXECUTOR_IMAGE" --arg image_id "$image_id" --arg cluster "$cluster" \
    --arg cp_image "$CONTROL_PLANE_IMAGE" --arg cp_image_id "$cp_image_id" \
    --rawfile client "$RUNTIME/keys/client" --rawfile operator "$RUNTIME/keys/operator" --rawfile diagnose "$RUNTIME/keys/diagnose" \
    --rawfile reader_client "$RUNTIME/keys/reader-client" --rawfile witness_client "$RUNTIME/keys/witness-client" --rawfile witness_key "$RUNTIME/keys/witness.key" \
    --rawfile witness_pub "$RUNTIME/keys/witness.pub" --rawfile audit_key "$RUNTIME/keys/audit.key" \
    --rawfile policy "$LAB_DIR/../ok-control-plane/spec/examples/kagent-lab.policy.yaml" \
    -f "$LAB_DIR/scripts/hitl.jq" > "$RUNTIME/hitl.json"
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$RUNTIME/hitl.json"
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/hitl-read-rbac.yaml"
  kubectl_read rollout status deployment/lab-executor -n kagent-execution --timeout=180s
  kubectl_read rollout status deployment/lab-reader -n kagent-execution --timeout=180s
  kubectl_read rollout status deployment/lab-verifier -n kagent-execution --timeout=180s
  PROBE_EXECUTOR=true verify_isolation
  # On a fresh install, verify that the server still has no mutation permission.
  if ! kubectl_read get role hitl-execute -n kagent-lab >/dev/null 2>&1; then
    verify_hitl_rights no > "$EVIDENCE_DIR/hitl-rights-before.log"
  fi
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/hitl-write-rbac.yaml"
  verify_hitl_rights yes > "$EVIDENCE_DIR/hitl-rights-after.log"
  local canary
  canary=$(kubectl_read get ingress lab-canary-ingress -n kagent-lab --ignore-not-found -o name)
  if [[ -z "$canary" ]]; then
    jq -n --arg image "$FIXTURE_IMAGE" -f "$LAB_DIR/scripts/fixtures.jq" |
      jq -e '.items[] | select(.kind=="Ingress" and .metadata.name=="lab-canary-ingress")' |
      kubectl_mutate create -f -
  fi
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/hitl-agent.yaml" -f "$LAB_DIR/manifests/incident-agent.yaml" -f "$LAB_DIR/manifests/operations-observer.yaml"
  kubectl_read wait --for=condition=Accepted agent/lab-hitl -n kagent --timeout=180s
  kubectl_read wait --for=condition=Ready agent/lab-hitl -n kagent --timeout=180s
  kubectl_read rollout status deployment/lab-hitl -n kagent --timeout=180s
  kubectl_read get deployment lab-hitl -n kagent -o json > "$EVIDENCE_DIR/hitl-runtime-deployment.json"
  jq -e '.spec.template.metadata.labels.kagent == "lab-hitl" and
    .spec.template.spec.serviceAccountName == "lab-inspector" and
    ([.spec.template.spec.containers[].env[] | select(.name == "KAGENT_URL") | .value] |
      length == 1 and .[0] == "http://lab-runtime-gateway.kagent:8083")' \
    "$EVIDENCE_DIR/hitl-runtime-deployment.json" >/dev/null || die 'Runtime policy selector, API token isolation or management gateway NOT PROVEN'
  [[ "$(kubectl_read get serviceaccount lab-inspector -n kagent -o jsonpath='{.automountServiceAccountToken}')" == false ]] || die 'Default API token is not disabled on the runtime ServiceAccount'
  kubectl_read get pods -l kagent=lab-hitl -n kagent -o json > "$EVIDENCE_DIR/hitl-runtime-pods.json"
  jq -e '.items | length > 0 and all(.[];
    all(.spec.volumes[]?; (.name | startswith("kube-api-access-") | not)) and
    all(.spec.volumes[]?.projected.sources[]?.serviceAccountToken? | select(. != null); .audience == "kagent"))' \
    "$EVIDENCE_DIR/hitl-runtime-pods.json" >/dev/null || die 'Unexpected Kubernetes API token mounted in the actual runtime Pod'
  jq -n --arg cluster "$cluster" --arg image "$image_id" '{cluster_uid:$cluster,image_id:$image}' > "$RUNTIME/hitl-enabled.json"
  printf 'PASS: narrow HITL executor on the engine, separate signing witness and native UI agent installed\n'
}

# build_control_plane builds the engine image offline and loads it into the lab.
build_control_plane() {
  make -C "$LAB_DIR/../ok-control-plane" image IMAGE="$CONTROL_PLANE_IMAGE" GO_BUILD_IMAGE="$GO_BUILD_IMAGE"
  kind load docker-image "$CONTROL_PLANE_IMAGE" --name "$CLUSTER"
}

capture_session() {
  evidence_dir
  [[ "${SESSION:-}" =~ ^[a-f0-9-]{36}$ ]] || die 'Set SESSION to the native UI session UUID'
  open_forward service/kagent-controller kagent 8083
  curl -fsS --connect-timeout 3 --max-time 20 "$FORWARD_BASE/api/sessions/$SESSION?user_id=admin%40kagent.dev&limit=-1&order=asc" > "$EVIDENCE_DIR/session-$SESSION.json"
  curl -fsS --connect-timeout 3 --max-time 20 "$FORWARD_BASE/api/sessions/$SESSION/tasks?user_id=admin%40kagent.dev" > "$EVIDENCE_DIR/tasks-$SESSION.json"
  close_forward
  printf 'PASS: native UI session and tasks captured outside Git\n'
}

verify_session() {
  [[ "${PROPOSAL:-}" =~ ^[a-f0-9]{32}$ && -n "${REASON:-}" ]] || die 'Set PROPOSAL and the exact REASON'
  capture_session
  jq -e --arg proposal "$PROPOSAL" --arg reason "$REASON" --arg session "$SESSION" \
    --slurpfile tasks "$EVIDENCE_DIR/tasks-$SESSION.json" -f "$LAB_DIR/scripts/verify-session.jq" \
    "$EVIDENCE_DIR/session-$SESSION.json" > "$EVIDENCE_DIR/verified-session-$SESSION.json" || die 'Native rejection trace FAILED'
  cat "$EVIDENCE_DIR/verified-session-$SESSION.json"
}

hitl_debug() {
  assert_context; evidence_dir
  kubectl_read get pods,deployments,events -n kagent-execution -o json > "$EVIDENCE_DIR/hitl-details.json"
  local deployment
  for deployment in lab-hitl lab-runtime-gateway; do
    kubectl_read logs "deployment/$deployment" -n kagent --tail=150 > "$EVIDENCE_DIR/$deployment.log"
  done
  kubectl_read logs deployment/lab-executor -n kagent-execution --tail=100 > "$EVIDENCE_DIR/lab-executor.log"
  printf 'Private HITL diagnostics captured\n'
}

approval_state() {
  evidence_dir; operator_header
  open_forward deployment/lab-executor kagent-execution 9090
  curl -fsS --connect-timeout 3 --max-time 20 -H "@$RUNTIME/operator-header" "$FORWARD_BASE/state" > "$EVIDENCE_DIR/ledger-latest.json"
  close_forward
  jq '{schema,engine,cluster_uid,proposals,grants,events,verifications}' "$EVIDENCE_DIR/ledger-latest.json"
}

approval_decision() {
  local decision=$1 ttl=${TTL_SECONDS:-120}
  evidence_dir; operator_header
  [[ "$ttl" =~ ^[0-9]+$ ]] || die 'TTL_SECONDS must be an integer'
  if [[ "$decision" == revoke ]]; then
    [[ "${APPROVAL:-}" =~ ^[a-f0-9]{32}$ ]] || die 'Set APPROVAL to a recorded approval ID'
    jq -n --arg grant "$APPROVAL" '{decision:"revoke",approval_id:$grant}' > "$RUNTIME/operator-request.json"
  else
    [[ "${PROPOSAL:-}" =~ ^[a-f0-9]{32}$ && "${DIGEST:-}" =~ ^[a-f0-9]{64}$ ]] || die 'Set the exact PROPOSAL and DIGEST from the native UI proposal'
    jq -n --arg id "$PROPOSAL" --arg digest "$DIGEST" --arg decision "$decision" --arg reason "${REASON:-}" --argjson ttl "$ttl" \
      '{proposal_id:$id,digest:$digest,mode:"one-time",decision:$decision,reason:$reason,ttl_seconds:$ttl}' > "$RUNTIME/operator-request.json"
  fi
  open_forward deployment/lab-executor kagent-execution 9090
  curl -fsS --connect-timeout 3 --max-time 25 -H "@$RUNTIME/operator-header" -H 'Content-Type: application/json' \
    --data-binary "@$RUNTIME/operator-request.json" "$FORWARD_BASE/decision" > "$EVIDENCE_DIR/last-operator-decision.json"
  close_forward
  cat "$EVIDENCE_DIR/last-operator-decision.json"
}

observe_change() {
  evidence_dir; operator_header
  local action=${ACTION:-set_ingress_backend} name=${TARGET:-lab-ingress} label=${OBSERVATION:-latest}
  [[ "$label" =~ ^[a-zA-Z0-9_-]+$ ]] || die 'Invalid observation file label'
  if [[ -n "${OBSERVE_PROPOSAL_FILE:-}" ]]; then
    jq -e '.change' "$OBSERVE_PROPOSAL_FILE" > "$RUNTIME/observe-request.json"
  elif [[ "$action" == set_deployment_replicas ]]; then
    jq -n --arg name "$name" '{action:"set_deployment_replicas",namespace:"kagent-lab",name:$name,replicas:2}' > "$RUNTIME/observe-request.json"
  elif [[ "$action" == set_ingress_backend ]]; then
    jq -n --arg name "$name" '{action:"set_ingress_backend",namespace:"kagent-lab",name:$name,backend:"healthy-alt"}' > "$RUNTIME/observe-request.json"
  else die 'Unsupported observation action'; fi
  open_forward deployment/lab-verifier kagent-execution 9090
  curl -fsS --connect-timeout 3 --max-time 25 -H "@$RUNTIME/operator-header" -H 'Content-Type: application/json' \
    --data-binary "@$RUNTIME/observe-request.json" "$FORWARD_BASE/observe" > "$EVIDENCE_DIR/observation-$label.json"
  close_forward
  cat "$EVIDENCE_DIR/observation-$label.json"
}

mcp_request() {
  evidence_dir; client_header
  [[ -f "$RUNTIME/mcp-request.json" ]] || die 'Prepare the MCP request JSON locally first'
  open_forward service/lab-executor kagent-execution 8080
  curl -fsS --connect-timeout 3 --max-time 30 -H "@$RUNTIME/client-header" -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
    --data-binary "@$RUNTIME/mcp-request.json" "$FORWARD_BASE/mcp" > "$EVIDENCE_DIR/mcp-latest.json"
  close_forward
  cat "$EVIDENCE_DIR/mcp-latest.json"
}

verify_evidence() {
  [[ "${PROPOSAL:-}" =~ ^[a-f0-9]{32}$ ]] || die 'Set PROPOSAL'
  [[ "${BEFORE:-}" =~ ^[a-zA-Z0-9_-]+$ && "${AFTER:-}" =~ ^[a-zA-Z0-9_-]+$ ]] || die 'Set BEFORE and AFTER observation labels'
  [[ "${EXPECT:-}" == approved || "${EXPECT:-}" == rejected ]] || die 'EXPECT must be approved or rejected'
  approval_state > /dev/null
  jq -e -n --arg id "$PROPOSAL" --arg expect "$EXPECT" \
    --slurpfile ledger "$EVIDENCE_DIR/ledger-latest.json" \
    --slurpfile before "$EVIDENCE_DIR/observation-$BEFORE.json" \
    --slurpfile after "$EVIDENCE_DIR/observation-$AFTER.json" \
    -f "$LAB_DIR/scripts/verify-evidence.jq" > "$EVIDENCE_DIR/verified-$PROPOSAL.json" || die 'Independent evidence correlation FAILED'
  cat "$EVIDENCE_DIR/verified-$PROPOSAL.json"
}

verify_final_report() {
  case "${TOOL:-}" in get_proposal|execute_repair|inspect_repair) ;; *) die 'Set TOOL to the actual final report source' ;; esac
  capture_session
  local profile=${FINAL_PROFILE:-plain-v1} source="$EVIDENCE_DIR/session-$SESSION.json"
  case "$profile" in
    plain-v1) ;;
    json-report-v1)
      source="$EVIDENCE_DIR/session-report-adapted-$SESSION.json"
      jq -e -f "$LAB_DIR/scripts/adapt-final-report-json.jq" "$EVIDENCE_DIR/session-$SESSION.json" > "$source" || die 'Invalid JSON final report delivery'
      ;;
    raw-json-report-v1)
      source="$EVIDENCE_DIR/session-raw-report-adapted-$SESSION.json"
      jq -e -f "$LAB_DIR/scripts/adapt-final-report-raw-json.jq" "$EVIDENCE_DIR/session-$SESSION.json" > "$source" || die 'Invalid raw JSON final report delivery'
      ;;
    *) die 'Unsupported final report profile' ;;
  esac
  jq -e --arg tool "$TOOL" --slurpfile tasks "$EVIDENCE_DIR/tasks-$SESSION.json" \
    -f "$LAB_DIR/scripts/verify-final-report.jq" "$source" \
    > "$EVIDENCE_DIR/final-report-$SESSION.json" || die 'Final answer is not grounded in its actual tool report'
  jq --arg profile "$profile" ' . + {delivery_profile:$profile,raw_native_session_preserved:true}' "$EVIDENCE_DIR/final-report-$SESSION.json"
}

test_report_mutation() {
  evidence_dir
  [[ "${SESSION:-}" =~ ^[a-f0-9-]{36}$ ]] || die 'Set a captured SESSION'
  case "${TOOL:-}" in get_proposal|execute_repair|inspect_repair) ;; *) die 'Set TOOL to the actual final report source' ;; esac
  local adapter=''
  case "${FINAL_PROFILE:-plain-v1}" in plain-v1) ;; json-report-v1) adapter="$LAB_DIR/scripts/adapt-final-report-json.jq" ;; raw-json-report-v1) adapter="$LAB_DIR/scripts/adapt-final-report-raw-json.jq" ;; *) die 'Unsupported final report profile' ;; esac
  bash "$LAB_DIR/tests/report-mutations.sh" "$EVIDENCE_DIR" "$SESSION" "$TOOL" "$LAB_DIR/scripts/verify-final-report.jq" "$adapter"
}
