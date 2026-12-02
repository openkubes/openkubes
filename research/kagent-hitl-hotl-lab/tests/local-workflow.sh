#!/usr/bin/env bash
# Mock checks of orchestration, not evidence of live Kubernetes enforcement.
set -euo pipefail
umask 077
ROOT=$(cd "$(dirname "$0")/.." && pwd -P)
TEMP=$(mktemp -d "${TMPDIR:-/tmp}/ok236-local-workflow.XXXXXX")
trap 'rm -rf "$TEMP"' EXIT
if [[ "${1:-}" == --mutation ]]; then
  sed 's/\.spec.failurePolicy=="Fail"/true/' "$ROOT/scripts/local-demo.sh" > "$TEMP/mutant.sh"
  if bash "$0" "$TEMP/mutant.sh" > "$TEMP/result" 2>&1; then
    cat "$TEMP/result"; echo 'FAIL: weakened readiness check escaped detection'; exit 1
  fi
  cat "$TEMP/result"
  grep -Fxq 'FAIL: fail-open policy was reported ready' "$TEMP/result" || {
    echo 'FAIL: readiness mutant failed for an unrelated reason'; exit 1;
  }
  echo 'PASS: removing fail-closed assertion caused the expected test failure'
  exit 0
fi
source "${1:-$ROOT/scripts/local-demo.sh}"
die() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
expect_failure() {
  local output=$1 message=$2 rc
  shift 2
  # Do not place the function under test inside an `if`: Bash would disable
  # errexit throughout that function and conceal the actual stopping behavior.
  set +e
  (set -e; "$@") > "$output" 2>&1
  rc=$?
  set -e
  [[ "$rc" != 0 ]] || die "$message"
}
LAB_DIR="$TEMP/lab"; RUNTIME="$LAB_DIR/.runtime"
mkdir -p "$RUNTIME"
cp "$ROOT/.env.example" "$LAB_DIR/.env.example"
local_demo_configure > /dev/null
grep -Fxq 'MODEL_NAME=llamacpp:87fdbf184e8b785e7baa1f9c8c121fbccf059c0bc64267c29e075784031fc584' "$LAB_DIR/.env" || die 'Wrong selected model'
printf 'MODEL_NAME=qwen3:14b\n' > "$LAB_DIR/.env"
local_demo_configure > /dev/null
[[ "$(cat "$LAB_DIR/.env")" == MODEL_NAME=qwen3:14b ]] || die 'Existing configuration changed'
rm "$LAB_DIR/.env"
printf 'private\n' > "$TEMP/external"
ln -s "$TEMP/external" "$LAB_DIR/.env"
expect_failure "$TEMP/config-result" 'Symlink configuration accepted' local_demo_configure
grep -Fq 'Existing .env must be a regular non-symlink file' "$TEMP/config-result" || die 'Unrelated configuration failure'
[[ "$(cat "$TEMP/external")" == private ]] || die 'Symlink target changed'
rm "$LAB_DIR/.env"
echo 'PASS: selected profile, existing config preservation and symlink refusal'

