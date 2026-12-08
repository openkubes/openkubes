#!/usr/bin/env bash
# Removes one schema guard at a time in a fresh temporary copy and requires the
# smoke test to fail on exactly the case that guard protects. A mutation that does
# not change the schema is itself a failure (stale pattern).
set -uo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
failed=0

mutate() {
  local name="$1" pattern="$2" replacement="$3" expect="$4" dir out
  dir="$(mktemp -d)"
  cp "$here/smoke-test.sh" "$here/0001_init.sqlite.sql" "$dir/"
  python3 - "$dir/0001_init.sqlite.sql" "$pattern" "$replacement" <<'EOF'
import re, sys
path, pattern, replacement = sys.argv[1:]
text = open(path).read()
changed, count = re.subn(pattern, replacement, text, flags=re.S)
open(path, "w").write(changed)
EOF
  if cmp -s "$here/0001_init.sqlite.sql" "$dir/0001_init.sqlite.sql"; then
    echo "FAIL: $name mutation did not change the schema"; failed=1; return
  fi
  if out="$(bash "$dir/smoke-test.sh" 2>&1)"; then
    echo "FAIL: $name mutation escaped detection"; failed=1
  elif grep -qF "FAIL: $expect" <<<"$out"; then
    echo "PASS: $name mutation caught by \"$expect\""
  else
    echo "FAIL: $name mutation failed for another reason:"; grep '^FAIL' <<<"$out"; failed=1
  fi
}

mutate transition 'CREATE TRIGGER operations_status_transition.*?END;' '' \
  'executor writes VERIFIED directly was accepted'
mutate xor 'CHECK \(\(authorization_id IS NULL\) <> \(mandate_id IS NULL\)\)' 'CHECK (1)' \
  'operation with both authorization and mandate was accepted'
mutate consumed "WHEN OLD.status <> 'ISSUED' AND NEW.status <> OLD.status" 'WHEN 0' \
  'restore consumed authority was accepted'
mutate open-block 'CREATE UNIQUE INDEX blocks_one_open_per_target.*?;' '' \
  'second open block on the same target was accepted'
mutate append-only 'CREATE TRIGGER events_no_update.*?END;' '' \
  'event rewrite was accepted'
mutate detector-mandate "CHECK \(\(origin = 'detector'\) = \(mandate_id IS NOT NULL\)\)," '' \
  'detector proposal without mandate was accepted'
mutate single-execution 'proposal_id        TEXT NOT NULL UNIQUE REFERENCES proposals' \
  'proposal_id        TEXT NOT NULL REFERENCES proposals' \
  'second execution attempt of one proposal was accepted'

exit "$failed"
