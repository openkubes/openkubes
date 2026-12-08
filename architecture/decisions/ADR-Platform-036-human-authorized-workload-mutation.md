# ADR-Platform-036: Human-Authorized Workload Mutation (HITL/HOTL Control Plane)

**Status:** Proposed — draft for human review (OK-236 productization, Checkpoint 1).
Written by Claude from the OK-236 lab evidence; not reviewed. The number is
provisional: the local `origin/main` ref ends at ADR-035 and must be rechecked
before merge.
**Date:** 2026-12-08
**Proposed deciders:** Arash Kaffamanesh (final) · Daniel Gawenda (implementation)
**Extends:** ADR-Platform-015 (resolves its "a use case requires write access"
revisit trigger), ADR-Platform-021 (this is the separate ADR it requires for
`execute_approved_remediation`)
**Applies:** ADR-Platform-030 (Contract Executor role), ADR-Platform-034 (outcome
and recovery semantics), ADR-Platform-035 (agent boundary, invariants INV-035-1…8)
**Related:** ADR-Platform-001, ADR-Platform-011, OK-236

---

## Context

ADR-015 keeps agents read-only and requires a separate ADR before any write path.
ADR-021 declares `execute_approved_remediation` out of scope pending "a separate ADR
… with human approval, RBAC, audit trail, policy enforcement, rollback, blast-radius
limits, and four-eyes principle for PROD". ADR-030, ADR-034 and ADR-035 define how
authorized transitions, Contract Executors and untrusted agent input work for
**cluster lifecycle**. They do not cover **day-2 changes to running workloads**
(scaling, image changes, rollout restore, evicting a failing Pod, traffic switches),
which is where operators actually spend incident time.

The OK-236 lab (`research/kagent-hitl-hotl-lab/`) measured such a path on a
disposable kind cluster. A typed executor executed changes only against independently
recorded human approvals (HITL) or revocable standing mandates (HOTL), and a separate
read-only identity observed the result. Its evidence and its gaps are recorded in
`research/kagent-hitl-hotl-lab/STATUS.md` and `ADR-AUDIT.md`. The most important gaps:
an `UNKNOWN` HITL outcome blocked nothing, verification was unsigned and recorded by
the writer, operator identity was a shared key, and authority logic was split across
two engines with hard-coded fixtures.

ADR-035 §3 explicitly excludes "scoped standing approvals [and] pre-authorized
transition classes" and requires a separate ADR with threat model, operation scope,
authorization model and acceptance evidence. HOTL is exactly that. This ADR is that
separate decision, limited to workload day-2 operations.

## Scope

In scope: mutations of existing namespaced workload objects in a registered cluster,
through the typed actions in §5, and opening (never merging) pull requests against
the declared source of GitOps-owned workloads.

Out of scope, denied by default: cluster lifecycle (ADR-030/034/035); creating or
deleting Namespaces, PVCs/PVs, Nodes, CRDs, admission policies; RBAC, ServiceAccount
and Secret changes; privileged or host-level settings; any generic patch, apply,
shell or exec surface.

## Decision

### 1. Roles

The roles of ADR-035 §1 apply unchanged; this ADR names their workload-mutation
components.

| ADR-035 role | Component here | Identity and boundary |
|---|---|---|
| User / AI Agent | Operator console, kagent agents, deterministic detectors (§3.3) | Untrusted proposers. Agents hold **no** Kubernetes write identity and no authorizing API. |
| Candidate Proposal service | Proposal API of the control plane | Authenticates the caller; records server-attested provenance (`proposer.kind`, `proposer.principal`). |
| Trusted Canonicalizer / Planner | Typed action plugin (§5) | Deterministic Go; builds the canonical request, the human review artifact and their digests from live state. |
| Human Approver | Console decision, authenticated by OIDC (§11) | Durable decision record bound per INV-035-5. |
| Policy Authority | Authorization engine | Evaluates the capability policy (§4) and decisions; issues one-time authorizations or activates standing mandates. |
| Contract Executor | Executor (policy enforcement point) | Sole holder of the per-profile write ServiceAccount; claim-before-submit (§6). |
| Witness | Verifier | Separate read-only identity and signing key; signs observations (§7). |
| Durable Evidence Store | Transactional ledger + signed audit export (§10) | Append-only, hash-chained event log. |
| (ADR-021 provider) | Diagnostics collector | Separate read-only process and identity; never co-located with the executor. |

The agent-facing MCP surface is a separate adapter process that maps only the
Candidate Proposal and read-only diagnostics contracts. It is not derived by removing
methods from the executor or authority API (ADR-035 §5).

### 2. Authority

Authority to mutate exists only as:

