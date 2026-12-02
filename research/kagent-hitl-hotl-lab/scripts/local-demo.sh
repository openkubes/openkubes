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
      kagent) names='kagent-controller kagent-ui kagent-tools kagent-postgresql lab-runtime-gateway lab-inspector lab-hitl lab-hotl lab-permissions' ;;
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
  kubectl_read get namespacedvalidatingpolicy lab-workload-boundary -n kagent-lab -o json | jq -e '
    .metadata.namespace=="kagent-lab" and .spec.validationActions==["Deny"] and
    .spec.failurePolicy=="Fail" and .spec.evaluation.admission.enabled==true and
    .status.conditionStatus.ready==true' >/dev/null || die 'Admission policy is not ready and enforcing'
  kubectl_read get deployment healthy repair-once -n kagent-lab -o json | jq '
    [.items[]|{workload:.metadata.name,desired:.spec.replicas,ready:(.status.readyReplicas//0)}]'
  kubectl_read get cronjob lab-repair-check -n kagent-execution -o json | jq '{scheduler_suspended:.spec.suspend}'
  printf 'PASS: full stack readiness, exact model profile and admission enforcement configuration.\n'
  printf 'This is a read-only readiness check, not proof of a model response or an authorized effect.\n'
}

local_demo_open() {
  [[ "${CONNECT_FILE:-}" =~ ^connect-[a-f0-9]{12}\.url$ ]] || die 'Set CONNECT_FILE to the filename printed by make local-ui'
  local file="$RUNTIME/operator-ui/$CONNECT_FILE" link
  [[ -f "$file" && ! -L "$file" ]] || die 'Pairing file must be a regular non-symlink file'
  link=$(cat "$file")
  [[ "$link" =~ ^http://127\.0\.0\.1:$UI_PORT/\#pair=[a-f0-9]{64}$ ]] || die 'Invalid local pairing URL'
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
