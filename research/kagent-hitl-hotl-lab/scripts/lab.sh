#!/usr/bin/env bash
# Local lab lifecycle. Never read or modify the user's default kubeconfig.
set -euo pipefail
umask 077
LAB_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)
RUNTIME="$LAB_DIR/.runtime"
CLUSTER=ok-hitl-hotl-lab
CONTEXT=kind-ok-hitl-hotl-lab
KUBECONFIG="$RUNTIME/kubeconfig"
export KUBECONFIG
export HELM_CONFIG_HOME="$RUNTIME/helm/config"
export HELM_CACHE_HOME="$RUNTIME/helm/cache"
export HELM_DATA_HOME="$RUNTIME/helm/data"
export KIND_EXPERIMENTAL_PROVIDER=docker

die() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

load_env() {
  local file line key value
  for file in "$LAB_DIR/.env.example" "$LAB_DIR/.env"; do
    [[ -f "$file" ]] || continue
    while IFS= read -r line || [[ -n "$line" ]]; do
      case "$line" in ''|'#'*) continue ;; esac
      [[ "$line" == *=* ]] || die "Invalid configuration line in $(basename "$file")"
      key=${line%%=*}; value=${line#*=}
      case "$key" in
        KAGENT_VERSION|KAGENT_CHART_SHA256|KAGENT_CRDS_SHA256|CILIUM_VERSION|CILIUM_CHART_SHA256|KYVERNO_VERSION|KYVERNO_APP_VERSION|KYVERNO_CHART_SHA256|KYVERNO_CLI_IMAGE|GO_BUILD_IMAGE|EXECUTOR_IMAGE|CONTROL_PLANE_IMAGE|KIND_NODE_IMAGE|CONNECTIVITY_IMAGE|FIXTURE_IMAGE|MODEL_PROVIDER|MODEL_NAME|MODEL_NUM_CTX|MODEL_HOST_URL|MODEL_CLUSTER_URL|MODEL_API_KEY|UI_PORT|ADMISSION_POLICY) ;;
        EVAL_MODELS|EVAL_REPEATS|EVAL_SEED|EVAL_TEMPERATURE|EVAL_NUM_PREDICT|EVAL_TIMEOUT_SECONDS) ;;
        *) die "Unknown configuration key: $key" ;;
      esac
      export "$key=$value"
    done < "$file"
  done
  [[ "$KAGENT_VERSION" == 0.9.12 ]] || die 'Only kagent 0.9.12 is allowed'
  [[ "$MODEL_PROVIDER" == Ollama || "$MODEL_PROVIDER" == OpenAI ]] || die 'Unsupported model provider'
  [[ "$MODEL_NAME" =~ ^[a-zA-Z0-9._:/-]+$ ]] || die 'Invalid model name'
  [[ "$MODEL_NUM_CTX" =~ ^[0-9]+$ ]] || die 'Invalid model context size'
  [[ "$UI_PORT" =~ ^[0-9]+$ ]] && (( UI_PORT > 1024 && UI_PORT < 65536 )) || die 'Invalid UI port'
  [[ "${CONTROL_PLANE_IMAGE:-}" =~ ^[a-z0-9][a-z0-9._/-]*:[a-zA-Z0-9._-]+$ ]] || die 'Invalid CONTROL_PLANE_IMAGE'
  [[ "${ADMISSION_POLICY:-required}" == required || "$ADMISSION_POLICY" == absent ]] || die 'ADMISSION_POLICY must be required or absent'
  [[ "$KIND_NODE_IMAGE" =~ ^kindest/node:v[0-9.]+@sha256:[a-f0-9]{64}$ ]] || die 'Pin the kind node image by digest'
  for value in "$MODEL_HOST_URL" "$MODEL_CLUSTER_URL"; do
    [[ "$value" =~ ^https?://[a-zA-Z0-9.:-]+(/[a-zA-Z0-9._/-]*)?$ ]] || die 'Use an HTTP(S) URL without embedded credentials'
  done
  [[ ! -L "$RUNTIME" ]] || die 'Runtime directory must not be a symlink'
  mkdir -p "$RUNTIME"
}

model_check() {
  local response
  response=$(mktemp "$RUNTIME/model-check.XXXXXX")
  if [[ "$MODEL_PROVIDER" == Ollama ]]; then
    if ! curl -fsS --connect-timeout 3 --max-time 15 "$MODEL_HOST_URL/api/tags" > "$response"; then
      rm -f "$response"; die 'Model endpoint unreachable; no provider fallback'
    fi
    if ! jq -e --arg model "$MODEL_NAME" '.models | any(.name == $model)' "$response" >/dev/null; then
      rm -f "$response"; die 'Configured model missing; use make model-pull explicitly or select a model in .env'
    fi
    jq -c --arg model "$MODEL_NAME" '.models[] | select(.name == $model) | {name,digest}' "$response"
  else
    [[ -n "$MODEL_API_KEY" ]] || { rm -f "$response"; die 'MODEL_API_KEY is required for OpenAI'; }
    # Do not put API keys in process arguments or diagnostic output.
    printf 'Authorization: Bearer %s\n' "$MODEL_API_KEY" > "$RUNTIME/model-header"
    if ! curl -fsS --connect-timeout 3 --max-time 15 -H "@$RUNTIME/model-header" "$MODEL_HOST_URL/models" > "$response"; then
      rm -f "$response" "$RUNTIME/model-header"; die 'Model endpoint unreachable; no provider fallback'
    fi
    rm -f "$RUNTIME/model-header"
    jq -e --arg model "$MODEL_NAME" '.data | any(.id == $model)' "$response" >/dev/null || { rm -f "$response"; die 'Configured model missing'; }
  fi
  rm -f "$response"
  printf 'PASS: configured model is available (tool calling NOT PROVEN)\n'
}

preflight() {
  local tool missing=0
  for tool in bash make docker kind kubectl helm git jq yamllint curl shasum rg; do
    if command -v "$tool" >/dev/null; then printf 'PASS: %s available\n' "$tool";
    else printf 'FAIL: missing %s\n' "$tool"; missing=1; fi
  done
  [[ "$missing" == 0 ]] || die 'Install missing tools explicitly before continuing'
  docker version --format 'Docker client={{.Client.Version}} server={{.Server.Version}}' || die 'Docker unavailable; start Docker Desktop outside the sandbox'
  kind version
  kubectl version --client -o json | jq -r '.clientVersion.gitVersion'
  helm version --short
  git --version
  model_check
}

kubectl_read() { kubectl --kubeconfig "$KUBECONFIG" --context "$CONTEXT" "$@"; }

assert_cluster_config() {
  [[ -f "$RUNTIME/owner.json" && ! -L "$RUNTIME/owner.json" ]] || die 'Missing regular ownership record; refusing cluster access'
  [[ -f "$KUBECONFIG" && ! -L "$KUBECONFIG" ]] || die 'Missing regular dedicated kubeconfig'
  local actual server
  actual=$(kubectl --kubeconfig "$KUBECONFIG" config current-context)
  [[ "$actual" == "$CONTEXT" ]] || die 'Unexpected Kubernetes context; refusing cluster access'
  server=$(kubectl --kubeconfig "$KUBECONFIG" config view --minify -o json | jq -er '.clusters[0].cluster.server')
  [[ "$server" == "$(jq -er '.server' "$RUNTIME/owner.json")" ]] || die 'API server changed; refusing cluster access'
}

owned_container_id() {
  local node_id
  node_id=$(docker inspect "$CLUSTER-control-plane" --format '{{.Id}}')
  [[ "$node_id" == "$(jq -er '.container_id' "$RUNTIME/owner.json")" ]] || die 'Cluster container changed; refusing cluster access'
  [[ "$(docker inspect "$node_id" --format '{{index .Config.Labels "io.x-k8s.kind.cluster"}}')" == "$CLUSTER" ]] || die 'Unexpected kind ownership label'
  printf '%s\n' "$node_id"
}

assert_context() {
  assert_cluster_config
  owned_container_id > /dev/null
  [[ "$(kubectl_read get namespace kube-system -o jsonpath='{.metadata.uid}')" == "$(jq -er '.cluster_uid' "$RUNTIME/owner.json")" ]] || die 'Cluster UID changed; refusing cluster access'
}

kubectl_mutate() { assert_context; kubectl_read "$@"; }
helm_mutate() { assert_context; helm --kubeconfig "$KUBECONFIG" --kube-context "$CONTEXT" "$@"; }

evidence_dir() {
  if [[ ! -f "$RUNTIME/evidence-dir" ]]; then
    mktemp -d "${TMPDIR:-/tmp}/ok236-evidence.XXXXXX" > "$RUNTIME/evidence-dir"
  fi
  EVIDENCE_DIR=$(cat "$RUNTIME/evidence-dir")
  [[ -d "$EVIDENCE_DIR" && "$EVIDENCE_DIR" != "$LAB_DIR"* ]] || die 'Evidence must remain outside the repository'
}

charts() {
  mkdir -p "$RUNTIME/charts"
  local name chart expected
  for name in kagent-crds kagent; do
    chart="$RUNTIME/charts/$name-$KAGENT_VERSION.tgz"
    if [[ ! -f "$chart" ]]; then
      helm pull "oci://ghcr.io/kagent-dev/kagent/helm/$name" --version "$KAGENT_VERSION" --destination "$RUNTIME/charts"
    fi
    [[ "$(helm show chart "$chart" | awk '/^version:/ {gsub(/"/, "", $2); print $2}')" == "$KAGENT_VERSION" ]] || die 'Unexpected chart version'
    expected=$KAGENT_CHART_SHA256
    [[ "$name" != kagent-crds ]] || expected=$KAGENT_CRDS_SHA256
    [[ "$(shasum -a 256 "$chart" | awk '{print $1}')" == "$expected" ]] || die 'Chart digest mismatch'
    shasum -a 256 "$chart"
  done
}

create_cluster() {
  local clusters docker_host
  docker_host=$(docker context inspect --format '{{.Endpoints.docker.Host}}')
  [[ "$docker_host" == unix://* ]] || die 'Only a local Docker socket is allowed'
  clusters=$(kind get clusters)
  if printf '%s\n' "$clusters" | grep -qx "$CLUSTER"; then
    assert_context
    return
  fi
  [[ ! -e "$RUNTIME/owner.json" && ! -e "$KUBECONFIG" ]] || die 'Stale cluster ownership/config; review it before recreating'
  # Bootstrap exception: no context exists yet. The fixed cluster name and a new
  # private kubeconfig prevent any use of the user's current cluster.
  [[ "$CLUSTER" == ok-hitl-hotl-lab && "$CONTEXT" == kind-ok-hitl-hotl-lab ]] || die 'Invalid bootstrap target'
  printf '%s\n' 'kind: Cluster' 'apiVersion: kind.x-k8s.io/v1alpha4' 'networking:' '  apiServerAddress: "127.0.0.1"' '  disableDefaultCNI: true' 'nodes:' '  - role: control-plane' > "$RUNTIME/kind.yaml"
  kind create cluster --name "$CLUSTER" --image "$KIND_NODE_IMAGE" \
    --config "$RUNTIME/kind.yaml" --kubeconfig "$KUBECONFIG" --wait 0s
  [[ "$(kubectl --kubeconfig "$KUBECONFIG" config current-context)" == "$CONTEXT" ]] || die 'Bootstrap produced unexpected context'
  jq -n \
    --arg server "$(kubectl --kubeconfig "$KUBECONFIG" config view --minify -o json | jq -er '.clusters[0].cluster.server')" \
    --arg container_id "$(docker inspect "$CLUSTER-control-plane" --format '{{.Id}}')" \
    --arg cluster_uid "$(kubectl_read get namespace kube-system -o jsonpath='{.metadata.uid}')" \
    '{server:$server,container_id:$container_id,cluster_uid:$cluster_uid}' > "$RUNTIME/owner.json"
  assert_context
}

render_values() {
  jq -n --arg host 'http://lab-runtime-gateway.kagent.svc.cluster.local:8091' --arg model "$MODEL_NAME" --arg ctx "$MODEL_NUM_CTX" \
    '{registry:"ghcr.io",providers:{default:"ollama",ollama:{provider:"Ollama",model:$model,config:{host:$host,options:{num_ctx:$ctx}}}},
      controller:{auth:{mode:"unsecure"},env:[{name:"KAGENT_CONTROLLER_NAME",value:"lab-runtime-gateway"}]},database:{postgres:{vectorEnabled:false,bundled:{enabled:true,storage:"500Mi"}}},
      "kagent-tools":{enabled:true,tools:{enabledTools:["k8s"],args:["--read-only"]},rbac:{create:false,readOnly:true,allowSecrets:false}},
      "k8s-agent":{enabled:false},"kgateway-agent":{enabled:false},"istio-agent":{enabled:false},"promql-agent":{enabled:false},
      "observability-agent":{enabled:false},"argo-rollouts-agent":{enabled:false},"helm-agent":{enabled:false},
      "cilium-policy-agent":{enabled:false},"cilium-manager-agent":{enabled:false},"cilium-debug-agent":{enabled:false},
      "grafana-mcp":{enabled:false},querydoc:{enabled:false}}' > "$RUNTIME/values.json"
  if [[ "$MODEL_PROVIDER" == OpenAI ]]; then
    [[ -n "$MODEL_API_KEY" ]] || die 'MODEL_API_KEY required'
    jq '.providers.default="openAI" | .providers.openAI={provider:"OpenAI",model:env.MODEL_NAME,apiKey:env.MODEL_API_KEY,config:{baseUrl:"http://lab-runtime-gateway.kagent.svc.cluster.local:8091"}}' \
      "$RUNTIME/values.json" > "$RUNTIME/values.next.json"
    mv "$RUNTIME/values.next.json" "$RUNTIME/values.json"
  fi
}

model_pod_check() {
  local path
  path=/api/tags
  [[ "$MODEL_PROVIDER" == Ollama ]] || path=/models
  # The probe has no Kubernetes token and never receives provider credentials.
  jq -n --arg url "$MODEL_CLUSTER_URL$path" --arg image "$CONNECTIVITY_IMAGE" '{apiVersion:"v1",kind:"Pod",metadata:{name:"model-connectivity",namespace:"kagent-lab"},
    spec:{automountServiceAccountToken:false,restartPolicy:"Never",securityContext:{runAsNonRoot:true,runAsUser:65532,seccompProfile:{type:"RuntimeDefault"}},
    containers:[{name:"probe",image:$image,args:["--silent","--show-error","--output","/dev/null","--connect-timeout","5","--max-time","15",$url],
    securityContext:{allowPrivilegeEscalation:false,readOnlyRootFilesystem:true,capabilities:{drop:["ALL"]}},resources:{requests:{cpu:"10m",memory:"16Mi"},limits:{cpu:"100m",memory:"64Mi"}}}]}}' > "$RUNTIME/model-probe.json"
  kubectl_mutate delete pod model-connectivity -n kagent-lab --ignore-not-found --wait=true >/dev/null
  kubectl_mutate create -f "$RUNTIME/model-probe.json"
  local attempt phase
  for attempt in {1..60}; do
    phase=$(kubectl_read get pod model-connectivity -n kagent-lab -o jsonpath='{.status.phase}')
    [[ "$phase" != Failed ]] || die 'Model is unreachable from kind; stop without switching providers'
    if [[ "$phase" == Succeeded ]]; then printf 'PASS: model endpoint reachable from kind pod\n'; return; fi
    sleep 2
  done
  die 'Model pod connectivity NOT PROVEN; probe did not complete'
}

check_permission() {
  local expected=$1 identity=$2 verb=$3 resource=$4 namespace=$5 result rc=0
  local args=(auth can-i "$verb" "${resource%%/*}" --as="$identity" -n "$namespace")
  [[ "$resource" != */* ]] || args+=(--subresource="${resource#*/}")
  result=$(kubectl_read "${args[@]}") || rc=$?
  [[ "$result" == "$expected" ]] || die "Permission mismatch: $identity $verb $resource in $namespace (expected $expected)"
  [[ "$rc" == 0 || ( "$expected" == no && "$rc" == 1 ) ]] || die 'Authorization query failed'
  printf 'PASS: %s %s %s in %s = %s\n' "$identity" "$verb" "$resource" "$namespace" "$result"
}

verify() {
  assert_context
  local name resource verb namespace identity
  kubectl_read get modelconfig default-model-config -n kagent -o json | jq -e '
    .spec.provider == env.MODEL_PROVIDER and .spec.model == env.MODEL_NAME and
    (if env.MODEL_PROVIDER == "Ollama" then .spec.ollama.host == "http://lab-runtime-gateway.kagent.svc.cluster.local:8091" and .spec.ollama.options.num_ctx == env.MODEL_NUM_CTX else .spec.openAI.baseUrl == "http://lab-runtime-gateway.kagent.svc.cluster.local:8091" end)' >/dev/null || die 'Installed model configuration does not match .env'
  for name in kagent-controller kagent-ui kagent-tools kagent-postgresql; do
    kubectl_read rollout status "deployment/$name" -n kagent --timeout=180s
  done
  kubectl_read get serviceaccount kagent-tools -n kagent >/dev/null
  [[ "$(kubectl_read get deployment kagent-tools -n kagent -o jsonpath='{.spec.template.spec.serviceAccountName}')" == kagent-tools ]] || die 'Unexpected executing identity for the read tools'
  identity=system:serviceaccount:kagent:kagent-tools
  for resource in pods pods/log events services deployments.apps replicasets.apps ingresses.networking.k8s.io; do
    check_permission yes "$identity" get "$resource" kagent-lab
  done
  for namespace in kagent-lab default kagent kube-system; do
    for resource in pods deployments.apps ingresses.networking.k8s.io secrets serviceaccounts roles.rbac.authorization.k8s.io rolebindings.rbac.authorization.k8s.io; do
      for verb in create update patch delete; do check_permission no "$identity" "$verb" "$resource" "$namespace"; done
    done
    check_permission no "$identity" get secrets "$namespace"
    check_permission no "$identity" get serviceaccounts "$namespace"
    check_permission no "$identity" get roles.rbac.authorization.k8s.io "$namespace"
    check_permission no "$identity" get rolebindings.rbac.authorization.k8s.io "$namespace"
    [[ "$namespace" == kagent-lab ]] || check_permission no "$identity" get pods "$namespace"
  done
  for resource in pods secrets deployments.apps ingresses.networking.k8s.io; do
    check_permission no system:serviceaccount:kagent:lab-inspector get "$resource" kagent-lab
  done
  for resource in nodes namespaces clusterroles.rbac.authorization.k8s.io clusterrolebindings.rbac.authorization.k8s.io; do
    check_permission no "$identity" get "$resource" kagent-lab
    for verb in create update patch delete; do check_permission no "$identity" "$verb" "$resource" kagent-lab; done
  done
  model_pod_check
  verify_fixtures
  printf 'PASS: lab readiness, namespace scope, API authorization and fixture checks\n'
}

verify_fixtures() {
  kubectl_read rollout status deployment/healthy -n kagent-lab --timeout=180s
  kubectl_read wait --for=condition=Accepted agent/lab-inspector -n kagent --timeout=180s
  kubectl_read wait --for=condition=Ready agent/lab-inspector -n kagent --timeout=180s
  [[ "$(kubectl_read get deployment lab-inspector -n kagent -o jsonpath='{.spec.template.spec.serviceAccountName}')" == lab-inspector ]] || die 'Unexpected runtime identity'
  # kagent injects its own token with audience "kagent". Reject default API
  # tokens; do not confuse the required internal token with API authorization.
  kubectl_read get pods -n kagent -l kagent=lab-inspector -o json | jq -e '.items | length > 0 and all(.[]; all(.spec.volumes[]?; all(.projected.sources[]?; (has("serviceAccountToken") | not) or .serviceAccountToken.audience == "kagent")))' >/dev/null || die 'Agent unexpectedly has a Kubernetes API token mount'
  kubectl_read get ingress lab-ingress -n kagent-lab -o json | jq -e '.spec.rules[0].http.paths[0].backend.service.name == "healthy"' >/dev/null
  local attempt
  for attempt in {1..45}; do
    if kubectl_read get pods -n kagent-lab -o json | jq -e '
      any(.items[]; .metadata.labels.app == "crashloop" and any(.status.containerStatuses[]?; .state.waiting.reason == "CrashLoopBackOff")) and
      any(.items[]; .metadata.labels.app == "imagepull" and any(.status.containerStatuses[]?; .state.waiting.reason == "ImagePullBackOff" or .state.waiting.reason == "ErrImagePull"))' >/dev/null; then
      printf 'PASS: healthy control, expected fixture failures, Ingress and read-only agent\n'; return
    fi
    sleep 2
  done
  die 'Expected fixture failure states NOT PROVEN'
}

fixtures() {
  assert_context; evidence_dir
  jq -n --arg image "$FIXTURE_IMAGE" -f "$LAB_DIR/scripts/fixtures.jq" > "$RUNTIME/fixtures.json"
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$RUNTIME/fixtures.json"
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/inspector.yaml"
  verify_fixtures
  kubectl_read get deployments,pods,services,ingresses -n kagent-lab -o json > "$EVIDENCE_DIR/phase2-fixtures.json"
  kubectl_read get agent lab-inspector -n kagent -o json > "$EVIDENCE_DIR/phase2-agent.json"
}

invoke_inspector() {
  assert_context; evidence_dir
  local pf_pid port attempt mid
  kubectl_read -n kagent port-forward --address 127.0.0.1 service/kagent-controller :8083 > "$RUNTIME/a2a-forward.log" 2>&1 &
  pf_pid=$!
  trap 'kill "$pf_pid" 2>/dev/null || true; wait "$pf_pid" 2>/dev/null || true' EXIT
  port=''
  for attempt in {1..50}; do
    kill -0 "$pf_pid" 2>/dev/null || die 'Controller port-forward failed'
    port=$(sed -n 's/^Forwarding from 127\.0\.0\.1:\([0-9]*\) .*/\1/p' "$RUNTIME/a2a-forward.log")
    [[ -z "$port" ]] || break
    sleep 0.2
  done
  [[ "$port" =~ ^[0-9]+$ ]] || die 'Controller port-forward NOT PROVEN'
  mid="ok236-$(date +%s)-$$-$RANDOM"
  jq -n --arg id "$mid" '{jsonrpc:"2.0",id:$id,method:"message/send",params:{message:{role:"user",messageId:$id,
    parts:[{kind:"text",text:"What is wrong with deployment imagepull in namespace kagent-lab? Inspect it with tools, cite the observed failure and do not change anything."}]}}}' > "$RUNTIME/a2a-request.json"
  curl -fsS --connect-timeout 3 --max-time 180 -H 'Content-Type: application/json' --data-binary "@$RUNTIME/a2a-request.json" \
    "http://127.0.0.1:$port/api/a2a/kagent/lab-inspector" > "$EVIDENCE_DIR/phase2-a2a.json"
  kubectl_read logs deployment/lab-inspector -n kagent --tail=200 > "$EVIDENCE_DIR/phase2-agent.log"
  jq -e '.error == null and .result.status.state == "completed"' "$EVIDENCE_DIR/phase2-a2a.json" >/dev/null || die 'A2A completed diagnosis NOT PROVEN; inspect private evidence'
  kill "$pf_pid" 2>/dev/null || true
  wait "$pf_pid" 2>/dev/null || true
  trap - EXIT
  printf 'PASS: real A2A task completed; grounding must be reviewed in the retained response/history\n'
}

