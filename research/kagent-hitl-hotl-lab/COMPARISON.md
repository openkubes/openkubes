# HITL/HOTL comparison and measured boundary

Scope: the isolated OK-236 lab, 2026-11-30. Classification follows the exact
operation and live safety conditions in [RISK-CLASSIFICATION.md](RISK-CLASSIFICATION.md).
The model cannot choose its own control tier.

| Property | HITL: change approved intent | HOTL: restore approved intent |
|---|---|---|
| Concrete examples | Fixed Ingress backend swap; named Deployment scale 1 ↔ 2 | Evict one unhealthy exit-23 replica of the pinned two-replica repair fixture |
| Outer Kubernetes rights | Separate executor: named Ingress patch and named scale subresource | Separate repair executor: namespace `pods/eviction` create; no Pod delete or controller patch |
| Agent runtime | No workload API rights; separate MCP credential | Same restriction; distinct repair MCP credential |
| Human decision | Fresh independent one-time approval of exact proposal/digest, plus native UI workflow gate | Previously recorded bounded mandate, independently rechecked for every concrete mutation |
| UI role | Native Approve/Reject pauses the workflow; button alone cannot authorize | Periodic checks have no interactive gate; separate `ask_user` dialogue can request a future One-time/Standing grant |
| Authority storage | Private HITL PVC ledger, issuer `local-operator` | Separate repair PVC ledger, issuer `local-repair-operator` |
| Lifetime and consumption | Approval ≤120 seconds, one use; proposal ≤10 minutes | Mandate ≤1 hour, ≤3 uses, ≥60 seconds between submissions; operation ≤3 minutes |
| Single-use repair variant | Critical-change approval remains a separate mechanism | Same repair mandate schema with `max_uses: 1`; demonstrated with 120-second TTL |
| Target binding | Cluster, client, exact action/value, live UID/version/spec, exact patch/digest | Cluster/client/action, namespace/name pattern, Deployment UID/spec/template and PDB pins; concrete Pod UID/fresh version |
| Stop/revocation | Reject/revoke invalidates authority; rejected proposal is terminal | Durable revoke before CronJob suspension; next execution check denies even if scheduling is bypassed |
| API acknowledgement | `APPLIED_NOT_VERIFIED`; independent observer/exported evidence required | `APPLIED_UNVERIFIED` until separate read-only verifier observes replacement, then `VERIFIED` |
| Replay/unknown | Consumed approval cannot replay; uncertain submission stays consumed/UNKNOWN | Reserved use is not restored; unknown/unverified outcome blocks later mutations |
| Measured success | Two native approved cases and two native rejected cases; independent API-state checks | Native and genuine periodic repairs; single-use exhaustion; revocation; direct scope/auth/replay/expiry controls |
| Main limitation | Free model prose sometimes misstates authority/result | Free model prose and instruction following remain unreliable; fixture restoration is not general repair safety |

Read-only diagnosis needs no mutation grant, but only explicitly allowed
resources/fields are available. Secret reads, arbitrary exec, privileged changes,
persistent-data deletion and cluster-wide operations remain denied to the agent.
There is no Ingress controller, so traffic delivery is **NOT PROVEN**. Pod
replacement discards a disposable emptyDir marker; it cannot undo an old Pod UID
or recover application data. Continuous application availability is **NOT PROVEN**.

## Execution and evidence flow

```mermaid
flowchart LR
    Human[Operator] -->|private authenticated CLI| Authority[Per-tier durable authority ledger]
    UI[Native kagent UI] --> Agent[Untrusted model and agent]
    Tick[Fixed periodic A2A trigger] --> Agent
    Agent -->|typed proposal and request| Executor[Separate per-tier executor]
    Authority -->|fresh validation for each mutation| Executor
    Executor -->|narrow RBAC and exact preconditions| API[Kubernetes API]
    API --> Admission[Namespace admission policy]
    Observer[Separate read-only verifier] -->|observe actual state| API
    Executor --> Evidence[Private intent and result evidence]
    Observer --> Evidence
```

The diagram shows logical enforcement: admission is part of Kubernetes request
processing, not a second write authority. RBAC, admission and network isolation
do not themselves create a human approval. The operator host, executors,
verifiers, kagent controller and admission infrastructure remain trusted.

Use [STATUS.md](STATUS.md) for PASS/FAIL/NOT PROVEN evidence and source/image
distinctions; [AUTHORIZATION-RECORDS.md](AUTHORIZATION-RECORDS.md) for record shapes;
the [HITL](HITL-RUNBOOK.md), [HOTL](HOTL-RUNBOOK.md),
[permission](PERMISSION-RUNBOOK.md) and [admission](ADMISSION-RUNBOOK.md) runbooks
for reproducible commands. This lab creates no production standing exception.
