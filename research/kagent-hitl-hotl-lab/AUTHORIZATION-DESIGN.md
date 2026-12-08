# Checkpoint 1 — authorization boundary proposal

**Status: Daniel approved continuation on 2026-11-30, including a prior risk
assessment. Phase 4's two critical examples have been exercised; Daniel approved
Checkpoint 2 and the bounded Phase 5 repair loop on 2026-11-30. Runtime results
and model limitations are in STATUS.md.**
This preserves the checkpoint design rationale. The implemented record formats
are in [AUTHORIZATION-RECORDS.md](AUTHORIZATION-RECORDS.md), measured control
differences in [COMPARISON.md](COMPARISON.md), and production recommendations in
[OPENKUBES-PROPOSAL.md](OPENKUBES-PROPOSAL.md).
Scope: the disposable kind lab only. Arash's 2026-11-23 instruction requires
narrow, revocable standing mandates and independent authorization/evidence for
each mutation. Agreement with Arash on the concrete test-action list remains
outstanding; this note does not assert that agreement or authorize platform use.
Daniel explicitly authorized isolated lab development and testing. The current
[risk classification](RISK-CLASSIFICATION.md) supersedes the earlier assumption
that one resource kind alone determines the control tier.

> **Current-code note (2026-12-08, productization audit).** This page records the
> Checkpoint 1 design. The code has since grown; see [ADR-AUDIT.md](ADR-AUDIT.md)
> L-1…L-5. In short: HITL now has four actions (`set_ingress_backend`,
> `set_deployment_replicas` for any Deployment with 1–10 replicas,
> `set_deployment_image`, `restore_deployment_rollout`); the HITL write Role allows
> `patch` on all `deployments` and `deployments/scale` in `kagent-lab`; the HOTL write
> Role also allows `patch deployments` (pinned-template restore); and the issuer is
> the constant `local-operator` / `local-repair-operator`, not derived from a key ID.
> The successor design is [ADR-Platform-036](../../architecture/decisions/ADR-Platform-036-human-authorized-workload-mutation.md).

## Decision and smallest action set

Use a small **Go MCP executor**, deployed separately for each tier, with separate
ServiceAccounts, caller credentials and persistent authorization stores. Share
validation code, not Kubernetes write identities. Agent runtimes retain no
workload API permissions; the read-only tool identity remains separate.

| Tier | Only executable action | RBAC outer limit in `kagent-lab` |
|---|---|---|
| HOTL repair, Phase 5 | Evict one unhealthy exit-23 Pod of the pinned two-replica `repair-once` Deployment only when live owner, remaining availability and disruption protections permit it. Never fall back to direct deletion. | Read owner/health and `create` Pods/eviction. No workload-controller writes; installed separately after Checkpoint 2. |
| HITL traffic example | Replace only the backend Service name on the first path of `lab-ingress`, between `healthy` and `healthy-alt`. | `get/patch` that named Ingress; read the named Services. |
| HITL availability example | Set only the replica count of `healthy`, between 1 and 2, when no HPA owns it. | `get/patch` only that named Deployment's scale subresource; no template mutation. |

Both executors live outside the namespace they may modify. They expose no
generic apply/patch, shell, arbitrary URL or arbitrary manifest tool. The Ingress
patch, scale patch and repair eviction include UID/resourceVersion preconditions
and independently checked ownership/health.
RBAC cannot express a Pod-name pattern: the executor must enforce it on every call.

Deleting a permanently broken `crashloop` or `imagepull` Pod does not repair its
specification. Phase 5 therefore uses a separate, explicitly transient
`repair-once` fixture: an operator-injected fault in an emptyDir persists across
container restarts but disappears when the Pod is replaced. The current failure
fixtures stay diagnostic. No persistent application data is part of that action.
One use counts one executor API mutation; controller-driven replacement is
observed separately. No generic Deployment patch is introduced.

## Mandates, approvals and storage

Each tier has a single executor process and a private ledger on its own PVC.
For the small lab, the implementation uses one atomically replaced JSON state
file, a process mutex, file/directory fsync and intent-before-submit records,
rather than adding a SQLite driver. It fails closed on persistence errors and
never runs multiple replicas. This is not a distributed transaction service.
No authorization data is writable through the agent's MCP surface or RBAC.
The human CLI reaches a loopback-only administrative listener through an
explicit, context-checked port-forward. It requires an operator credential
unavailable to the agent. Issuer identity comes from that credential's key ID,
not from a model-supplied name. This is local lab authentication, not OIDC/IAM.

Proposed record shape (values below are illustrative, not an issued mandate):

```yaml
schema: ok236.authorization/v1
id: example-mandate
mode: standing                 # one-time uses the same validator and ledger
action: evict_unhealthy_owned_pod
issuer_key_id: operator-daniel
issued_at: <UTC timestamp>
not_before: <UTC timestamp>
expires_at: <UTC timestamp>     # required; standing default: one hour
revoked_at: null
revoked_by_key_id: null
subject: {tier: repair, client_key_id: repair-agent}
scope:
  cluster_uid: <recorded cluster UID>
  namespace: kagent-lab
  verb: create
  api_group: ""
  kind: Pod
  resource: pods/eviction       # Eviction API, never direct Pod deletion
  name_pattern: '^repair-once-[a-z0-9-]+$'
  owner_deployment_uid: <recorded Deployment UID>
limits: {max_uses: 3, min_interval_seconds: 60, only_unhealthy: true}
proposal_digest: null           # mandatory for one-time approval
```