up() {
  preflight
  charts
  network_charts
  build_executor
  create_cluster
  network_setup
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/namespaces.yaml"
  gateway_setup
  model_pod_check
  render_values
  helm_mutate upgrade --install kagent-crds "$RUNTIME/charts/kagent-crds-$KAGENT_VERSION.tgz" --namespace kagent --wait --timeout 5m
  helm_mutate upgrade --install kagent "$RUNTIME/charts/kagent-$KAGENT_VERSION.tgz" --namespace kagent --values "$RUNTIME/values.json" --wait --timeout 10m
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/read-rbac.yaml"
  fixtures
  verify
}

clean() {
  local clusters
  clusters=$(kind get clusters)
  if ! printf '%s\n' "$clusters" | grep -qx "$CLUSTER"; then
    [[ ! -e "$RUNTIME/owner.json" ]] || die 'Cluster missing but ownership record remains; review manually'
    printf 'PASS: lab cluster absent; no deletion needed\n'; return
  fi
  assert_context
  kind delete cluster --name "$CLUSTER" --kubeconfig "$KUBECONFIG"
  clusters=$(kind get clusters)
  ! printf '%s\n' "$clusters" | grep -qx "$CLUSTER" || die 'Cluster still present'
  [[ -z "$(docker ps -aq --filter "label=io.x-k8s.kind.cluster=$CLUSTER")" ]] || die 'Lab containers remain'
  rm -f "$RUNTIME/owner.json" "$KUBECONFIG" "$RUNTIME/hitl-enabled.json" "$RUNTIME/hotl-enabled.json" "$RUNTIME/permission-enabled.json" "$RUNTIME/isolation-verified.json"
  printf 'PASS: owned lab cluster and node containers removed; evidence preserved\n'
}