export MODEL_PROVIDER=Ollama MODEL_NAME=test-model MODEL_NUM_CTX=32768
LOG="$TEMP/calls"; : > "$LOG"
# Evidence creation is exercised by live install/admission checks. Keep this
# isolated orchestration suite from leaving private cohorts on the host.
local_demo_evidence() { :; }
MOCK_BAD_CONTEXT=0; MOCK_CRD=0; MOCK_POLICY=0; MOCK_API_ERROR=0; MOCK_FAIL=''
assert_context() { [[ "$MOCK_BAD_CONTEXT" == 0 ]] || die 'Unexpected Kubernetes context; refusing cluster access'; }
model_check() { :; }
local_demo_make() {
  local target
  for target in "$@"; do
    printf '%s\n' "$target" >> "$LOG"
    [[ "$target" != "$MOCK_FAIL" ]] || return 42
    case "$target" in
      up) printf '{"cluster_uid":"owned"}\n' > "$RUNTIME/owner.json" ;;
      hitl-install|hotl-install|permission-install)
        printf '{"cluster_uid":"owned"}\n' > "$RUNTIME/${target%-install}-enabled.json" ;;
      admission-install) MOCK_CRD=1; MOCK_POLICY=1 ;;
    esac
  done
}
kubectl_read() {
  case "$*" in
    'rollout status '*) return 0 ;;
    'get crd '*) [[ "$MOCK_API_ERROR" == 0 ]] || return 7; if [[ "$MOCK_CRD" == 1 ]]; then echo crd/owned; fi ;;
    'get namespacedvalidatingpolicies.'*) if [[ "$MOCK_POLICY" == 1 ]]; then echo policy/owned; fi ;;
    'get deployment lab-repair-executor '*) if [[ -f "$RUNTIME/hotl-enabled.json" ]]; then echo deployment/owned; fi ;;
    'get modelconfig '*) printf '{"spec":{"provider":"Ollama","model":"test-model","ollama":{"host":"http://lab-runtime-gateway.kagent.svc.cluster.local:8091","options":{"num_ctx":"32768"}}}}\n' ;;
    'get namespacedvalidatingpolicy '*) printf '{"metadata":{"namespace":"kagent-lab"},"spec":{"validationActions":["Deny"],"failurePolicy":"%s","evaluation":{"admission":{"enabled":true}}},"status":{"conditionStatus":{"ready":true}}}\n' "$MOCK_FAILURE_POLICY" ;;
    'get deployment healthy repair-once '*) echo '{"items":[]}' ;;
    'get cronjob '*) echo '{"spec":{"suspend":true}}' ;;
    *) die "Unexpected test command: $*" ;;
  esac
}
local_demo_install > "$TEMP/fresh" 2>&1
printf '%s\n' preflight up hitl-install hotl-install permission-install kyverno-charts admission-install hotl-stop operator-ui-build local-verify > "$TEMP/expected"
cmp "$TEMP/expected" "$LOG" || die 'Incomplete or unsafe fresh installation order'
echo 'PASS: full fresh install ordering; no grants, downloads, UI launch or scheduler start'
: > "$LOG"
local_demo_install > "$TEMP/repeat" 2>&1
printf '%s\n' preflight hotl-stop hotl-stop operator-ui-build local-verify > "$TEMP/expected"
cmp "$TEMP/expected" "$LOG" || die 'Existing installation was reset'
echo 'PASS: repeat installation keeps existing fixtures, model and decisions'
: > "$LOG"
MOCK_BAD_CONTEXT=1 expect_failure "$TEMP/context" 'Foreign context accepted' local_demo_install
[[ "$(cat "$LOG")" == preflight ]] || die 'Foreign context reached a cluster action'
echo 'PASS: foreign ownership blocks orchestration'
: > "$LOG"
MOCK_API_ERROR=1 expect_failure "$TEMP/api" 'Admission API error accepted' local_demo_install
if grep -Eq '^(kyverno-charts|admission-install|operator-ui-build|local-verify)$' "$LOG"; then die 'API failure triggered fallback installation'; fi
echo 'PASS: admission read failure does not trigger an installation fallback'
rm "$RUNTIME/hotl-enabled.json" "$RUNTIME/permission-enabled.json"
: > "$LOG"
MOCK_FAIL=hotl-install expect_failure "$TEMP/failure" 'Failed installation reported success' local_demo_install
if grep -Eq '^(permission-install|admission-install|operator-ui-build|local-verify)$' "$LOG"; then die 'Failed installation continued'; fi
echo 'PASS: failed component stops subsequent installation steps'
: > "$LOG"
MOCK_BAD_CONTEXT=1 expect_failure "$TEMP/cleanup" 'Foreign cleanup accepted' local_demo_clean
[[ ! -s "$LOG" ]] || die 'Foreign cleanup reached a child target'
echo 'PASS: cleanup refuses foreign ownership before any child operation'
MOCK_FAILURE_POLICY=Fail local_demo_verify > "$TEMP/verify" 2>&1
MOCK_FAILURE_POLICY=Ignore expect_failure "$TEMP/fail-open" 'fail-open policy was reported ready' local_demo_verify
grep -Fq 'Admission policy is not ready and enforcing' "$TEMP/fail-open" || die 'Unrelated fail-open rejection'
echo 'PASS: healthy readiness control passes; fail-open policy rejected'

mkdir -p "$RUNTIME/operator-ui"
CONNECT_FILE=connect-0123456789ab.url; UI_PORT=8086
printf 'http://127.0.0.1:8086/#pair=%064d\n' 0 > "$RUNTIME/operator-ui/$CONNECT_FILE"
: > "$LOG"
open() { echo OPEN >> "$LOG"; }
uname() { echo Darwin; }
local_demo_open
[[ "$(cat "$LOG")" == OPEN ]] || die 'Valid local pairing link was not opened'
: > "$LOG"
printf 'https://foreign.invalid/#pair=%064d\n' 0 > "$RUNTIME/operator-ui/$CONNECT_FILE"
expect_failure "$TEMP/foreign-link" 'Foreign pairing URL accepted' local_demo_open
[[ ! -s "$LOG" ]] || die 'Foreign pairing URL reached the browser'
rm "$RUNTIME/operator-ui/$CONNECT_FILE"
ln -s "$TEMP/external" "$RUNTIME/operator-ui/$CONNECT_FILE"
expect_failure "$TEMP/pairing-symlink" 'Symlink pairing file accepted' local_demo_open
[[ ! -s "$LOG" ]] || die 'Symlink pairing file reached the browser'
echo 'PASS: local pairing opener accepts only the configured loopback URL and a regular file'
