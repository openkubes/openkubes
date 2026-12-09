#!/usr/bin/env bash
# Mock checks of orchestration, not evidence of live Kubernetes enforcement.
set -euo pipefail
umask 077
ROOT=$(cd "$(dirname "$0")/.." && pwd -P)
TEMP=$(mktemp -d "${TMPDIR:-/tmp}/ok236-local-workflow.XXXXXX")
trap 'rm -rf "$TEMP"' EXIT
if [[ "${1:-}" == --mutation ]]; then
  mutant() {
    local expression=$1 expected=$2
    sed "$expression" "$ROOT/scripts/local-demo.sh" > "$TEMP/mutant.sh"
    cmp -s "$ROOT/scripts/local-demo.sh" "$TEMP/mutant.sh" && { echo "FAIL: mutant did not apply: $expression"; exit 1; }
    if bash "$0" "$TEMP/mutant.sh" > "$TEMP/result" 2>&1; then
      cat "$TEMP/result"; echo 'FAIL: weakened readiness check escaped detection'; exit 1
    fi
    cat "$TEMP/result"
    grep -Fxq "FAIL: $expected" "$TEMP/result" || {
      echo 'FAIL: readiness mutant failed for an unrelated reason'; exit 1;
    }
  }
  mutant 's/\.spec.failurePolicy=="Fail"/true/' 'fail-open policy was reported ready'
  mutant 's/== absent \]\] || die/!= x ]] || die/' 'missing policy was accepted without opt-in'
  mutant 's/admission=absent$/admission=enforced/' 'Missing policy not reported as NOT PROVEN'
  echo 'PASS: removing fail-closed assertions caused the expected test failures'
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
    'get namespacedvalidatingpolicy '*) [[ "$MOCK_FAILURE_POLICY" != absent ]] || return 0; printf '{"metadata":{"namespace":"kagent-lab"},"spec":{"validationActions":["Deny"],"failurePolicy":"%s","evaluation":{"admission":{"enabled":true}}},"status":{"conditionStatus":{"ready":true}}}\n' "$MOCK_FAILURE_POLICY" ;;
    'get deployments -n kagent-lab '*) echo '{"items":[]}' ;;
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
grep -Fxq 'PASS: full stack readiness, exact model profile and admission enforcement configuration.' "$TEMP/verify" || die 'Enforced policy not reported'
MOCK_FAILURE_POLICY=absent expect_failure "$TEMP/absent" 'missing policy was accepted without opt-in' local_demo_verify
grep -Fq 'Admission policy is not ready and enforcing' "$TEMP/absent" || die 'Unrelated missing-policy rejection'
ADMISSION_POLICY=absent MOCK_FAILURE_POLICY=absent local_demo_verify > "$TEMP/absent-ok" 2>&1
grep -Fq 'NOT PROVEN: admission policy lab-workload-boundary is absent' "$TEMP/absent-ok" || die 'Missing policy not reported as NOT PROVEN'
if grep -Fq 'admission enforcement configuration' "$TEMP/absent-ok"; then die 'Missing policy reported as enforced'; fi
ADMISSION_POLICY=absent MOCK_FAILURE_POLICY=Ignore expect_failure "$TEMP/absent-fail-open" 'opt-in relaxed a present fail-open policy' local_demo_verify
grep -Fq 'Admission policy is not ready and enforcing' "$TEMP/absent-fail-open" || die 'Unrelated present-policy rejection'
echo 'PASS: healthy readiness control passes; fail-open policy rejected; missing policy needs explicit opt-in and stays NOT PROVEN'