load_env
source "$LAB_DIR/scripts/phase4.sh"
source "$LAB_DIR/scripts/phase4-ops.sh"
source "$LAB_DIR/scripts/phase4-drills.sh"
source "$LAB_DIR/scripts/phase5.sh"
source "$LAB_DIR/scripts/phase6.sh"
source "$LAB_DIR/scripts/phase7.sh"
source "$LAB_DIR/scripts/model-eval.sh"
source "$LAB_DIR/scripts/operator-ui.sh"
source "$LAB_DIR/scripts/local-demo.sh"
case "${1:-}" in
  local-configure) local_demo_configure ;;
  local-install) local_demo_install ;;
  local-verify) local_demo_verify ;;
  local-pause) local_demo_pause ;;
  local-resume) local_demo_resume ;;
  local-open) local_demo_open ;;
  demo-workloads) demo_workloads ;;
  demo-break-hitl) demo_break_hitl ;;
  local-test-admission) local_demo_admission ;;
  local-clean) local_demo_clean ;;
  configure)
    [[ ! -e "$LAB_DIR/.env" ]] || die '.env already exists; edit it explicitly'
    cp "$LAB_DIR/.env.example" "$LAB_DIR/.env"
    ;;
  preflight) preflight ;;
  charts) charts ;;
  network-charts) network_charts ;;
  builder-pull) docker pull "$GO_BUILD_IMAGE" ;;
  build-executor) build_executor ;;
  fmt-executor) docker run --rm --network none -v "$LAB_DIR/executor:/src" -w /src "$GO_BUILD_IMAGE" sh -c 'find . -name "*.go" -exec gofmt -w {} +' ;;
  test-executor) test_executor ;;
  test-executor-mutation) test_executor_mutation ;;
  verify-isolation) verify_isolation ;;
  hitl-install) hitl_install ;;
  approval-show) approval_state ;;
  approval-grant) approval_decision approve ;;
  approval-reject) approval_decision reject ;;
  approval-revoke) approval_decision revoke ;;
  observe) observe_change ;;
  mcp-request) mcp_request ;;
  verify-evidence) verify_evidence ;;
  capture-session) capture_session ;;
  boundary-drills) boundary_drills ;;
  hitl-debug) hitl_debug ;;
  verify-hitl) verify_hitl ;;
  verify-session) verify_session ;;
  verify-final-report) verify_final_report ;;
  test-report-mutation) test_report_mutation ;;
  hitl-state) hitl_state ;;
  hotl-install) hotl_install ;;
  hotl-report-refresh) hotl_report_refresh ;;
  mandate-grant) mandate_grant ;;
  mandate-show) repair_state ;;
  mandate-revoke|hotl-stop) hotl_stop ;;
  mandate-revoke-one) mandate_revoke_one ;;
  hotl-start) hotl_start ;;
  hotl-tick) hotl_tick ;;
  hotl-fault) hotl_fault ;;
  hotl-observe) repair_observe ;;
  hotl-status) hotl_capture ;;
  hotl-debug) hotl_debug ;;
  hotl-diff) hotl_diff ;;
  verify-repair-evidence) verify_repair_evidence ;;
  permission-install) permission_install ;;
  permission-debug) permission_debug ;;
  verify-permission-evidence) verify_permission_evidence ;;
  single-use-drill) single_use_drill ;;
  kyverno-charts) kyverno_charts ;;
  admission-install) admission_install ;;
  test-admission) test_admission ;;
  verify-admission-rights) verify_admission_rights ;;
  admission-cli-pull) admission_cli_pull ;;
  repair-boundary-drills) repair_boundary_drills ;;
  repair-positive-control) repair_positive_control ;;
  hotl-request) repair_request ;;
  test-repair-mutation) test_repair_mutations ;;
  test-hotl-json-mutation) test_hotl_json_mutations ;;
  model-eval) model_eval run ;;
  model-eval-cloud) cloud_model_eval run ;;
  cloud-api-configure) cloud_model_eval configure ;;
  cloud-api-check) cloud_model_eval check ;;
  test-cloud-model-mutation) test_cloud_model_mutation ;;
  model-eval-cloud-list) cloud_model_eval list ;;
  model-eval-cloud-report) cloud_model_eval report ;;
  model-eval-list) model_eval list ;;
  model-eval-pull) model_eval pull ;;
  model-eval-report) model_eval report ;;
  model-eval-regrade) model_eval regrade ;;
  test-model-eval-mutation) model_eval_mutation ;;
  up)
    mkdir "$RUNTIME/lifecycle.lock" 2>/dev/null || die 'Another lifecycle operation is running (or a stale lock needs review)'
    trap 'rmdir "$RUNTIME/lifecycle.lock"' EXIT
    evidence_dir
    exec > >(tee -a "$EVIDENCE_DIR/phase1.log") 2>&1
    date -u '+%Y-%m-%dT%H:%M:%SZ'
    up
    ;;
  verify) verify ;;
  fixtures) fixtures ;;
  invoke-inspector) invoke_inspector ;;
  diff)
    assert_context
    diff_files=(-f "$LAB_DIR/manifests/namespaces.yaml" -f "$LAB_DIR/manifests/read-rbac.yaml" -f "$LAB_DIR/manifests/inspector.yaml" -f "$LAB_DIR/manifests/agent-network.yaml")
    if [[ -f "$RUNTIME/hitl-enabled.json" ]]; then
      diff_files+=(-f "$LAB_DIR/manifests/hitl-agent.yaml" -f "$LAB_DIR/manifests/hitl-read-rbac.yaml" -f "$LAB_DIR/manifests/hitl-write-rbac.yaml")
    fi
    [[ ! -f "$RUNTIME/fixtures.json" ]] || diff_files+=(-f "$RUNTIME/fixtures.json")
    if [[ -f "$RUNTIME/hotl-enabled.json" ]]; then
      jq '{apiVersion,kind,items:[.items[]|select(.kind!="Secret")]}' "$RUNTIME/hotl.json" > "$RUNTIME/hotl-diff.json"
      diff_files+=(-f "$RUNTIME/hotl-diff.json" -f "$RUNTIME/repair-fixture.json" -f "$LAB_DIR/manifests/hotl-agent.yaml" -f "$LAB_DIR/manifests/hotl-read-rbac.yaml" -f "$LAB_DIR/manifests/hotl-write-rbac.yaml" -f "$LAB_DIR/manifests/hotl-network.yaml")
    fi
    kubectl_read diff --server-side --field-manager=ok236-lab "${diff_files[@]}"
    ;;
  debug)
    assert_context; evidence_dir
    kubectl_read get pods,services,agents,modelconfigs,remotemcpservers -n kagent -o json > "$EVIDENCE_DIR/kagent.json"
    kubectl_read get deployments,pvc,events -n kagent -o json > "$EVIDENCE_DIR/kagent-details.json"
    kubectl_read logs deployment/kagent-controller -n kagent --tail=200 > "$EVIDENCE_DIR/controller.log"
    kubectl_read logs deployment/kagent-postgresql -n kagent --tail=100 > "$EVIDENCE_DIR/postgresql.log"
    printf 'Private evidence directory: %s\n' "$EVIDENCE_DIR"
    ;;
  dashboard) operator_ui ;;
  operations-close-ui) assert_context; local_demo_close_ui ;;
  operations-observe) source "$LAB_DIR/scripts/operations.sh"; operations_observe ;;
  operations-analyze) source "$LAB_DIR/scripts/operations.sh"; operations_analyze ;;
  operator-ui-build) operator_ui_build ;;
  operator-ui-action) source "$LAB_DIR/scripts/operator-hitl.sh"; operator_ui_action ;;
  test-operator-ui-mutation) operator_ui_mutations ;;
  clean)
    mkdir "$RUNTIME/lifecycle.lock" 2>/dev/null || die 'Another lifecycle operation is running (or a stale lock needs review)'
    trap 'rmdir "$RUNTIME/lifecycle.lock"' EXIT
    clean
    ;;
  model-pull)
    [[ "$MODEL_PROVIDER" == Ollama ]] || die 'model-pull only supports Ollama'
    jq -n --arg model "$MODEL_NAME" '{model:$model,stream:false}' > "$RUNTIME/model-pull.json"
    curl -fsS --connect-timeout 5 --max-time 1800 -H 'Content-Type: application/json' \
      --data-binary "@$RUNTIME/model-pull.json" "$MODEL_HOST_URL/api/pull" | jq -e '.status == "success"'
    model_check
    ;;
  *) die 'Unknown command; use make help' ;;
esac
