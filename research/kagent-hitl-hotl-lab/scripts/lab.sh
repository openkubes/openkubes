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
        KAGENT_VERSION|KIND_NODE_IMAGE|MODEL_PROVIDER|MODEL_NAME|MODEL_NUM_CTX|MODEL_HOST_URL|MODEL_CLUSTER_URL|MODEL_API_KEY|UI_PORT) ;;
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
  for tool in bash make docker kind kubectl helm git jq yamllint curl shasum; do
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

load_env
case "${1:-}" in
  configure)
    [[ ! -e "$LAB_DIR/.env" ]] || die '.env already exists; edit it explicitly'
    cp "$LAB_DIR/.env.example" "$LAB_DIR/.env"
    ;;
  preflight) preflight ;;
  model-pull)
    [[ "$MODEL_PROVIDER" == Ollama ]] || die 'model-pull only supports Ollama'
    jq -n --arg model "$MODEL_NAME" '{model:$model,stream:false}' > "$RUNTIME/model-pull.json"
    curl -fsS --connect-timeout 5 --max-time 1800 -H 'Content-Type: application/json' \
      --data-binary "@$RUNTIME/model-pull.json" "$MODEL_HOST_URL/api/pull" | jq -e '.status == "success"'
    model_check
    ;;
  *) die 'Unknown command; use make help' ;;
esac