1. a **one-time authorization**, created by the Policy Authority when the required
   human decisions on one exact proposal are recorded; or
2. an active **standing mandate**, issued by humans for one HOTL-eligible action on
   one pinned target (§3.2).

Model output, chat text, tool descriptions, kagent `requireApproval`, a UI click
without an authenticated decision record, admission success and RBAC permissions are
not authority. RBAC and admission remain outer bounds (defense in depth) only.

### 3. Grant modes

#### 3.1 One-time (HITL)

- Binds the proposal digest, the canonicalizer version, the review-renderer version
  and the review-artifact digest (INV-035-5).
- Single use; TTL from policy, hard cap 10 minutes, default 120 seconds.
- `approvals_required` from policy. **Production tiers require two distinct human
  principals** (ADR-021 four-eyes). A human proposer cannot approve their own
  proposal. Rejection by any approver is final.
- Execution is triggered by the control plane once the authorization exists. Agents
  never call an execute operation and never copy digests (INV-036-6).

#### 3.2 Standing mandate (HOTL)

- Only for plugins that declare HOTL capability **and** a policy rule with tier
  `HOTL_ELIGIBLE` (§4). In v1: `evict_unhealthy_pod`, and `restore_rollout`
  restricted to the template pinned in the mandate.
- Binds action, target UID and pinned baseline digests (desired spec, Pod template,
  PodDisruptionBudget). Hard caps: TTL ≤ 1 hour, ≤ 10 uses, minimum interval ≥ 60
  seconds. Policy may only tighten them.
- Issuance needs the same `approvals_required` as one-time decisions in that tier.
- Revocation and "stop all automation" take effect before the next authority check.
  An API call already submitted cannot be undone; the operation still reaches a
  recorded outcome.
- Any `UNKNOWN` or `UNVERIFIED` outcome under a mandate **suspends** that mandate.
  Resuming requires a new mandate after reconciliation (§9).

#### 3.3 Mandate-covered transitions are not agent-originated

Only the plugin's deterministic detector, run by the control plane against live
state, may originate a transition under a standing mandate. Agent proposals are
always one-time HITL. ADR-035 §3 (strict human approval of agent-originated changes)
therefore remains intact; this ADR authorizes pre-approved transition classes only
for deterministic, non-agent origination. Allowing agents to originate
mandate-covered transitions requires a new ADR.

### 4. Capability policy (policy-as-code)

A versioned declarative `CapabilityPolicy` (YAML; a CRD later with the same schema)
defines per cluster: environment, allowed namespaces, workload selectors, the rule
for each action (target scope, parameter bounds, tier), approval counts, standing-mandate
limits, image registry allow-lists and declared GitOps ownership.

- **Default deny.** No matching rule means `DENIED`.
- **Tiers:** `READ_ONLY`, `HOTL_ELIGIBLE`, `HITL_REQUIRED`, `DENIED`. A plugin
  declares the lowest tier it may ever run at. Policy cannot go below that floor;
  loading such a policy fails.
- **Unknown raises.** When a plugin cannot prove a live safety predicate, the
  effective tier rises to `HITL_REQUIRED` or the request is refused; it never falls.
- The policy digest is part of the proposal digest. A policy change invalidates
  pending proposals and active mandates whose rule changed.
- **GitOps ownership is declared**, not guessed. Label/annotation detection remains
  only as a deny-side safety net. Direct mutation of a GitOps-owned target is refused;
  `propose_git_pr` applies instead.
- Executor RBAC is generated from the policy and is never wider than the union of
  its rules.

### 5. Typed actions (v1)

| Action | Lowest tier | Mutation |
|---|---|---|
| `scale_deployment` | HITL_REQUIRED | `spec.replicas` within policy bounds; refused if an HPA targets the Deployment |
| `set_deployment_image` | HITL_REQUIRED | one container's `image`; registry allow-list, optional digest pinning |
| `restore_rollout` | HITL_REQUIRED; HOTL_ELIGIBLE only to the mandate-pinned template | `spec.template` from an owned ReplicaSet revision |
| `evict_unhealthy_pod` | HOTL_ELIGIBLE | Eviction API with UID/resourceVersion preconditions; never direct delete |
| `set_ingress_backend` | HITL_REQUIRED | one rule/path backend service name from a policy enum |
| `propose_git_pr` | HITL_REQUIRED | creates a candidate branch and PR in the declared repository; never merges, approves or pushes to protected refs |

Every action has a typed parameter schema, a live-state planner, an exact request
builder, an expected post-state predicate for the witness and a classifier for API
errors. Lab tool names remain wire-compatible aliases until the lab is retired.

