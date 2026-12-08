#!/usr/bin/env bash
# Applies 0001_init.sqlite.sql to a throwaway database and proves that each
# defense-in-depth guard refuses a violating write for its own reason. Needs only
# the sqlite3 CLI. Spec-level check; the Go store has its own tests (Step 5).
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
db="$(mktemp -d)/ledger.db"
trap 'rm -rf "$(dirname "$db")"' EXIT
pass=0
fail=0

run() { sqlite3 -bail "$db" "PRAGMA foreign_keys = ON; $1" 2>&1; }
ok() {
  local name="$1" sql="$2" out
  if out="$(run "$sql")"; then pass=$((pass + 1)); echo "PASS: $name"
  else fail=$((fail + 1)); echo "FAIL: $name -> $out"; fi
}
refused() {
  local name="$1" sql="$2" reason="$3" out
  if out="$(run "$sql")"; then fail=$((fail + 1)); echo "FAIL: $name was accepted"
  elif grep -q -- "$reason" <<<"$out"; then pass=$((pass + 1)); echo "PASS: $name refused ($reason)"
  else fail=$((fail + 1)); echo "FAIL: $name refused for another reason: $out"; fi
}

id() { printf '%032d' "$1"; }
dg() { printf '%064d' "$1"; }
T0='2026-12-08T10:00:00.000000Z'
T1='2026-12-08T10:10:00.000000Z'

sqlite3 -bail "$db" < "$here/0001_init.sqlite.sql"
echo "PASS: migration applies to an empty database"; pass=$((pass + 1))

ok "seed policy, mandate, proposals" "
INSERT INTO policies VALUES ('$(dg 1)', 'lab', '{}', '$T0', 'test');
INSERT INTO active_policy VALUES (1, '$(dg 1)', '$T0');
INSERT INTO mandates (id, cluster_uid, policy_digest, rule_name, action, namespace, target_kind, target_name, target_uid,
  pins, options, digest, requested_by_iss, requested_by_sub, auth_method, created_at, ttl_seconds, activated_at, expires_at,
  max_uses, uses, min_interval_seconds, status, status_changed_at)
VALUES ('$(id 1)', 'c', '$(dg 1)', 'lab-evict', 'evict_unhealthy_pod', 'kagent-lab', 'Deployment', 'web', 'u1',
  '{}', '{}', '$(dg 2)', 'iss', 'alice', 'oidc', '$T0', 3600, '$T0', '$T1', 3, 1, 60, 'ACTIVE', '$T0');
INSERT INTO proposals VALUES ('$(id 2)', 'c', '$(dg 1)', 'lab-scale', 'scale_deployment', 'kagent-lab', 'Deployment', 'web', 'u1',
  'HITL_REQUIRED', 'agent', 'iss', 'agent-hitl', 'service', NULL, NULL, '{}', '{}', '{}', '{}', '{}', 'jcs-v1', 'r-v1',
  '$(dg 3)', '$(dg 4)', '$T0', '$T1', 'PENDING', NULL);
INSERT INTO proposals VALUES ('$(id 3)', 'c', '$(dg 1)', 'lab-scale', 'scale_deployment', 'kagent-lab', 'Deployment', 'web', 'u1',
  'HITL_REQUIRED', 'agent', 'iss', 'agent-hitl', 'service', NULL, NULL, '{}', '{}', '{}', '{}', '{}', 'jcs-v1', 'r-v1',
  '$(dg 5)', '$(dg 6)', '$T0', '$T1', 'PENDING', NULL);"

refused "detector proposal without mandate" "
INSERT INTO proposals VALUES ('$(id 9)', 'c', '$(dg 1)', 'lab-evict', 'evict_unhealthy_pod', 'kagent-lab', 'Deployment', 'web', 'u1',
  'HOTL_ELIGIBLE', 'detector', 'iss', 'detector', 'service', NULL, NULL, '{}', '{}', '{}', '{}', '{}', 'jcs-v1', 'r-v1',
  '$(dg 7)', '$(dg 8)', '$T0', '$T1', 'PENDING', NULL);" "CHECK constraint failed"

