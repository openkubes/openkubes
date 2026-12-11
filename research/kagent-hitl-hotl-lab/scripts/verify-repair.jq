# Independent offline checks over exported private evidence, not model prose.
# Step 9b (D11): repairs are proposed and executed by the engine's detector
# under a human-issued mandate; the signing witness's verdict is the proof.
def epoch: sub("\\.[0-9]+Z$"; "Z") | fromdateiso8601;
def ids: [.pods[].uid] | sort;
def pod_state: [.pods[]|{name,uid,replicaset_uid,ready,fault_exit_23,deleting,phase}] | sort_by(.uid);
def same_intent($a;$b):
  all(["deployment_name","deployment_uid","generation","spec_digest","template_digest","pdb_uid","pdb_digest"][];
    . as $key | $a[$key] == $b[$key]);
def witnessed($op;$ledger):
  any(($ledger.verifications[$op.id] // [])[]; .purpose=="verification" and .verdict=="SATISFIED" and
    .witness_identity=="system:serviceaccount:kagent-execution:lab-repair-verifier" and .key_id=="lab-repair-verifier-1" and
    (.observed_at|epoch) >= ($op.created_at|epoch));
def readback_ok($op;$m;$ledger):
  $op.independent_readback as $w | $w.observed as $s |
  $w.identity == "system:serviceaccount:kagent-execution:lab-repair-verifier" and $w.cluster_uid == $ledger.cluster_uid and
  ($w.at|epoch) >= ($op.created_at|epoch) and $s.deployment_uid == $m.owner_deployment_uid and
  $s.deployment_desired_replicas >= 2 and
  (if $op.action=="restore_deployment_rollout" then
    $s.generation == $op.before.generation + 1 and
    $s.deployment_observed_generation == $s.generation and
    $s.deployment_ready_replicas == $s.deployment_desired_replicas and
    $s.deployment_updated_replicas == $s.deployment_desired_replicas
  else
    ($s.pods|length) == $s.deployment_desired_replicas and
    all($s.pods[]; .ready and (.deleting|not) and .phase=="Running" and .uid != $op.pod.uid)
  end);
def verified_ok($op;$ledger):
  $ledger.mandates[$op.mandate_id] as $m |
  $m != null and $op.client == "detector" and $op.cluster_uid == $ledger.cluster_uid and $op.namespace == "kagent-lab" and
  $m.issuer_key_id == "local-repair-operator" and $m.mode == "standing" and $m.action == $op.action and
  $m.owner_deployment_uid == $op.before.deployment_uid and
  ($m.expires_at|epoch) - ($m.issued_at|epoch) <= 3600 and $m.max_uses <= 10 and $m.min_interval_seconds >= 60 and
  ($op.created_at|epoch) >= ($m.issued_at|epoch) and ($op.created_at|epoch) < ($m.expires_at|epoch) and
  witnessed($op;$ledger) and readback_ok($op;$m;$ledger) and
  (if $op.action == "restore_deployment_rollout" then
     $m.allow_restore == true and $op.eviction_request.verb == "patch" and $op.eviction_request.kind == "Deployment" and
     $op.eviction_request.name == $m.deployment_name and $op.eviction_request.namespace == "kagent-lab" and
     ($m.template_digest|test("^[a-f0-9]{64}$")) and $op.restore.restored_template_digest == $m.template_digest and
     $op.independent_readback.observed.template_digest == $op.restore.restored_template_digest
   else
     $op.action == "evict_unhealthy_owned_pod" and ($op.pod.fault_exit_23 or (($op.pod.failure // "")|length) > 0) and
     $op.eviction_request.verb == "evict" and $op.eviction_request.kind == "Pod" and
     $op.eviction_request.name == $op.pod.name and $op.eviction_request.namespace == "kagent-lab" and
     $op.eviction_request.uid == $op.pod.uid and $op.submission_target.uid == $op.pod.uid and
     $op.eviction_request.resourceVersion == $op.submission_target.resource_version and
     $op.before.pdb_uid == $m.pdb_uid and $op.before.pdb_digest == $m.pdb_digest and $op.before.spec_digest == $m.spec_digest
   end) and
  ($op.request_digest|test("^[a-f0-9]{64}$")) and
  ([ $ledger.events[]|select(.operation_id==$op.id and .kind=="AUTHORIZED_INTENT" and .request_digest==$op.request_digest and
     .mandate_id==$op.mandate_id and .identity=="system:serviceaccount:kagent-execution:lab-repair-executor") ]|length)==1 and
  any($ledger.events[]; .operation_id==$op.id and .kind=="EXECUTION_RESULT" and .result=="APPLIED_UNVERIFIED") and
  any($ledger.events[]; .operation_id==$op.id and .kind=="INDEPENDENT_READBACK" and .result=="VERIFIED");
. as $ledger |
[.operations[]|select(.status=="VERIFIED")] as $verified |
.engine == "ok-control-plane" and
all(.mandates[]; . as $m |
  .uses == ([$ledger.events[]|select(.kind=="AUTHORIZED_INTENT" and .mandate_id==$m.id)]|length)) and
(if $mode=="revoked" then
  .stopped and all(.mandates[]; .revoked and .status != "ACTIVE") and
  same_intent($before[0].observed;$after[0].observed) and
  ($before[0].observed|ids)==($after[0].observed|ids) and
  ($before[0].observed|pod_state)==($after[0].observed|pod_state) and
  ($after[0].at|epoch) > ($before[0].at|epoch) and
  all(.events[]|select(.kind=="AUTHORIZED_INTENT"); (.at|epoch)<($before[0].at|epoch))
else $mode=="verified" and ($verified|length)>0 and all($verified[]; verified_ok(.;$ledger)) end)
