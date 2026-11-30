#!/bin/sh
set -eu
for mutation in revoke capacity digest witness ttl wire; do
 rm -rf /tmp/repair-mutant
 cp -R /original /tmp/repair-mutant
 cd /tmp/repair-mutant
 case "$mutation" in
  revoke)
   sed -i 's/e.state.Stopped || g.Revoked ||/false ||/' repair.go
   test_name=TestRepairRevocationWhileLiveReadIsPreparing
   reason='pre-submit stop did not deny'
   ;;
  capacity)
   sed -i 's/s.CurrentHealthy < 1/s.CurrentHealthy < 0/; s/ready != 1/ready > 2/' repair_kubernetes.go
   test_name=TestRepairCandidateRequiresRemainingHealthyCapacity
   reason='zero healthy capacity allowed repair'
   ;;
  digest)
   sed -i 's/p.Digest != hash ||/false ||/' repair.go
   test_name=TestRepairDeniesMissingRevokedExpiredAndForeignAuthority/digest
   reason='unsafe repair accepted'
   ;;
  witness)
   sed -i 's/w.Identity != repairVerifierIdentity ||/false ||/' repair.go
   test_name=TestRepairReadbackRejectsSelfClaimsAndLosesNoHealthyReplica
   reason='untrustworthy read-back accepted: self'
   ;;
  ttl)
   sed -i 's/Expires: issued.Add(ttl)/Expires: e.clock().Add(ttl)/' repair.go
   test_name=TestRepairMaximumTTLUsesOneIssuanceInstant
   reason='maximum TTL drifted'
   ;;
  wire)
   sed -i 's/"operation_id":[[:space:]]*p.ID/"operation_id": p.MandateID/' repair_server.go
   test_name=TestRepairWireExposesOnlyExplicitOperationID
   reason='ambiguous repair operation identifier'
   ;;
 esac
 if go test -run "$test_name" . > /tmp/repair-mutation-result 2>&1;then cat /tmp/repair-mutation-result;echo "FAIL: repair $mutation mutation escaped";exit 1;fi
 cat /tmp/repair-mutation-result
 grep -q "$reason" /tmp/repair-mutation-result || { echo 'FAIL: wrong repair mutation failure cause';exit 1; }
 echo "PASS: repair $mutation mutation failed for its expected semantic reason"
done
