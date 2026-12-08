#!/bin/sh
# Runs inside the pinned builder with /original read-only. Require semantic red.
set -eu
for mutation in digest primitive generation autoscaler wire revoked expired;
do
  rm -rf /tmp/mutant
  cp -R /original /tmp/mutant
  cd /tmp/mutant
  case "$mutation" in
    digest)
      sed -i 's/hash != p.Digest/hash == "deliberately-unreachable"/' core.go
      test_name=TestDigestMismatch
      reason='tampered digest executed'
      ;;
    primitive)
      sed -i 's/digest(patch) != digest(checkedPatch(snapshot, field, value))/digest(patch) == digest(checkedPatch(snapshot, field, value))/' kubernetes.go
      test_name=TestTypedPrimitiveRejectsOtherPatchFields
      reason='arbitrary field patch accepted'
      ;;
    generation)
      sed -i 's/s.Generation = int64(gen)/s.Generation = int64(gen) + 1/' kubernetes.go
      test_name=TestLiveScaleSnapshotRequiresOwnershipAndKnownState/valid
      reason='invalid actual snapshot'
      ;;
    autoscaler)
      sed -i 's/ref\["name"\] == c.Name/ref["name"] == "not-selected"/' kubernetes.go
      test_name=TestLiveScaleSnapshotRequiresOwnershipAndKnownState/hpa
      reason='unsafe live state accepted: hpa'
      ;;
    wire)
      sed -i 's/value := p.Change.Backend/value := "wrong"/' wire.go
      test_name=TestFlatWireRoundTripKeepsExactAuthority/set_ingress_backend
      reason='flat schema lost target fields'
      ;;
    revoked)
      sed -i 's/grant.Revoked || /false || /' core.go
      test_name=TestMissingExpiredRevokedAndRejected/revoked
      reason='unauthorized action succeeded'
      ;;
    expired)
      sed -i 's/!e.clock().Before(grant.Expires)/false/' core.go
      test_name=TestMissingExpiredRevokedAndRejected/expired
      reason='unauthorized action succeeded'
      ;;
  esac
  # A pattern that no longer matches would leave a silent no-op mutant.
  if diff -r -q /original /tmp/mutant > /dev/null; then
    echo "FAIL: $mutation mutation did not change the source"; exit 1
  fi
  if go test -run "$test_name" . > /tmp/mutation-result 2>&1; then
    cat /tmp/mutation-result
    echo "FAIL: $mutation mutation escaped detection"; exit 1
  fi
  cat /tmp/mutation-result
  grep -q "$reason" /tmp/mutation-result || { echo 'FAIL: wrong failure cause'; exit 1; }
  echo "PASS: $mutation mutation produced the expected semantic failure"
done