refused "agent proposal bound to a mandate" "
INSERT INTO proposals VALUES ('$(id 16)', 'c', '$(dg 1)', 'lab-evict', 'evict_unhealthy_pod', 'kagent-lab', 'Deployment', 'web', 'u1',
  'HOTL_ELIGIBLE', 'agent', 'iss', 'agent', 'service', '$(id 1)', NULL, '{}', '{}', '{}', '{}', '{}', 'jcs-v1', 'r-v1',
  '$(dg 16)', '$(dg 17)', '$T0', '$T1', 'PENDING', NULL);" "CHECK constraint failed"

refused "proposal digest rewrite" "UPDATE proposals SET digest = '$(dg 9)' WHERE id = '$(id 2)';" "canonical content is immutable"

refused "rejection without reason" "
INSERT INTO decisions VALUES ('$(id 4)', 'proposal', '$(id 2)', '$(dg 4)', '$(dg 3)', 'reject', NULL, 'iss', 'bob', NULL, '[]', '[]', 'oidc', '$T0');" \
  "CHECK constraint failed"

ok "approve, authorize, consume" "
INSERT INTO decisions VALUES ('$(id 4)', 'proposal', '$(id 2)', '$(dg 4)', '$(dg 3)', 'approve', NULL, 'iss', 'bob', NULL, '[]', '[\"approver\"]', 'oidc', '$T0');
INSERT INTO authorizations VALUES ('$(id 5)', '$(id 2)', '$(dg 4)', '$(dg 3)', '$T0', '$T1', 'ISSUED', '$T0', NULL, NULL);
UPDATE proposals SET status = 'AUTHORIZED' WHERE id = '$(id 2)';
UPDATE authorizations SET status = 'CONSUMED' WHERE id = '$(id 5)';"

refused "second decision by the same principal" "
INSERT INTO decisions VALUES ('$(id 6)', 'proposal', '$(id 2)', '$(dg 4)', '$(dg 3)', 'approve', NULL, 'iss', 'bob', NULL, '[]', '[]', 'oidc', '$T0');" \
  "UNIQUE constraint failed"

refused "decision edit" "UPDATE decisions SET verdict = 'reject', reason = 'x' WHERE id = '$(id 4)';" "decisions are immutable"
refused "restore consumed authority" "UPDATE authorizations SET status = 'ISSUED' WHERE id = '$(id 5)';" "consumed authority is never restored"
refused "second authorization for one proposal" "
INSERT INTO authorizations VALUES ('$(id 7)', '$(id 2)', '$(dg 4)', '$(dg 3)', '$T0', '$T1', 'ISSUED', '$T0', NULL, NULL);" \
  "UNIQUE constraint failed"

ok "claim operation and open block" "
INSERT INTO operations VALUES ('$(id 8)', '$(id 2)', '$(id 5)', NULL, 't-1', 'sa:executor', 'c', 'kagent-lab', 'Deployment', 'web', 'u1',
  '{}', '$(dg 10)', '$T0', NULL, NULL, 'EXECUTING', NULL, NULL);
INSERT INTO blocks VALUES ('$(id 9)', 'c', 'kagent-lab', 'Deployment', 'web', 'u1', '$(id 8)', '$T0', NULL, NULL, NULL);
UPDATE proposals SET status = 'EXECUTED' WHERE id = '$(id 2)';"

refused "second execution attempt of one proposal" "
INSERT INTO operations VALUES ('$(id 10)', '$(id 2)', NULL, '$(id 1)', 't-2', 'sa:executor', 'c', 'kagent-lab', 'Deployment', 'web', 'u1',
  '{}', '$(dg 11)', '$T0', NULL, NULL, 'EXECUTING', NULL, NULL);" "UNIQUE constraint failed"