### 6. Execution sequence

For one authorized operation the executor performs, in this order:

1. load the authorization and the proposal; check digests, status, expiry,
   revocation, use count and rate limit;
2. refuse if the target has an open block (§8);
3. re-read live state through the plugin; compare it with the proposal's pinned
   before-state (UID, resourceVersion, generation, spec/template/PDB digests);
4. re-check expiry after the read;
5. **durably claim** the authorization (use consumed, intent recorded, block created)
   in one store transaction;
6. re-check expiry after the claim; if expired, record `NOT_SUBMITTED` (authority
   stays consumed);
7. submit exactly one API request carrying server-enforced preconditions (JSON Patch
   `test` on UID and resourceVersion, or Eviction preconditions). Where the object
   supports it, the same atomic patch sets the annotation
   `ops.openkubes.io/transition-id` so the result can later be proven (ADR-034 §8);
8. classify the result (§7) and record it in one transaction;
9. request a witness attestation asynchronously; the executor never writes
   `VERIFIED` on its own observation.

There is never an automatic retry of a claimed operation.

### 7. Outcomes

| Status | Meaning | ADR-034 analogue |
|---|---|---|
| `NOT_SUBMITTED` | claimed, expired or cancelled before submission; no API call | — |
| `REFUSED` | definitive 4xx, including failed preconditions; nothing applied | `PRECONDITION_FAILED` |
| `UNKNOWN` | transport error, timeout, 5xx, or crash after claim | `INDETERMINATE` |
| `APPLIED_UNVERIFIED` | API acknowledged; effect not yet witnessed | `ACCEPTED` (not convergence) |
| `VERIFIED` | a signed witness attestation satisfies the plugin's expected post-state | convergence observed |
| `UNVERIFIED` | witness deadline passed without satisfying the expectation | — |
| `RECONCILED` | a human closed an `UNKNOWN`/`UNVERIFIED` outcome with evidence (§9) | recovery decision |

### 8. Fail-closed behavior

- Every claim opens a **block on the target object** in the claim transaction, so
  `UNKNOWN`, `APPLIED_UNVERIFIED` and `UNVERIFIED` always leave it open. A block
  denies every further mutation of that target in both modes. `REFUSED` and
  `NOT_SUBMITTED` clear it in the same transaction, because the API server answered
  or no request was sent. `VERIFIED` clears it after `APPLIED_UNVERIFIED`. Blocks
  from `UNKNOWN` or `UNVERIFIED` clear only through reconciliation.
- Store or persistence errors put the engine into a refuse-all-writes state that is
  visible on readiness. Capacity is not a failure mode: retention (§10) bounds size.
- A restart turns every claimed operation without a recorded result into `UNKNOWN`.

### 9. Reconciliation of `UNKNOWN` and `UNVERIFIED`

A principal with the reconciler role requests a fresh witness attestation. The engine
shows the before-state, the intended post-state and the attested actual state side
by side, and suggests a classification following ADR-034 §12:

- `MATCHES_INTENDED`: the transition annotation or expected post-state is present;
- `MATCHES_BEFORE`: the predecessor is current and the transition is absent;
- `DIVERGED`: a different state is current;
- `TARGET_GONE`: the target no longer exists.

The human acknowledges one classification, bound to the attestation ID and digest.
The attestation must be newer than the operation and fresher than a policy limit.
The acknowledgement closes the operation as `RECONCILED` and clears the block. It
never re-executes, never restores consumed authority and never resumes a suspended
mandate. In production tiers it needs two distinct reconcilers.

### 10. Store, audit and retention

- A transactional store: SQLite for single-node and lab use, PostgreSQL for HA. A
  single active executor per execution profile, enforced by a store lease.
- Events are append-only and hash-chained. Audit export is JSONL with a detached
  signature, consumable as OpenTelemetry logs.
- ADR-021 data separation applies: invocation audit and decisions are central; raw
  logs and payloads stay at their sources; evidence carries references and digests.
- Terminal records are archived after a configurable period. Records that hold an
  open block, an unreconciled outcome or an active mandate are never archived.

### 11. Identity and transport

- **Humans:** OIDC. The principal is `(issuer, subject)`; email and name are display
  data. Roles (viewer, approver, mandate issuer, reconciler, policy admin) map from
  groups. The control plane validates the user's token itself; the console backend
  cannot mint decisions.
- **Services:** separate identities for the console backend, executor, witness,
  diagnostics and the agent adapter. Transport between them is mutually
  authenticated TLS. Agent credentials can only create proposals and read their own
  proposals (INV-035-2).
