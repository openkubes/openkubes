#!/usr/bin/env bash
# Sourced by lab.sh: reuse the same fixed context, ownership and authorization guards.

local_demo_make() { make --no-print-directory -C "$LAB_DIR" "$@"; }

local_demo_configure() {
  if [[ -e "$LAB_DIR/.env" || -L "$LAB_DIR/.env" ]]; then
    [[ -f "$LAB_DIR/.env" && ! -L "$LAB_DIR/.env" ]] || die 'Existing .env must be a regular non-symlink file'
    printf 'Keeping existing private .env; no model or endpoint changed.\n'
    return
  fi
  # This is the exact evaluated local selector, not a registry tag or fallback.
  (set -o noclobber; awk '
    /^MODEL_NAME=/ {print "MODEL_NAME=llamacpp:87fdbf184e8b785e7baa1f9c8c121fbccf059c0bc64267c29e075784031fc584"; next}
    {print}
  ' "$LAB_DIR/.env.example" > "$LAB_DIR/.env")
  printf 'Created private .env with the evaluated Ministral selector.\n'
  printf 'The model must already be installed in local Ollama; no download or fallback occurred.\n'
}

local_demo_enabled() {
  [[ -f "$RUNTIME/$1-enabled.json" && ! -L "$RUNTIME/$1-enabled.json" ]] &&
    jq -e --arg cluster "$(jq -er .cluster_uid "$RUNTIME/owner.json")" '.cluster_uid==$cluster' \
      "$RUNTIME/$1-enabled.json" >/dev/null
}

local_demo_evidence() {
  local previous='' cohort
  [[ ! -f "$RUNTIME/evidence-dir" ]] || previous=$(cat "$RUNTIME/evidence-dir")
  cohort=$(mktemp -d "${TMPDIR:-/tmp}/ok236-selftest-$1.XXXXXX")
  [[ "$cohort" != "$LAB_DIR"* ]] || die 'Evidence must remain outside the repository'
  printf '%s\n' "$previous" > "$cohort/previous-evidence-dir"
  printf '%s\n' "$cohort" > "$RUNTIME/evidence-dir"
  printf 'Private %s evidence: %s\n' "$1" "$cohort"
}

local_demo_install() {
  local_demo_configure
  local_demo_make preflight
  if [[ -e "$RUNTIME/owner.json" || -L "$RUNTIME/owner.json" ]]; then
    assert_context
    printf 'Existing owned cluster: keeping current fixtures and decisions; not rerunning make up.\n'
    # An interrupted core bootstrap needs an explicit make up; never reset a
    # possibly approved fixture as an incidental effect of this convenience target.
    kubectl_read rollout status deployment/kagent-controller -n kagent --timeout=180s
    local_demo_evidence install
  else
    local_demo_evidence install
    local_demo_make up
    assert_context
  fi
  local repair
  repair=$(kubectl_read get deployment lab-repair-executor -n kagent-execution --ignore-not-found -o name)
  if [[ -n "$repair" ]]; then local_demo_make hotl-stop; fi
  if ! local_demo_enabled hitl; then local_demo_make hitl-install; fi
  if ! local_demo_enabled hotl; then local_demo_make hotl-install; fi
  if ! local_demo_enabled permission; then local_demo_make permission-install; fi
  # An API error is not evidence that a policy is absent.
  local policy='' crd
  crd=$(kubectl_read get crd namespacedvalidatingpolicies.policies.kyverno.io --ignore-not-found -o name)
  if [[ -n "$crd" ]]; then
    policy=$(kubectl_read get namespacedvalidatingpolicies.policies.kyverno.io lab-workload-boundary \
      -n kagent-lab --ignore-not-found -o name)
  fi
  if [[ -z "$policy" ]]; then local_demo_make kyverno-charts admission-install; fi
  local_demo_make hotl-stop operator-ui-build local-verify
  printf 'Complete local PoC available; no mandate issued, periodic checks suspended. Run make local-ui.\n'
}

local_demo_verify() {
  assert_context
  model_check
  local name namespace names
  for namespace in kagent kagent-execution kyverno; do
    case "$namespace" in
      kagent) names='kagent-controller kagent-ui kagent-tools kagent-postgresql lab-runtime-gateway lab-inspector lab-hitl lab-hotl lab-permissions lab-incident' ;;
      kagent-execution) names='lab-executor lab-verifier lab-repair-executor lab-repair-verifier lab-repair-trigger' ;;
      kyverno) names='kyverno-admission-controller' ;;
    esac
    for name in $names; do kubectl_read rollout status "deployment/$name" -n "$namespace" --timeout=180s; done
  done
  kubectl_read rollout status daemonset/cilium -n kube-system --timeout=180s
  kubectl_read get modelconfig default-model-config -n kagent -o json | jq -e '
    .spec.provider==env.MODEL_PROVIDER and .spec.model==env.MODEL_NAME and
    (if env.MODEL_PROVIDER=="Ollama" then
      .spec.ollama.host=="http://lab-runtime-gateway.kagent.svc.cluster.local:8091" and
      .spec.ollama.options.num_ctx==env.MODEL_NUM_CTX
    else .spec.openAI.baseUrl=="http://lab-runtime-gateway.kagent.svc.cluster.local:8091" end)' >/dev/null || die 'Installed model profile differs from .env'
  # A present policy is always checked strictly. Only an explicit
  # ADMISSION_POLICY=absent in .env accepts a missing policy, and then the
  # admission boundary is reported as NOT PROVEN instead of PASS.
  local policy admission=enforced
  policy=$(kubectl_read get namespacedvalidatingpolicy lab-workload-boundary -n kagent-lab --ignore-not-found -o json)
  if [[ -z "$policy" ]]; then
    [[ "${ADMISSION_POLICY:-required}" == absent ]] || die 'Admission policy is not ready and enforcing'
    admission=absent
  else
    jq -e '
      .metadata.namespace=="kagent-lab" and .spec.validationActions==["Deny"] and
      .spec.failurePolicy=="Fail" and .spec.evaluation.admission.enabled==true and
      .status.conditionStatus.ready==true' >/dev/null <<< "$policy" || die 'Admission policy is not ready and enforcing'
  fi
  kubectl_read get deployments -n kagent-lab -o json | jq '
    [.items[]|{workload:.metadata.name,desired:.spec.replicas,ready:(.status.readyReplicas//0)}]'
  kubectl_read get cronjob lab-repair-check -n kagent-execution -o json | jq '{scheduler_suspended:.spec.suspend}'
  if [[ "$admission" == enforced ]]; then
    printf 'PASS: full stack readiness, exact model profile and admission enforcement configuration.\n'
  else
    printf 'PASS: full stack readiness and exact model profile.\n'
    printf 'NOT PROVEN: admission policy lab-workload-boundary is absent (ADMISSION_POLICY=absent); workloads are not bounded at admission.\n'
  fi
  printf 'This is a read-only readiness check, not proof of a model response or an authorized effect.\n'
}

local_demo_open() {
  local file="$RUNTIME/operator-ui/connect.url" link
  [[ -f "$file" && ! -L "$file" ]] || die 'Start the local console before opening the private connection link'
  link=$(cat "$file")
  [[ "$link" =~ ^http://127\.0\.0\.1:$UI_PORT/\#connect=[a-f0-9]{64}$ ]] || die 'Invalid local connection URL'
  [[ "$(uname -s)" == Darwin ]] || die 'Automatic opening is macOS-only; open the private file URL in your local browser'
  open "$link"
}

local_demo_admission() {
  assert_context
  local_demo_evidence admission
  # Existing checks keep their exact assertions. Stop before any dry-run; never
  # issue a grant, weaken a policy, or persist an unsafe workload here.
  local_demo_make hotl-stop test-admission
}

local_demo_clean() {
  if [[ -e "$RUNTIME/owner.json" || -L "$RUNTIME/owner.json" ]]; then
    assert_context
    local repair
    repair=$(kubectl_read get deployment lab-repair-executor -n kagent-execution --ignore-not-found -o name)
    if [[ -n "$repair" ]]; then local_demo_make hotl-stop; fi
  fi
  local_demo_make clean
}

local_demo_lifecycle_lock() {
  mkdir "$RUNTIME/lifecycle.lock" 2>/dev/null || die 'Another lifecycle operation is running (or a stale lock needs review)'
  trap 'rmdir "$RUNTIME/lifecycle.lock"' EXIT
}

local_demo_close_ui() {
  local attempt response
  [[ ! -L "$RUNTIME/ui.sock" ]] || die 'Refusing a symlink at the console control path'
  if [[ ! -S "$RUNTIME/ui.sock" ]]; then
    response=$(curl --noproxy '*' -fsS --connect-timeout 1 --max-time 2 "http://127.0.0.1:$UI_PORT/" 2>/dev/null) || return 0
    [[ "$response" != *'<title>OpenKubes · Local operator</title>'* ]] ||
      die 'An older console is running. Stop it with Ctrl-C in its terminal, then run make local-pause again.'
    return 0
  fi
  # Relative socket paths fit macOS' limit even in a long checkout path.
  printf 'Closing the local operator console and waiting for in-flight requests…\n'
  (cd "$LAB_DIR" && curl --noproxy '*' --unix-socket .runtime/ui.sock -fsS --max-time 5 -X POST http://localhost/shutdown >/dev/null) ||
    die 'Could not signal the lab console on its private socket'
  for attempt in {1..150}; do
    [[ -S "$RUNTIME/ui.sock" ]] || return 0
    sleep 1
  done
  die 'Console did not shut down within 150 seconds'
}

local_demo_unload_model() {
  [[ "$MODEL_PROVIDER" == Ollama && "$MODEL_HOST_URL" =~ ^http(s)?://(localhost|127\.0\.0\.1)(:[0-9]+)?$ ]] || return 0
  local matches model
  matches=$(curl --noproxy '*' -fsS --connect-timeout 2 --max-time 5 "$MODEL_HOST_URL/api/ps" 2>/dev/null) || return 0
  # Ollama can report a digest alias when the configured selector is llama.cpp.
  model=$(jq -r --arg name "$MODEL_NAME" '
    ($name | if test("^llamacpp:[0-9a-f]{64}$") then sub("^llamacpp:";"") else "" end) as $digest
    | [.models[] | select(.name == $name or ($digest != "" and (.digest | sub("^sha256:";"")) == $digest))]
    | if length==1 then .[0].name else "" end' <<< "$matches")
  [[ -n "$model" ]] || return 0
  if jq -n --arg model "$model" '{model:$model,keep_alive:0,stream:false}' |
    curl --noproxy '*' -fsS --connect-timeout 2 --max-time 15 -H 'Content-Type: application/json' \
      --data-binary @- "$MODEL_HOST_URL/api/generate" | jq -e '.done and .done_reason=="unload"' >/dev/null; then
    printf 'Unloaded the lab model from Ollama.\n'
  else
    printf 'Ollama did not confirm unloading the lab model.\n' >&2
  fi
}

local_demo_pause() (
  local_demo_lifecycle_lock
  assert_cluster_config
  local node status repair attempt jobs
  node=$(owned_container_id)
  status=$(docker inspect "$node" --format '{{.State.Status}}')
  case "$status" in
    running)
      assert_context
      local_demo_close_ui
      repair=$(kubectl_read get deployment lab-repair-executor -n kagent-execution --ignore-not-found -o name)
      if [[ -n "$repair" ]]; then
        local_demo_make local-stop
        for attempt in {1..40}; do
          jobs=$(kubectl_read --request-timeout=5s -n kagent-execution get jobs -o json | jq -r '
            .items[] | select(.metadata.name|startswith("lab-repair-")) | select((.status.active//0)>0) | .metadata.name')
          [[ -n "$jobs" ]] || break
          [[ "$attempt" != 40 ]] || die 'Repair jobs are still finishing. HOTL is revoked. Retry make local-pause once they finish.'
          if [[ "$attempt" == 1 ]]; then printf 'Waiting for the current repair job to finish…\n'; fi
          sleep 2
        done
      fi
      docker stop --timeout 35 "$node" >/dev/null
      [[ "$(docker inspect "$node" --format '{{.State.Status}}')" == exited ]] || die 'Docker did not report the lab container as stopped'
      ;;
    exited|created) local_demo_close_ui ;;
    *) die "Unexpected Docker lab state: $status" ;;
  esac
  local_demo_unload_model
  printf 'Lab paused. The container and cluster state are kept. Resume with make local-resume.\n'
)

local_demo_resume() {
  (
    local_demo_lifecycle_lock
    assert_cluster_config
    local node status attempt
    node=$(owned_container_id)
    status=$(docker inspect "$node" --format '{{.State.Status}}')
    case "$status" in
      exited|created) docker start "$node" >/dev/null ;;
      running) ;;
      *) die "Unexpected Docker lab state: $status" ;;
    esac
    printf 'Waiting for the owned Kubernetes API…\n'
    for attempt in {1..40}; do
      if kubectl_read --request-timeout=3s get --raw=/readyz >/dev/null 2>&1; then break; fi
      [[ "$attempt" != 40 ]] || die 'The Kubernetes API did not become ready'
      sleep 2
    done
    assert_context
    local_demo_make local-verify
  )
  if [[ -S "$RUNTIME/ui.sock" ]] && curl --noproxy '*' -fsS --connect-timeout 2 --max-time 5 "http://127.0.0.1:$UI_PORT/" >/dev/null; then
    printf 'Operator console already running at http://127.0.0.1:%s/\n' "$UI_PORT"
    return
  fi
  local_demo_make local-ui
}

# Demo workloads (manifests/demo-workloads.yaml). Applying also resets every
# demo workload to its healthy baseline.
demo_workloads() {
  assert_context
  kubectl_mutate apply --server-side --force-conflicts --field-manager=ok236-demo -f "$LAB_DIR/manifests/demo-workloads.yaml"
  local name
  for name in hotl-cart hotl-search hotl-orders hitl-payments hitl-inventory hitl-catalog; do
    kubectl_read rollout status "deployment/$name" -n kagent-lab --timeout=180s
  done
  printf 'PASS: demo workloads healthy; hotl-* have disruption budgets and can receive a mandate\n'
}

# Break the three HITL demo workloads in three different ways. Each break is a
# new rollout; the healthy previous revision keeps serving (maxUnavailable 0).
demo_break_hitl() {
  assert_context
  local name
  for name in hitl-payments hitl-inventory hitl-catalog; do
    kubectl_read rollout status "deployment/$name" -n kagent-lab --timeout=10s >/dev/null ||
      die "$name is not healthy; run make demo-workloads first"
  done
  kubectl_mutate set image deployment/hitl-payments app=busybox:1.99 -n kagent-lab
  kubectl_mutate patch deployment hitl-inventory -n kagent-lab --type=json \
    -p '[{"op":"replace","path":"/spec/template/spec/containers/0/command","value":["sh","-c","echo \"FATAL: cannot reach database inventory-db:5432\" >&2; exit 1"]}]'
  kubectl_mutate patch deployment hitl-catalog -n kagent-lab --type=json \
    -p '[{"op":"add","path":"/spec/template/spec/containers/0/readinessProbe","value":{"exec":{"command":["test","-f","/tmp/ready"]},"periodSeconds":5,"failureThreshold":1}}]'
  printf 'Broken: hitl-payments (missing image tag), hitl-inventory (crash on start), hitl-catalog (never Ready)\n'
}
