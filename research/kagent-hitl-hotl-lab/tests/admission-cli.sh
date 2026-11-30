#!/usr/bin/env bash
# No kubeconfig or network is available to these policy-only containers.
set -euo pipefail
image=$1 cases=$2 evidence=$3
[[ "$image" =~ ^reg\.kyverno\.io/kyverno/kyverno-cli@sha256:[a-f0-9]{64}$ ]] || exit 1
for scenario in good bad mutant restored; do
  policy=policy.yaml resource=bad.json
  [[ "$scenario" != good ]] || resource=good.json
  [[ "$scenario" != mutant ]] || policy=mutant.yaml
  rc=0
  docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges:true \
    --tmpfs /tmp:rw,noexec,nosuid,size=64m -v "$cases:/cases:ro" "$image" \
    apply "/cases/$policy" --resource "/cases/$resource" --remove-color \
    > "$evidence/admission-cli-$scenario.log" 2>&1 || rc=$?
  printf '%s\n' "$rc" > "$evidence/admission-cli-$scenario.rc"
  printf 'CLI %s exit=%s\n' "$scenario" "$rc"
  tail -12 "$evidence/admission-cli-$scenario.log"
done
require_denied() {
  local scenario=$1
  [[ "$(cat "$evidence/admission-cli-$scenario.rc")" == 1 ]] &&
    rg -q 'Applying 1 policy rule' "$evidence/admission-cli-$scenario.log" &&
    rg -q 'OK236 secret references' "$evidence/admission-cli-$scenario.log" &&
    rg -q 'pass: 0, fail: 1, warn: 0, error: 0, skip: 0' "$evidence/admission-cli-$scenario.log"
}
[[ "$(cat "$evidence/admission-cli-good.rc")" == 0 ]] &&
  rg -q 'pass: 1, fail: 0, warn: 0, error: 0, skip: 0' "$evidence/admission-cli-good.log" || exit 1
require_denied bad || { echo 'FAIL: original Secret-reference guard not enforced'; exit 1; }
[[ "$(cat "$evidence/admission-cli-mutant.rc")" == 0 ]] &&
  rg -q 'pass: 1, fail: 0, warn: 0, error: 0, skip: 0' "$evidence/admission-cli-mutant.log" || exit 1
if require_denied mutant; then echo 'FAIL: removed Secret guard escaped the negative test'; exit 1; fi
echo 'PASS: deliberate local Secret-guard removal made the deny assertion fail'
require_denied restored || { echo 'FAIL: restored policy did not deny'; exit 1; }
echo 'PASS: restored exact NamespacedValidatingPolicy denied the same resource; active cluster policy was never weakened'
