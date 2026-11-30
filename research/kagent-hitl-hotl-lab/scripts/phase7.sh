#!/usr/bin/env bash
# Admission checks use operator dry-runs; agent RBAC remains unchanged.
source "$LAB_DIR/scripts/phase7-checks.sh"
source "$LAB_DIR/scripts/phase7-repair-drills.sh"
kyverno_charts() {
  mkdir -p "$RUNTIME/charts"
  local chart="$RUNTIME/charts/kyverno-$KYVERNO_VERSION.tgz"
  [[ -f "$chart" ]] || helm pull kyverno --repo https://kyverno.github.io/kyverno --version "$KYVERNO_VERSION" --destination "$RUNTIME/charts"
  shasum -a 256 "$chart"
  helm show chart "$chart" > "$RUNTIME/charts/kyverno-metadata.yaml"
  helm show values "$chart" > "$RUNTIME/charts/kyverno-values.yaml"
  cat "$RUNTIME/charts/kyverno-metadata.yaml"
}

admission_install() {
  assert_context; evidence_dir
  hotl_stop
  local chart="$RUNTIME/charts/kyverno-$KYVERNO_VERSION.tgz"
  [[ "$KYVERNO_CHART_SHA256" =~ ^[a-f0-9]{64}$ && -f "$chart" ]] || die 'Fetch and pin the official Kyverno chart first'
  [[ "$(shasum -a 256 "$chart"|awk '{print $1}')" == "$KYVERNO_CHART_SHA256" ]] || die 'Kyverno chart digest mismatch'
  [[ "$(helm show chart "$chart"|awk '/^appVersion:/{gsub(/["v]/,"",$2);print $2}')" == "$KYVERNO_APP_VERSION" ]] || die 'Kyverno application pin mismatch'
  helm_mutate upgrade --install lab-admission "$chart" -n kyverno --create-namespace \
    --values "$LAB_DIR/manifests/kyverno-values.yaml" --wait --timeout 10m
  kubectl_read wait --for=condition=Established crd/namespacedvalidatingpolicies.policies.kyverno.io --timeout=180s
  kubectl_read get deployments,pods -n kyverno -o json > "$EVIDENCE_DIR/admission-components.json"
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/admission-policy.yaml"
  kubectl_read get namespacedvalidatingpolicy lab-workload-boundary -n kagent-lab -o json > "$EVIDENCE_DIR/admission-policy.json"
  kubectl_read get validatingwebhookconfigurations -o json > "$EVIDENCE_DIR/admission-webhooks.json"
  printf 'Kyverno admission tier installed; live policy enforcement still requires test-admission\n'
}

admission_cli_pull() {
  evidence_dir
  local image=$KYVERNO_CLI_IMAGE
  [[ "$image" =~ ^reg\.kyverno\.io/kyverno/kyverno-cli@sha256:[a-f0-9]{64}$ ]] || die 'Pin the official Kyverno CLI by digest'
  docker pull "$image"
  docker image inspect "$image" --format '{{index .RepoDigests 0}}' > "$RUNTIME/kyverno-cli-image"
  docker run --rm --network none "$(cat "$RUNTIME/kyverno-cli-image")" version > "$EVIDENCE_DIR/admission-cli-version.txt"
  rg -q "^Version: v$KYVERNO_APP_VERSION$" "$EVIDENCE_DIR/admission-cli-version.txt" || die 'CLI version pin mismatch'
  cat "$RUNTIME/kyverno-cli-image" "$EVIDENCE_DIR/admission-cli-version.txt"
}
