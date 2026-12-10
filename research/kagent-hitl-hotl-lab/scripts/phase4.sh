#!/usr/bin/env bash
# Sourced by lab.sh after its fixed kubeconfig, guards and private env are loaded.

network_charts() {
  mkdir -p "$RUNTIME/charts"
  local chart="$RUNTIME/charts/cilium-$CILIUM_VERSION.tgz"
  if [[ ! -f "$chart" ]]; then
    helm pull oci://quay.io/cilium/charts/cilium --version "$CILIUM_VERSION" --destination "$RUNTIME/charts"
  fi
  shasum -a 256 "$chart"
}

network_setup() {
  local chart="$RUNTIME/charts/cilium-$CILIUM_VERSION.tgz"
  [[ "$CILIUM_CHART_SHA256" =~ ^[a-f0-9]{64}$ ]] || die 'Pin the downloaded Cilium chart digest before installation'
  [[ "$(shasum -a 256 "$chart" | awk '{print $1}')" == "$CILIUM_CHART_SHA256" ]] || die 'Cilium chart digest mismatch'
  if kubectl_read get daemonset kindnet -n kube-system >/dev/null 2>&1; then die 'Existing default CNI: rebuild only this owned lab before proceeding'; fi
  helm_mutate upgrade --install cilium "$chart" -n kube-system \
    --set ipam.mode=kubernetes --set kubeProxyReplacement=false \
    --set operator.replicas=1 --set image.pullPolicy=IfNotPresent \
    --wait --timeout 10m
  kubectl_read wait --for=condition=Ready nodes --all --timeout=180s
}

build_executor() {
  docker build --network none --build-arg "GO_BUILD_IMAGE=$GO_BUILD_IMAGE" -t "$EXECUTOR_IMAGE" "$LAB_DIR/executor"
}

test_executor() {
  mkdir -p "$RUNTIME/go-cache"
  docker run --rm --network none -e GOTOOLCHAIN=local \
    -v "$LAB_DIR/executor:/src:ro" -v "$RUNTIME/go-cache:/root/.cache/go-build" \
    -w /src "$GO_BUILD_IMAGE" go test -v ./...
}

test_executor_mutation() {
  mkdir -p "$RUNTIME/go-cache"
  docker run --rm --network none -e GOTOOLCHAIN=local \
    -v "$LAB_DIR/executor:/original:ro" -v "$RUNTIME/go-cache:/root/.cache/go-build" \
    -v "$LAB_DIR/tests/executor-mutations.sh:/mutations.sh:ro" \
    "$GO_BUILD_IMAGE" sh /mutations.sh
}

gateway_setup() {
  assert_context
  kind load docker-image "$EXECUTOR_IMAGE" --name "$CLUSTER"
  jq -n --arg image "$EXECUTOR_IMAGE" --arg model "$MODEL_CLUSTER_URL" --arg image_id "$(docker image inspect "$EXECUTOR_IMAGE" --format '{{.Id}}')" \
    -f "$LAB_DIR/scripts/gateway.jq" > "$RUNTIME/gateway.json"
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$RUNTIME/gateway.json"
  kubectl_mutate apply --server-side --field-manager=ok236-lab -f "$LAB_DIR/manifests/agent-network.yaml"
  kubectl_read rollout status deployment/lab-runtime-gateway -n kagent --timeout=180s
}

verify_isolation() {
  assert_context; evidence_dir
  local profile name failed=0
  for profile in control restricted; do
    name="isolation-$profile"
    jq -n --arg name "$name" --arg image "$EXECUTOR_IMAGE" --arg profile "$profile" --arg executor "${PROBE_EXECUTOR:-false}" --arg repair "${PROBE_REPAIR:-false}" \
      -f "$LAB_DIR/scripts/probe.jq" > "$RUNTIME/$name.json"
    kubectl_mutate delete job "$name" -n kagent --ignore-not-found --wait=true >/dev/null
    kubectl_mutate create -f "$RUNTIME/$name.json"
    if ! kubectl_read wait --for=condition=complete "job/$name" -n kagent --timeout=100s; then failed=1; fi
    kubectl_read logs "job/$name" -n kagent > "$EVIDENCE_DIR/$name.json"
    jq -e 'length > 0 and all(.[]; .pass == true)' "$EVIDENCE_DIR/$name.json" || failed=1
  done
  [[ "$failed" == 0 ]] || die 'Live network or caller isolation checks failed; do not enable writer RBAC'
  jq -n --arg cluster "$(jq -r '.cluster_uid' "$RUNTIME/owner.json")" --arg image "$(docker image inspect "$EXECUTOR_IMAGE" --format '{{.Id}}')" \
    '{cluster_uid:$cluster,image_id:$image,result:"PASS"}' > "$RUNTIME/isolation-verified.json"
}
