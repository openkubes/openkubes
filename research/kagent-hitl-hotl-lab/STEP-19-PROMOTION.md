# OK-236 Step 19 adoption draft

The operator approved a Kind-lab checkpoint and an adoption draft. ADR-Platform-036
is Proposed. Platform adoption requires a separate decision and a named consumer
with an actual dependency. The current consumer is the standalone lab console and
its kagent agents.

| Review item | Reference |
|---|---|
| Design, threat model and deferred decisions | [ADR-Platform-036](../../architecture/decisions/ADR-Platform-036-human-authorized-workload-mutation.md), [workflow decisions D9–D11](PRODUCTIZATION-WORKFLOW.md) |
| Capability and authority contracts | [Engine](../ok-control-plane/spec/engine.md), [policy](../ok-control-plane/spec/policy.md), [store](../ok-control-plane/spec/store.md), [identity](../ok-control-plane/spec/identity.md), [reconciliation](../ok-control-plane/spec/reconciliation.md) |
| API proposal | [OpenAPI](../ok-control-plane/spec/api.openapi.yaml). The deployed lab uses its compatibility MCP and operator surfaces. |
| Verification and regressions | [Step log](PRODUCTIZATION-WORKFLOW.md#step-19-parity-evidence-and-retirement) |

## Shared target coordination in Kind

Both tier ledgers and their audit histories retain independent PVCs. The two
executor Pods share a third RWO PVC on the single Kind node, using its local
filesystem. Readers, witnesses, agents and the console have no access to this
PVC. A claim reserves the target name in durable SQLite before consuming authority
in its own ledger. Readers and witnesses have their own Kubernetes identities.
Before sending the request, the usual policy, lease and local-ledger checks still
apply, and the Kubernetes patch or eviction carries its original preconditions.

Both tiers register their existing open blocks before either can claim. Clearance
becomes visible to the peer on the owning executor's next sweep. Restart imports
any outstanding blocks. A reservation without a committed claim can be removed
under the coordination transaction. An uncertain claim remains blocked after
restart and continues to require signed evidence and operator acknowledgement.
A suspended mandate remains suspended after acknowledgement.

For upgrades, keep periodic reports suspended and stop or revoke current
authority. Quiesce both old executors before starting the coordinated pair.
Keep the private ledgers and the shared PVC together when restoring the lab.
The shared SQLite file relies on local filesystem locking and durability.
A multi-node or production storage design needs its own evidence.

## Conditions for platform adoption

Record an accepted ADR, the named production consumer, the versioned interface it
will depend on and its acceptance tests. The platform package still needs its
deployment, IAM and transport controls, scoped admission and Kubernetes RBAC
evidence in the intended environment. D9 records the deferrals. Keep any protected
lab transcripts, audit files and keys in the existing private runtime/evidence
directories.
