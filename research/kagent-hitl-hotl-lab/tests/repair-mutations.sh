#!/bin/sh
set -eu
for mutation in revoke capacity digest witness ttl wire report-count report-status report-membership report-witness report-error observation-count final-read envelope-wire envelope-value envelope-hint envelope-healthy parallel-supersede parallel-block parallel-rotation parallel-limit; do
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
   sed -i 's/s.CurrentHealthy < s.DesiredHealthy/false/; s/ready != len(s.Pods)-1 || ready < s.DesiredHealthy/false/' repair_kubernetes.go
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
  envelope-wire)
   sed -i 's/detail\["final_response"\] = report.FinalResponse/_ = report.FinalResponse/' server.go
   test_name=TestRepairFinalResponseSurvivesRevokedError
   reason='missing single-field final response'
   ;;
  envelope-value)
   sed -i 's/FinalResponse{FinalReport: final}/FinalResponse{FinalReport: "Operation status: FORGED_VERIFIED."}/' reporting.go
   test_name=TestRepairFinalResponseSurvivesRevokedError
   reason='final response differs from recorded report'
   ;;
  envelope-hint)
   sed -i '/detail\["next_step"\] = "Return the final_response/c\                detail["next_step"] = "Quote the error and stop."' server.go
   test_name=TestRepairFinalResponseSurvivesRevokedError
   reason='denial guidance does not require the JSON final response'
   ;;
  envelope-healthy)
   sed -i 's/healthy\["final_response"\] = report.FinalResponse/_ = report.FinalResponse/' repair_server.go
   test_name=TestRepairFinalResponseForVerifiedAndHealthyTools
   reason='missing single-field final response for HEALTHY'
   ;;
  report-count)
   sed -i 's/n := s.DeploymentReplicas/n := s.DesiredHealthy/' reporting.go
   test_name=TestRepairReportsActualCountsAndIndependentReplacement
   reason='conflated deployment/PDB or replacement counts'
   ;;
  report-witness)
   sed -i 's/requestError == "" \&\& p.Status == "VERIFIED" \&\& p.Witness != nil \&\& p.Witness.Observed.DeploymentReplicas >= 2 \&\& repaired(\*p, \*p.Witness)/p.Witness != nil/' reporting.go
   test_name=TestRepairReportsActualCountsAndIndependentReplacement
   reason='report invented independent verification'
   ;;
  report-error)
   sed -i 's/if report, ok := value.(ModelReport); ok {/if report, ok := value.(ModelReport); ok \&\& false {/' server.go
   test_name=TestRepairMCPErrorRetainsDurableDenialAndErrorFlag
   reason='MCP denial lost actual terminal report/error semantics'
   ;;
  observation-count)
   sed -i 's/DeploymentReplicas: int(replicas)/DeploymentReplicas: 1/' repair_kubernetes.go
   test_name=TestRepairObservationSeparatesDeploymentReplicasFromPDB
   reason='actual Deployment and PDB counts conflated'
   ;;
  final-read)
   sed -i 's/return proposalStatusView(\&copy)/return proposalView(\&copy)/' server.go
   test_name=TestProposalFinalReportRequiresActualStatusRead
   reason='missing durable rejection report'
   ;;

  parallel-supersede)
   sed -i 's/if !g.Revoked \&\& repairDeployment(g.DeploymentName) == name {/if !g.Revoked {/' repair.go
   test_name=TestRepairParallelMandatesRepairEachDeployment
   reason='a grant for another deployment revoked an existing mandate'
   ;;
  parallel-block)
   sed -i 's/if repairDeployment(other.Before.DeploymentName) != repairDeployment(p.Before.DeploymentName) {/if true {/' repair.go
   test_name=TestRepairUncertainOutcomeBlocksOnlyItsDeployment
   reason='uncertain outcome did not block its own deployment'
   ;;
  parallel-rotation)
   sed -i 's/} else if e.cursor != "" {/} else if false {/' repair.go
   test_name=TestRepairRotationDoesNotStarveOtherDeployments
   reason='checks did not rotate across deployments needing attention'
   ;;
  parallel-limit)
   sed -i 's/if parallel >= maxParallelMandates {/if false {/' repair.go
   test_name=TestRepairParallelMandateLimit
   reason='parallel mandate limit not enforced'
   ;;
  report-status)
   sed -i 's/o.Status = p.Status/o.Status = "PENDING"/' reporting.go
   test_name=TestRepairMCPErrorRetainsDurableDenialAndErrorFlag
   reason='MCP denial lost actual terminal report/error semantics'
   ;;
  report-membership)
   sed -i 's/preserved++/replacements++/' reporting.go
   test_name=TestRepairReportsActualCountsAndIndependentReplacement
   reason='conflated deployment/PDB or replacement counts'
   ;;

 esac
 if diff -r -q /original /tmp/repair-mutant > /dev/null; then echo "FAIL: repair $mutation mutation did not change the source"; exit 1; fi
 if go test -run "$test_name" . > /tmp/repair-mutation-result 2>&1;then cat /tmp/repair-mutation-result;echo "FAIL: repair $mutation mutation escaped";exit 1;fi
 cat /tmp/repair-mutation-result
 grep -q "$reason" /tmp/repair-mutation-result || { echo 'FAIL: wrong repair mutation failure cause';exit 1; }
 echo "PASS: repair $mutation mutation failed for its expected semantic reason"
done

cd /original
go test .
