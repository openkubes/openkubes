#!/usr/bin/env bash
# Step 9b: red/green for the offline repair evidence check (verify-repair.jq)
# over a ledger exported by the engine's own projection
# (go test -run TestDetectorRepairsUnderMandate with OK236_REPAIR_LEDGER_OUT).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
check="$here/../scripts/verify-repair.jq"
ledger="$here/fixtures/repair-ledger-verified.json"
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
verified() { jq -e --arg mode verified --argjson before '[]' --argjson after '[]' -f "$check" "$1" >/dev/null; }
revoked() { jq -e --arg mode revoked --slurpfile before "$2" --slurpfile after "$3" -f "$check" "$1" >/dev/null; }

verified "$ledger" || { echo 'FAIL: engine-projected verified ledger rejected'; exit 1; }
echo 'PASS: engine-projected verified repair accepted'
for m in \
 '(.operations[]|.client)="agent"' \
 '(.verifications[]|.[]|.verdict)="NOT_SATISFIED"' \
 '(.verifications[]|.[]|.witness_identity)="system:serviceaccount:kagent-execution:lab-repair-executor"' \
 '(.verifications[]|.[]|.key_id)="lab-verifier-1"' \
 '(.operations[]|.independent_readback.identity)="system:serviceaccount:kagent-execution:lab-repair-executor"' \
 '(.operations[]|.independent_readback.observed.pods[0].uid)=(.operations[]|.pod.uid)' \
 '(.operations[]|.independent_readback.observed.pods[0].ready)=false' \
 '(.mandates[]|.uses)=0' \
 '.events+=[.events[]|select(.kind=="AUTHORIZED_INTENT")]' \
 '.events|=map(select(.kind!="INDEPENDENT_READBACK"))' \
 '(.operations[]|.eviction_request.uid)="other"' \
 '(.mandates[]|.max_uses)=11' \
 '(.mandates[]|.issuer_key_id)="model"' \
 '.engine="old"' \
 '(.operations[]|.before.spec_digest)="x"' \
 '(.operations[]|.status)="APPLIED_UNVERIFIED"'; do
  jq "$m" "$ledger" > "$work/mutant.json"
  if verified "$work/mutant.json"; then echo "FAIL: mutation escaped: $m"; exit 1; fi
  echo "PASS: rejected $m"
done

# Restore signs the rolled-out Deployment rather than individual Pods.
jq '
  (.mandates[] | .action)="restore_deployment_rollout" |
  (.mandates[] | .allow_restore)=true |
  (.operations[] | .independent_readback.observed.template_digest) as $digest |
  (.mandates[] | .template_digest)=$digest |
  (.operations[] | .action)="restore_deployment_rollout" |
  (.operations[] | .restore)={restored_template_digest:$digest} |
  (.operations[] | .eviction_request)={verb:"patch",kind:"Deployment",name:"repair-once",namespace:"kagent-lab"} |
  (.operations[] | .before.generation)=1 |
  (.operations[] | .independent_readback.observed) |=
    (del(.pods) | .generation=2 | .deployment_observed_generation=2 |
     .deployment_ready_replicas=.deployment_desired_replicas |
     .deployment_updated_replicas=.deployment_desired_replicas)
' "$ledger" > "$work/restore.json"
verified "$work/restore.json" || { echo 'FAIL: signed stable Deployment restore rejected'; exit 1; }
echo 'PASS: signed stable Deployment restore accepted'
for m in \
 '(.operations[]|.independent_readback.observed.deployment_ready_replicas)=1' \
 '(.operations[]|.independent_readback.observed.deployment_updated_replicas)=1' \
 '(.operations[]|.independent_readback.observed.deployment_observed_generation)=1' \
 '(.operations[]|.restore.restored_template_digest)="other"'; do
  jq "$m" "$work/restore.json" > "$work/mutant.json"
  if verified "$work/mutant.json"; then echo "FAIL: restore mutation escaped: $m"; exit 1; fi
  echo "PASS: rejected restore $m"
done

# Revoked mode: all authority revoked and nothing changed between two reads.
jq '.stopped=true|(.mandates[]|.status)="REVOKED"|(.mandates[]|.revoked)=true' "$ledger" > "$work/revoked.json"
# Two reads after the last recorded event: 1 s and 61 s later.
read_at() { jq --argjson d "$1" '.operations[]|.independent_readback as $w|
  ([$w.at]+[input.events[].at]|map(sub("\\.[0-9]+Z$";"Z")|fromdateiso8601)|max+$d|todateiso8601) as $at|$w|.at=$at' "$ledger" "$ledger"; }
read_at 1 > "$work/before.json"; read_at 61 > "$work/after.json"
revoked "$work/revoked.json" "$work/before.json" "$work/after.json" || { echo 'FAIL: revoked, unchanged state rejected'; exit 1; }
echo 'PASS: revoked and unchanged state accepted'
jq '(.observed.pods[0].uid)="replaced"' "$work/after.json" > "$work/after-changed.json"
if revoked "$work/revoked.json" "$work/before.json" "$work/after-changed.json"; then echo 'FAIL: change after revocation escaped'; exit 1; fi
echo 'PASS: change after revocation rejected'
jq '(.mandates[]|.status)="ACTIVE"|(.mandates[]|.revoked)=false' "$work/revoked.json" > "$work/live.json"
if revoked "$work/live.json" "$work/before.json" "$work/after.json"; then echo 'FAIL: live mandate passed revoked mode'; exit 1; fi
echo 'PASS: live mandate rejected in revoked mode'
