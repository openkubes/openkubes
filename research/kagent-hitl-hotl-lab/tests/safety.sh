#!/usr/bin/env bash
# Mock-based safety tests are not evidence of live API enforcement.
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd -P)
TEMP=$(mktemp -d "${TMPDIR:-/tmp}/ok236-safety.XXXXXX")
trap 'rm -rf "$TEMP"' EXIT
if [[ "${1:-}" == --mutation ]]; then
  sed '/^clean() {/,/^}/s/^  assert_context$/  : # deliberately broken guard/' "$ROOT/scripts/lab.sh" > "$TEMP/broken.sh"
  if bash "$0" "$TEMP/broken.sh" > "$TEMP/result" 2>&1; then
    cat "$TEMP/result"; printf 'FAIL: broken guard escaped detection\n'; exit 1
  fi
  cat "$TEMP/result"
  grep -Fxq 'FAIL: context did not stop deletion' "$TEMP/result" || {
    printf 'FAIL: cleanup mutant failed for an unrelated reason\n'; exit 1;
  }
  printf 'PASS: deliberately broken cleanup guard made the safety suite fail\n'
  exit 0
fi
mkdir -p "$TEMP/lab/scripts" "$TEMP/lab/.runtime" "$TEMP/bin"
cp "${1:-$ROOT/scripts/lab.sh}" "$TEMP/lab/scripts/lab.sh"
cp "$ROOT/scripts/phase4.sh" "$TEMP/lab/scripts/phase4.sh"
cp "$ROOT/scripts/phase4-ops.sh" "$TEMP/lab/scripts/phase4-ops.sh"
cp "$ROOT/scripts/phase4-drills.sh" "$TEMP/lab/scripts/phase4-drills.sh"
cp "$ROOT/scripts/phase5.sh" "$TEMP/lab/scripts/phase5.sh"
cp "$ROOT/scripts/phase6.sh" "$TEMP/lab/scripts/phase6.sh"
cp "$ROOT/scripts/phase7.sh" "$TEMP/lab/scripts/phase7.sh"
cp "$ROOT/scripts/phase7-checks.sh" "$TEMP/lab/scripts/phase7-checks.sh"
cp "$ROOT/scripts/phase7-repair-drills.sh" "$TEMP/lab/scripts/phase7-repair-drills.sh"
cp "$ROOT/scripts/model-eval.sh" "$TEMP/lab/scripts/model-eval.sh"
cp "$ROOT/scripts/operator-ui.sh" "$TEMP/lab/scripts/operator-ui.sh"
cp "$ROOT/scripts/operations.sh" "$TEMP/lab/scripts/operations.sh"
cp "$ROOT/scripts/operator-hitl.sh" "$TEMP/lab/scripts/operator-hitl.sh"
cp "$ROOT/scripts/local-demo.sh" "$TEMP/lab/scripts/local-demo.sh"
cp "$ROOT/.env.example" "$TEMP/lab/.env.example"
export MOCK_STATE="$TEMP/state" MOCK_LOG="$TEMP/calls"
cat > "$TEMP/bin/kind" <<'SH'
#!/bin/bash
case "$*" in
  'get clusters') [[ ! -f "$MOCK_STATE" ]] || echo ok-hitl-hotl-lab ;;
  'delete cluster '*) echo DELETE >> "$MOCK_LOG"; rm -f "$MOCK_STATE" ;;
  *) exit 2 ;;
esac
exit 0
SH
cat > "$TEMP/bin/kubectl" <<'SH'
#!/bin/bash
case "$*" in
  *'config current-context')
    if [[ "$MOCK_CASE" == context ]]; then echo ok-ai; else echo kind-ok-hitl-hotl-lab; fi ;;
  *'config view --minify -o json')
    if [[ "$MOCK_CASE" == server ]]; then echo '{"clusters":[{"cluster":{"server":"https://wrong.invalid"}}]}';
    else echo '{"clusters":[{"cluster":{"server":"https://localhost:6443"}}]}'; fi ;;
  *'get namespace kube-system '*)
    if [[ "$MOCK_CASE" == uid ]]; then echo wrong; else echo uid; fi ;;
  *) echo UNEXPECTED_KUBECTL >> "$MOCK_LOG"; exit 2 ;;
esac
SH
cat > "$TEMP/bin/docker" <<'SH'
#!/bin/bash
case "$*" in
  *'{{.Id}}') if [[ "$MOCK_CASE" == container ]]; then echo wrong; else echo container; fi ;;
  *'io.x-k8s.kind.cluster'* )
    [[ "$1" != ps ]] || exit 0
    if [[ "$MOCK_CASE" == label ]]; then echo foreign; else echo ok-hitl-hotl-lab; fi ;;
  *) exit 2 ;;
esac
SH
chmod +x "$TEMP/bin/"*
export PATH="$TEMP/bin:$PATH"
for MOCK_CASE in context server uid container label missing-owner malformed-owner valid; do
  export MOCK_CASE
  : > "$MOCK_STATE"; : > "$MOCK_LOG"
  printf 'private test config\n' > "$TEMP/lab/.runtime/kubeconfig"
  printf '{"server":"https://localhost:6443","container_id":"container","cluster_uid":"uid"}\n' > "$TEMP/lab/.runtime/owner.json"
  case "$MOCK_CASE" in
    missing-owner) rm "$TEMP/lab/.runtime/owner.json" ;;
    malformed-owner) printf '{invalid\n' > "$TEMP/lab/.runtime/owner.json" ;;
  esac
  rc=0
  bash "$TEMP/lab/scripts/lab.sh" clean > "$TEMP/output" 2>&1 || rc=$?
  if [[ "$MOCK_CASE" == valid ]]; then
    [[ "$rc" == 0 && "$(cat "$MOCK_LOG")" == DELETE ]] || { cat "$TEMP/output"; echo 'FAIL: valid owned cluster was not removable'; exit 1; }
  else
    [[ "$rc" != 0 && ! -s "$MOCK_LOG" && -f "$MOCK_STATE" ]] || { cat "$TEMP/output"; echo "FAIL: $MOCK_CASE did not stop deletion"; exit 1; }
    case "$MOCK_CASE" in
      context) expected='Unexpected Kubernetes context; refusing cluster access' ;;
      server) expected='API server changed; refusing cluster access' ;;
      uid) expected='Cluster UID changed; refusing cluster access' ;;
      container) expected='Cluster container changed; refusing cluster access' ;;
      label) expected='Unexpected kind ownership label' ;;
      missing-owner) expected='Missing regular ownership record; refusing cluster access' ;;
      malformed-owner) expected='API server changed; refusing cluster access' ;;
    esac
    grep -Fxq "FAIL: $expected" "$TEMP/output" || {
      cat "$TEMP/output"; echo "FAIL: $MOCK_CASE failed for an unrelated reason"; exit 1;
    }
  fi
  printf 'PASS: cleanup safety (%s)\n' "$MOCK_CASE"
done
