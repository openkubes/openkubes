#!/usr/bin/env bash
# Host-only human controls. No model/agent receives this script or its keys.

operator_ui_build() {
  local platform architecture
  case "$(uname -s)" in Darwin) platform=darwin ;; Linux) platform=linux ;; *) die 'Unsupported operator host' ;; esac
  case "$(uname -m)" in arm64|aarch64) architecture=arm64 ;; x86_64) architecture=amd64 ;; *) die 'Unsupported operator architecture' ;; esac
  mkdir -p "$RUNTIME/ui-bin"
  make -C "$LAB_DIR/../ok-control-plane" console GO_BUILD_IMAGE="$GO_BUILD_IMAGE" HOST_GOOS="$platform" HOST_GOARCH="$architecture"
  cp "$LAB_DIR/../ok-control-plane/.runtime/bin/operator-ui" "$RUNTIME/ui-bin/operator-ui.next"
  mv "$RUNTIME/ui-bin/operator-ui.next" "$RUNTIME/ui-bin/operator-ui"
}

operator_ui() {
  assert_context
  operator_ui_build
  "$RUNTIME/ui-bin/operator-ui" -lab "$LAB_DIR" -port "$UI_PORT"
}

operator_ui_mutations() {
  mkdir -p "$RUNTIME/go-cache"
  docker run --rm --network none -e GOTOOLCHAIN=local -v "$LAB_DIR/executor:/original:ro" \
    -v "$RUNTIME/go-cache:/root/.cache/go-build" -v "$LAB_DIR/tests/operator-ui-mutations.sh:/mutations.sh:ro" "$GO_BUILD_IMAGE" sh /mutations.sh
}