ok "second proposal authorized" "
INSERT INTO authorizations VALUES ('$(id 15)', '$(id 3)', '$(dg 6)', '$(dg 5)', '$T0', '$T1', 'ISSUED', '$T0', NULL, NULL);"
refused "operation with both authorization and mandate" "
INSERT INTO operations VALUES ('$(id 10)', '$(id 3)', '$(id 15)', '$(id 1)', 't-3', 'sa:executor', 'c', 'kagent-lab', 'Deployment', 'web', 'u1',
  '{}', '$(dg 12)', '$T0', NULL, NULL, 'EXECUTING', NULL, NULL);" "CHECK constraint failed"

refused "executor writes VERIFIED directly" "UPDATE operations SET status = 'VERIFIED' WHERE id = '$(id 8)';" "illegal operation status transition"

refused "second open block on the same target" "
INSERT INTO operations VALUES ('$(id 11)', '$(id 3)', NULL, '$(id 1)', 't-4', 'sa:executor', 'c', 'kagent-lab', 'Deployment', 'web', 'u1',
  '{}', '$(dg 13)', '$T0', NULL, NULL, 'EXECUTING', NULL, NULL);
INSERT INTO blocks VALUES ('$(id 12)', 'c', 'kagent-lab', 'Deployment', 'web', 'u1', '$(id 11)', '$T0', NULL, NULL, NULL);" \
  "UNIQUE constraint failed"

refused "delete an open block" "DELETE FROM blocks WHERE id = '$(id 9)';" "never deleted while open"
refused "mandate uses decrease" "UPDATE mandates SET uses = 0 WHERE id = '$(id 1)';" "never decrease"
refused "widen a mandate" "UPDATE mandates SET max_uses = 10 WHERE id = '$(id 1)';" "binding is immutable"

ok "UNKNOWN, attestation, reconciliation clears block" "
UPDATE operations SET status = 'UNKNOWN', result_at = '$T0', reason = 'timeout' WHERE id = '$(id 8)';
INSERT INTO attestations VALUES ('$(id 13)', '$(id 8)', 'reconciliation', 'sa:witness', 'k1', 'c', 'kagent-lab', 'Deployment', 'web',
  '$T1', '{}', '$(dg 14)', 'sig', '$T1', 'NOT_EVALUATED');
INSERT INTO reconciliations VALUES ('$(id 14)', '$(id 8)', '$(id 13)', 'MATCHES_INTENDED', 'MATCHES_INTENDED', 'annotation present',
  '$(dg 15)', 'iss', 'carol', '$T1', 'COMPLETED', '$T1');
UPDATE operations SET status = 'RECONCILED' WHERE id = '$(id 8)';
UPDATE blocks SET cleared_at = '$T1', cleared_by = 'reconciliation', clearing_ref = '$(id 14)' WHERE id = '$(id 9)';"

refused "re-open a reconciled operation" "UPDATE operations SET status = 'UNKNOWN' WHERE id = '$(id 8)';" "illegal operation status transition"
refused "clear a block twice" "UPDATE blocks SET cleared_by = 'verification' WHERE id = '$(id 9)';" "only be cleared, once"
refused "attestation edit" "UPDATE attestations SET verdict = 'SATISFIED' WHERE id = '$(id 13)';" "attestations are immutable"

ok "append event" "INSERT INTO events (at, kind, actor, payload, prev_hash, hash) VALUES ('$T0', 'PROPOSED', 'a', '{}', '$(dg 0)', '$(dg 20)');"
refused "event rewrite" "UPDATE events SET kind = 'APPROVED' WHERE seq = 1;" "append-only"
refused "event delete" "DELETE FROM events WHERE seq = 1;" "append-only"

echo "smoke-test: $pass passed, $fail failed"
[[ $fail -eq 0 ]]