One-time records have `max_uses: 1`, a short expiry (default two minutes), exact
target UID and a digest of the canonical concrete request, including cluster,
namespace, before-state resourceVersion and the exact patch/eviction. Standing
mandates apply only to the repair action; **both critical examples require
a fresh one-time approval**. Humans run `make mandate-grant`/`mandate-revoke`
in Phase 5. The implemented repair schema and limits are documented in
[HOTL-RUNBOOK.md](HOTL-RUNBOOK.md); the YAML above remains a design illustration,
not the serialized wire format. Phase 4 implements `approval-show`/`approval-grant`/`approval-reject`
and `approval-revoke`. These
targets create ledger records, never new agent RoleBindings.

## One independently checked execution path

Every call authenticates the tier-specific client and checks the fixed action
schema, current target/owner, grant scope, issuer, expiry, revocation, rate,
remaining uses, request ID and digest. No cached grant may authorize a write.
Under one serialized execution lock, the executor rechecks authorization just
before submission, durably reserves the use and writes an intent record, then
issues exactly one bounded Kubernetes API mutation. A replay is denied.

Revocation uses the same serialization boundary. Once `mandate-revoke` returns,
the next mutation is denied. An already submitted API call cannot be undone:
revocation waits for bounded in-flight work and reports its result. The stop test
pauses a request **before its final execution check**, records revocation, then
resumes it and proves denial. Multiple replicas are forbidden in this PoC.

A crash or timeout after reservation yields **UNKNOWN**, not a retry or a success;
a one-time approval stays consumed. Kubernetes and the ledger do not share a
transaction. A separate verifier with a read-only identity records actual
before/after state and expected replacement readiness. Evidence includes request
and grant IDs, digest/diff, executing ServiceAccount, timestamps, API result and
that independent read-back. Intent/result records remain on PVC and are exported
outside Git. The ledger is auditable but not tamper-proof or independently signed;
a compromised executor or operator host remains outside this lab's assurance.

## Native UI and permission requests

The agent first prepares a proposal containing exact YAML/diff, scope, ID and
digest. Its execute tool is also listed in native `requireApproval`. **The native
UI button alone cannot create our independently recorded approval.**

For this PoC the human inspects the pending call in kagent, records the matching
decision with the CLI, then selects Approve/Reject in the same native UI. The
CLI rejection invalidates the proposal even if someone bypasses the workflow
gate. This deliberately requires a CLI step; integrating an authenticated,
durable UI decision would be separate work. The displayed action, target and
value are checked against the stored proposal and digest; arbitrary executable
YAML/patches are not accepted. Flat required scalar tool arguments preserve the
schema through the pinned Ollama adapter; the proposal also contains the exact
JSON Patch and before-state for review.

Phase 4 returns structured `PERMISSION_REQUIRED` for a stored exact proposal;
the execute request carries its action, target, namespace, value and digest.
The Phase 6 requirement is explicit verb/resource scope in the permission request,
`ask_user`, one-time versus standing authority and revocation. That permission
loop was unimplemented at Checkpoint 2. The Phase 6 continuation adds
a separate interactive agent sharing the same repair tier, with no additional
Kubernetes authority. The native choice is followed by an independent CLI record
and a fresh operation. See [PERMISSION-RUNBOOK.md](PERMISSION-RUNBOOK.md) and
STATUS.md for measured outcomes and failed model narratives. The agent never
grants authority itself.
Both HITL and the implemented HOTL path use this mechanism; the grant's lifetime and
scope differ. The final Phase 4 rejection drills reached the model without an
unchanged retry. After rejection the agent reads the terminal decision once,
acknowledges the reason and stops. This observed behavior is not a security
assumption; the independent executor still enforces the final authority state.

## Alternatives, prerequisites and checkpoint decision

Admission-based enforcement was considered: Kyverno can independently reject
unsafe object specifications and evaluate admission requests, but a one-use,
revocable approval ledger still needs an authority with concurrency/replay
handling. A ledger consulted from admission adds webhook availability and
cross-service race concerns. The typed executor is smaller for these two actions;
Kyverno remains defense in depth for ServiceAccount changes, Secret references,
host access, privileged containers and image/command changes. Policy tests must
reach admission (e.g. operator server-side dry runs), rather than merely proving
that RBAC denied a request before admission.

Before installing either write identity, verify/limit access from agent pods to
the privileged controller management API, including the internal `kagent` token,
and prove caller authentication and network-policy enforcement. A NetworkPolicy
object is not evidence that the CNI enforces it. The Phase 4 positive/negative
controls measured these paths on 2026-11-30; see [STATUS.md](STATUS.md). A failed
gate blocks setup. Default Pod Security restrictions
do not replace the requested Kyverno tests.

Daniel authorized continuing this local lab and publishing its feature branch on
2026-11-30. Phase 4 covers the two critical examples in the risk matrix and the
native-UI-plus-CLI workflow. Arash alignment is not claimed; production remains
unapproved. Write identities are enabled only after the independently measured
security prerequisites above. Checkpoint 2 stops after the approved/rejected
critical-change drills. Daniel subsequently approved the separate periodic HOTL
loop; this does not authorize broader actions or production use.

References: [OK-236](https://kubernauts.atlassian.net/browse/OK-236),
[0.x HITL tutorial](https://kagent.dev/docs/kagent/0.x/examples/human-in-the-loop/),
[Kyverno validating policy](https://kyverno.io/docs/policy-types/validating-policy/),
[Kubernetes NetworkPolicy](https://kubernetes.io/docs/concepts/services-networking/network-policies/).
The tutorial targets 0.10.x; live 0.9.12 behavior is recorded separately in
STATUS.md. Cilium 1.19.8 and Kyverno 1.20.0 were installed and measured in the lab;
[ADMISSION-RUNBOOK.md](ADMISSION-RUNBOOK.md) records Phase 7's real admission
denials, isolated policy mutation and remaining surface-coverage limits.