- **Development mode:** a local-key mode exists only behind an explicit dev flag,
  binds to loopback only, and is recorded as `auth_method: dev` in every decision.

### 12. Role of LLMs

LLMs produce diagnoses (ADR-021) and remediation intents in the shape of ADR-021's
non-executing `propose_remediation`. An intent is untrusted candidate input: the
plugin canonicalizes it from live state, and anything it cannot canonicalize is
rejected. Prompts carry no authorization state machine, agents never copy digests,
and the agent's final prose is never shown as authoritative status; status is
rendered from ledger and witness records.

## Normative invariants

- **INV-036-1 Authority source.** Only §2 authority permits a mutation.
- **INV-036-2 Writer/witness separation.** `VERIFIED` requires an attestation signed
  by a witness key the executor cannot use.
- **INV-036-3 Precondition lock.** Every submission carries server-enforced UID and
  resourceVersion preconditions matching the claimed proposal.
- **INV-036-4 Claim before submit.** The use is durably consumed before the first
  possible mutation, and expiry is re-checked after the claim.
- **INV-036-5 No automatic retry.** A claimed operation is never re-submitted.
- **INV-036-6 Agent isolation.** Agents can neither execute, approve, issue mandates
  nor originate mandate-covered transitions.
- **INV-036-7 Fail-closed blocks.** An open block denies all mutations of its target
  until cleared as in §8/§9.
- **INV-036-8 Default deny and tier floor.** No rule means denied, and policy cannot
  lower a plugin's tier floor.
- **INV-036-9 Four-eyes in production.** Production tiers require two distinct human
  principals for one-time approvals, mandate issuance and reconciliation.

## Accepted risks

**AR-1 (prompt injection), re-assessed.** Injected content can now shape proposals.
Containment: proposals are canonicalized from live state by deterministic plugins;
only typed actions within policy exist; humans review the rendered semantic
transition (INV-035-5); agents cannot originate HOTL transitions. Residual: a human
can be deceived into approving a harmful but in-policy change. Four-eyes in
production and narrow policies bound this.

**AR-3 (new): standing mandates act without a human per transition.** Bounded by
HOTL-eligible plugins only, pinned baselines, use/rate/TTL caps, disruption budgets,
block-on-uncertainty, and instant revocation. Residual: up to `max_uses`
availability-affecting actions within the mandate window.

## Alternatives considered

| Alternative | Why rejected |
|---|---|
| kagent `requireApproval` as the approval | Workflow hint in the agent runtime; not durable, not bound to a digest, not independent of the model path |
| Approval ledger consulted from an admission webhook | Adds webhook availability and cross-service races; one-use consumption still needs an authority with replay handling. Kept as defense in depth (Kyverno). |
| All changes only through GitOps PRs | Correct for GitOps-owned workloads (`propose_git_pr`); too slow for incident repair of non-GitOps workloads, and the PR merge itself lacks transition correlation (ADR-035 §4) |
| Proposals and decisions as CRDs in etcd | Cluster admins and controllers could write them; etcd is not an audit store. The policy may later become a CRD. |
| General policy engine (OPA/Rego, CEL) | More expressive but harder to review and to prove tier floors. Possible future profile behind the same schema. |
| Separate HITL and HOTL engines (lab state) | Duplicated authority logic diverged (`UNKNOWN` handling, error classification) |

## Consequences

Positive: one authority model with measurable invariants; HITL and HOTL share the
ledger, blocks and reconciliation; human identity and four-eyes become auditable;
lab fixtures become policy values.

Costs: a database, OIDC and mTLS become prerequisites; production throughput depends
on two approvers; plugins must be written and proven one at a time.

## Acceptance criteria

This ADR may leave `Proposed` only with reviewed evidence of:

1. mutation tests that fail for the exact reason when each INV-036 guard is removed;
2. negative cases: missing, expired, revoked, consumed, replayed and mismatched
   authority; out-of-policy targets and parameters; agent credentials addressing
   executor, decision and mandate endpoints;
3. crash between claim and result yields `UNKNOWN`, a block, and no retry; and
   reconciliation closes it only with a fresh signed attestation and an authorized
   human;
4. a forged or replayed witness attestation does not produce `VERIFIED`;
5. a live run (kind or envtest plus kind) of HITL and HOTL with the witness under a
   separate identity, and measured executor RBAC no wider than the generated Role;
6. four-eyes enforcement in a production-tier policy.

## Re-evaluation triggers

- Agents are proposed to originate mandate-covered transitions.
- A new plugin is proposed as `HOTL_ELIGIBLE`.
- Standing-mandate caps above 1 hour or 10 uses are requested.
- Mutations beyond §Scope (for example cluster-scoped objects) are requested.
