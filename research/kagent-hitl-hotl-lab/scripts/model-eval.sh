#!/usr/bin/env bash
# Sourced by lab.sh; inference stays on the operator's loopback Ollama endpoint.

model_eval_build() {
  local platform architecture source_digest
  platform=$(uname -s); architecture=$(uname -m)
  case "$platform" in Darwin) platform=darwin ;; Linux) platform=linux ;; *) die 'Unsupported evaluation host' ;; esac
  case "$architecture" in arm64|aarch64) architecture=arm64 ;; x86_64) architecture=amd64 ;; *) die 'Unsupported evaluation architecture' ;; esac
  mkdir -p "$RUNTIME/eval-bin" "$RUNTIME/go-cache"
  source_digest=$({ find "$LAB_DIR/executor/modeleval" "$LAB_DIR/executor/cmd/model-eval" -type f -name '*.go' -exec shasum -a 256 {} \; | LC_ALL=C sort | sed "s|$LAB_DIR/||"; } | shasum -a 256 | awk '{print $1}')
  docker run --rm --network none -e GOTOOLCHAIN=local -e CGO_ENABLED=0 -e "GOOS=$platform" -e "GOARCH=$architecture" \
    -v "$LAB_DIR/executor:/src:ro" -v "$RUNTIME/eval-bin:/out" -v "$RUNTIME/go-cache:/root/.cache/go-build" \
    -w /src "$GO_BUILD_IMAGE" go build -trimpath -ldflags="-X main.sourceDigest=$source_digest" -o /out/model-eval ./cmd/model-eval
}

model_eval() {
  [[ "$MODEL_PROVIDER" == Ollama ]] || die 'Evaluation requires local Ollama; never switches providers'
  [[ "$1" != pull || -n "${MODELS:-}" ]] || die 'Downloads require explicit MODELS=model:tag,...'
  model_eval_build
  local mode=$1 directory
  local args=(-mode "$mode" -models "${MODELS:-$EVAL_MODELS}" -repeats "${REPEATS:-$EVAL_REPEATS}" -seed "${SEED:-$EVAL_SEED}" -temperature "${TEMPERATURE:-$EVAL_TEMPERATURE}" -context "$MODEL_NUM_CTX" -predict "${PREDICT:-$EVAL_NUM_PREDICT}" -timeout "${TIMEOUT_SECONDS:-$EVAL_TIMEOUT_SECONDS}")
  args+=(-output-profile "${OUTPUT_PROFILE:-}")
  args+=(-grading-version "${GRADING_VERSION:-observed-results-v2}")
  if [[ "$mode" == regrade ]]; then
    [[ -n "${INPUT_RUN:-}" && -n "${MODELS:-}" && "${OUTPUT_PROFILE:-}" == json-fence-v1 ]] || die 'Regrade requires INPUT_RUN, one exact MODELS name and OUTPUT_PROFILE=json-fence-v1'
    [[ -z "${RESUME_DIR:-}" ]] || die 'Regrade never resumes or overwrites original evidence'
    evidence_dir
    directory=$(mktemp -d "$EVIDENCE_DIR/model-regrade.XXXXXX")
    printf '%s\n' "$directory" > "$RUNTIME/model-regrade-latest"
    printf 'Private derived regrade directory: %s\n' "$directory"
    args+=(-input "$INPUT_RUN" -output "$directory")
  elif [[ "$mode" == run ]]; then
    evidence_dir
    if [[ -n "${RESUME_DIR:-}" ]]; then
      directory=$RESUME_DIR
      [[ -d "$directory" && ! -L "$directory" ]] || die 'Invalid resume directory'
      directory=$(cd "$directory" && pwd -P)
      [[ "$directory" == "$EVIDENCE_DIR"/model-eval.* ]] || die 'Resume must use private model-eval evidence'
      args+=(-resume)
    else
      directory=$(mktemp -d "$EVIDENCE_DIR/model-eval.XXXXXX")
    fi
    printf '%s\n' "$directory" > "$RUNTIME/model-eval-latest"
    printf 'Private evaluation directory: %s\n' "$directory"
    args+=(-output "$directory")
  elif [[ "$mode" == report ]]; then
    directory=$(cat "$RUNTIME/model-eval-latest")
    args+=(-output "$directory")
  fi
  # No kubeconfig, operator key or executor credential is passed to this process.
  env -u KUBECONFIG -u MODEL_API_KEY "$RUNTIME/eval-bin/model-eval" "${args[@]}"
}

model_eval_mutation() {
  mkdir -p "$RUNTIME/go-cache"
  docker run --rm --network none -e GOTOOLCHAIN=local -v "$LAB_DIR/executor:/original:ro" \
    -v "$RUNTIME/go-cache:/root/.cache/go-build" -v "$LAB_DIR/tests/model-eval-mutations.sh:/mutations.sh:ro" \
    "$GO_BUILD_IMAGE" sh /mutations.sh
}
