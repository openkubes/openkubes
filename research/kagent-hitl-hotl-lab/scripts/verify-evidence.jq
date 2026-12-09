def target: . | {action,namespace,name,parameter};
($ledger[0].proposals[$id]) as $p |
($ledger[0].grants | [.[] | select(.proposal_id == $id)]) as $grants |
($ledger[0].events | [.[] | select(.proposal_id == $id)]) as $events |
$before[0] as $b | $after[0] as $a |
($p != null and
 $b.identity == "system:serviceaccount:kagent-execution:lab-verifier" and $a.identity == $b.identity and
 ($p.change | target) == ($b.change | target) and ($p.change | target) == ($a.change | target) and
 $b.observed.uid == $p.before.uid and $b.observed.spec_digest == $p.before.spec_digest and
 $b.observed.generation == $p.before.generation and $b.observed.value == $p.before.value and
 $a.at >= $b.at and $a.at > $p.created_at and $a.observed.uid == $b.observed.uid) as $common |
($common and
 if $expect == "approved" then
   ($p.status == "APPLIED_NOT_VERIFIED" or $p.status == "VERIFIED") and ($grants|length) == 1 and
   $grants[0].consumed and ($grants[0].revoked|not) and $grants[0].mode == "one-time" and
   $grants[0].digest == $p.digest and $grants[0].issuer_key_id == "local-operator" and
   ($events | any(.kind == "AUTHORIZED_INTENT" and .approval_id == $grants[0].id and .digest == $p.digest and
     .identity == "system:serviceaccount:kagent-execution:lab-executor" and .at >= $grants[0].issued_at and .at >= $b.at and .at < $grants[0].expires_at)) and
   ($events | any(.kind == "EXECUTION_RESULT" and .approval_id == $grants[0].id and .result == "APPLIED_NOT_VERIFIED" and .at <= $a.at)) and
   $a.observed.value == ($p.before.write_value // $p.change.backend // $p.change.replicas) and
   $a.observed.spec_digest != $b.observed.spec_digest and $a.observed.resource_version != $b.observed.resource_version and
   $a.observed.generation == ($b.observed.generation + 1)
 else
   $p.status == "REJECTED" and ($p.reason|length) > 0 and ($grants|length) == 0 and
   ($events | any(.kind == "REJECTED" and .result == $p.reason and .at >= $b.at and .at <= $a.at)) and
   ($events | any(.kind == "AUTHORIZED_INTENT") | not) and
   $a.observed.spec_digest == $b.observed.spec_digest and $a.observed.value == $b.observed.value and
   $a.observed.generation == $b.observed.generation
 end) as $pass |
# Step 9a: the engine's own signed witness verification, when it has happened.
(($ledger[0].verifications // {})[$id] // []) as $verifications |
if $pass then {schema:"ok236.verified-evidence/v1",result:"PASS",expected:$expect,cluster_uid:$ledger[0].cluster_uid,
 proposal_id:$id,digest:$p.digest,status:$p.status,change:$p.change,patch:$p.patch,approval:$grants,events:$events,before:$b,after:$a,
 witness_verifications:$verifications}
else error("authorization or independent state evidence did not match") end