mkdir -p "$RUNTIME/operator-ui"
UI_PORT=8086
printf 'http://127.0.0.1:8086/#connect=%064d\n' 0 > "$RUNTIME/operator-ui/connect.url"
: > "$LOG"
open() { echo OPEN >> "$LOG"; }
uname() { echo Darwin; }
local_demo_open
[[ "$(cat "$LOG")" == OPEN ]] || die 'Valid local connection link was not opened'
: > "$LOG"
printf 'https://foreign.invalid/#connect=%064d\n' 0 > "$RUNTIME/operator-ui/connect.url"
expect_failure "$TEMP/foreign-link" 'Foreign connection URL accepted' local_demo_open
[[ ! -s "$LOG" ]] || die 'Foreign connection URL reached the browser'
rm "$RUNTIME/operator-ui/connect.url"
ln -s "$TEMP/external" "$RUNTIME/operator-ui/connect.url"
expect_failure "$TEMP/connection-symlink" 'Symlink connection file accepted' local_demo_open
[[ ! -s "$LOG" ]] || die 'Symlink connection file reached the browser'
echo 'PASS: local connection opener accepts only the configured loopback URL and a regular file'

# Exercise the pause/resume entry points without a Docker daemon.
NODE_STATE="$TEMP/node-state"
printf 'running\n' > "$NODE_STATE"
assert_cluster_config() { assert_context; }
owned_container_id() { printf 'owned-container\n'; }
local_demo_close_ui() { echo close-ui >> "$LOG"; }
local_demo_unload_model() { echo unload-model >> "$LOG"; }
kubectl_read() {
  case "$*" in
    'get deployment lab-repair-executor '*) echo deployment/lab-repair-executor ;;
    *'get jobs -o json') printf '{"items":[]}\n' ;;
    '--request-timeout=3s get --raw=/readyz') echo api-ready >> "$LOG" ;;
    *) die "Unexpected lifecycle read: $*" ;;
  esac
}
docker() {
  case "$*" in
    'inspect owned-container --format {{.State.Status}}') cat "$NODE_STATE" ;;
    'stop --timeout 35 owned-container') echo stop-container >> "$LOG"; printf 'exited\n' > "$NODE_STATE" ;;
    'start owned-container') echo start-container >> "$LOG"; printf 'running\n' > "$NODE_STATE" ;;
    *) die "Unexpected lifecycle Docker action: $*" ;;
  esac
}
: > "$LOG"
MOCK_FAIL=local-stop expect_failure "$TEMP/pause-failure" 'Pause continued after revocation failed' local_demo_pause
[[ "$(cat "$NODE_STATE")" == running ]] || die 'Failed revocation reached Docker stop'
: > "$LOG"
MOCK_BAD_CONTEXT=1 expect_failure "$TEMP/pause-identity" 'Pause accepted a mismatched cluster' local_demo_pause
[[ ! -s "$LOG" ]] || die 'Unsafe pause reached a child action'

local_demo_pause > "$TEMP/pause"
printf '%s\n' close-ui local-stop stop-container unload-model > "$TEMP/expected"
cmp "$TEMP/expected" "$LOG" || die 'Pause did not close the console and revoke before Docker stop'
[[ "$(cat "$NODE_STATE")" == exited ]] || die 'Pause did not stop the owned container'
: > "$LOG"
local_demo_pause > "$TEMP/pause-repeat"
printf '%s\n' close-ui unload-model > "$TEMP/expected"
cmp "$TEMP/expected" "$LOG" || die 'Repeating pause attempted more cluster changes'
: > "$LOG"
MOCK_BAD_CONTEXT=1 expect_failure "$TEMP/resume-identity" 'Resume accepted a mismatched cluster' local_demo_resume
[[ ! -s "$LOG" && "$(cat "$NODE_STATE")" == exited ]] || die 'Unsafe resume reached Docker start'
local_demo_resume > "$TEMP/resume"
printf '%s\n' start-container api-ready local-verify local-ui > "$TEMP/expected"
cmp "$TEMP/expected" "$LOG" || die 'Resume did not keep the cluster and verify readiness before opening the UI'
echo 'PASS: pause/resume preserves state, refuses foreign ownership and stops on failed revocation'
