# ADR-Platform-051: Initial Deployment Profile — Shared HA Management for Multi-Cluster BYOH (Same Plane as Strategic Profile)

**Status:** Proposed. Independent review recorded. Architectural approval by Arash remains pending. · **Date:** 2026-12-01 · **Context updated:** 2026-12-02
**Finalization:** WP9 development integration completed in [OKLab PR #2](https://github.com/openkubes/ok-lab/pull/2). OKLab main is `8ba96bd39fa3b3817ca5166ffc71976873bb5b11` with approved tree `daf4babd42679631a0f399e3f7b0a60958544446`. The strict aggregate recorded 32/33 passing steps, exit 1 and zero skips. The four stale host-reuse assertions, aggregate gate, real mixed-pin upgrade and closure, interrupted reset and host reauthorization, and residual vulnerability review remain open in [OKLab issue #3](https://github.com/openkubes/ok-lab/issues/3) and carry forward into combined GA qualification. Finalize only after reconciliation of WP9.17 discovery and explicit architectural approval. Production placement and final GA signing remain gated.
**Governed by:** **ADR-Platform-000** (Security First; Lifecycle-Durable Security + Monotonic Security Authority), **ADR-Platform-047** (No-Replacement protection + in-place upgrade grants — INV-NR-1…9 / INV-047-1…11), **ADR-Platform-048** (lifecycle strategies; bare-metal `InPlaceOnly`), **ADR-Platform-049** (BYOH in-place upgrade lifecycle).
**Relates to:** ADR-Platform-034/035 (authorized transitions; WYSIWYS; operations ≠ authority; secure execution gateway; MCP non-authoritative), ADR-Platform-033 (OKP placement/autonomy), ADR-Platform-050 (virtual-cluster models).
**Guard-preservation clause:** Preserving the existing Lifecycle Guard means **preserving its security guarantees and authorization model** — ADR-047/049 INV-NR-1…9 / INV-047-1…11 hold **un-weakened**. **Targeted implementation changes to the guard for multi-cluster support are permitted** (e.g. per-namespace registration wiring, `namespaceSelector` handling), provided they neither weaken those guarantees nor alter the authorization model, and are **not** a stateless redesign.
**Design basis:** Independent architecture review and source discovery against the pinned OKLab and provider baselines.
**Evidence legend:** [NATIVE] native CAPI/BYOH capability; [PROVEN] verified in our source reviews; [TO-BUILD] to implement; [ADR-047/049] already-decided policy.

---

## Context

The initial qualification target is one operator organization running **30 independent BYOH workload clusters**. Two deployment profiles were independently evaluated:

- **Shared Management (SM)** — one central HA CAPI management cluster reconciling 30 workload clusters as **namespaced `Cluster` objects**; lifecycle authority central. [NATIVE]
- **Same Plane / Federated (SP)** — 30 autonomous **self-hosted** clusters, centrally *operated* (not centrally *managed*) through the OpenKubes Universal Console, reached by `clusterctl move`. SP's foundational operations (BYOH `clusterctl move` — upstream weak, #853/#855; agent credential transition; external recovery of a self-manager; Console federation) are **unbuilt and unqualified**.

The two reviews concluded, and this ADR records, that **SM is the initial GA profile and SP the strategic autonomous profile**. Native CAPI multi-cluster is namespace-scoped; the single-cluster limitations observed (reset reach, operator-workspace locks, registration scoping, hardcoded literals) live in the **OpenKubes lifecycle tooling**, not in the provider contracts — so GA is predominantly *scoping + qualification*, not new architecture. The existing Lifecycle Guard's security guarantees and authorization model (ADR-047/049) are **preserved**.

---

## Decision

**D0 — Initial GA deployment profile = one shared HA management cluster managing multiple independent namespaced BYOH workload clusters.** Same Plane / Federated is the **strategic autonomous profile**: made design-compatible now, qualified and adopted per-cluster in a **separate milestone**, never an initial-GA prerequisite.

**D1 — Reuse native CAPI/BYOH multi-cluster mechanisms wherever possible [NATIVE].** Namespace-scoped reconciliation, RBAC, Secrets, `clusterctl move -n`, `ByoHost` pool + claim + `MachineRef`, cross-namespace ClusterClass `classRef`, a single in-place RuntimeSDK extension serving all clusters, `ReconcilerRateLimiting` + controller concurrency. **No new orchestration layer, controller, or CRD** for multi-cluster.

**D2 — Namespace is the cluster isolation unit** (one workload cluster per namespace), across provisioning and lifecycle.

**D3 — Preserve the existing Lifecycle Guard's security guarantees and authorization model (ADR-047/049).** Grant-verifying, registry + live-Cluster-UID bound, namespace-scoped `ValidatingWebhookConfiguration` (INV-047-9). Multi-cluster support is achieved by **per-namespace protection registration** via the existing `ResolveRegisteredScope`, routed by a **mutation-protected `namespaceSelector` label** (routing hint only; authority stays the trusted registry + live Cluster UID). **Targeted implementation changes to the guard for multi-cluster support are permitted** (registration wiring, `namespaceSelector` handling) **provided they neither weaken the guarantees nor alter the authorization model**; a **stateless guard redesign remains out of scope** (ADR-049).

**D4 — Namespace/cohort-scoped lifecycle, with explicitly-authorized shared-registry changes that preserve siblings.** Reset and in-place upgrade operate on the target namespace's objects, its registry registration, and its UID-verified host cohort (reusing PR #2 out-of-cohort + UID checks). **Explicitly-authorized, entry-level changes to shared Guard infrastructure are permitted** — e.g. adding or removing *this* namespace's protection registration in the shared registry — **provided every sibling registration and its protection remain intact and verified** (no sibling deregistered, downgraded, or left fail-open). Unauthorized or sibling-affecting changes are denied; wholesale removal of shared cluster-scoped infrastructure (the `ValidatingWebhookConfiguration` itself) remains a **separate "management-plane decommission" authorization**. A per-cluster operation never weakens a sibling.

**D5 — Management-wide lifecycle serialization: scope, required guarantees, mechanism left open.**
**Scope:** serialization governs **authorized mutating operator lifecycle operations** (provision, scale, in-place upgrade, protect/reset, decommission) **and their associated effects**. It does **not** serialize or gate **normal continuous CAPI reconciliation across workload clusters**, which runs unimpeded; steady-state reconciliation is not an operator lifecycle operation and is out of the serialization's scope.
Serialize those operations via a management-cluster-native coordination primitive (a `Lease`-class object) that must provide the following **guarantees** — the enforcement mechanism is deliberately **not** prescribed here and **must not be assumed to require a new global admission layer** (see Open Questions):
- **Mutual exclusion** — at most one authorized mutating lifecycle operation holds the management-wide serialization token at a time.
- **Fencing across the operation's effect channels** — the token is **monotonic**; a superseded holder cannot effect further authoritative change. Fencing must hold across the asynchronous channels by which a serialized operation's effects land: **operation-triggered CAPI reconciliation**, **direct API mutations** (operator/CLI/Executor), and **remote host operations** (the BYOH agent acting on hosts). A fenced predecessor's in-flight operation-effect must not land as an authoritative mutation under a stale token.
- **Safe recovery — no expiry-takeover** — **lease expiry alone never authorizes takeover**; a successor proceeds only after **positive proof the predecessor is quiesced across those effect channels** (no in-flight operation-driven API mutation, no active operation-triggered reconcile, no running remote host operation), else the state is `INDETERMINATE` and the successor waits or fails closed (ADR-034 claim semantics; ADR-000 Monotonic Security Authority).
- **Liveness** — a genuinely-dead holder is recoverable in bounded time once quiescence is proven.
Centralize **only the minimum state required for shared coordination and exclusivity**. Native Kubernetes objects can hold the serialization token and minimal unresolved-operation reference, protection registrations, and atomic reservations for authoritative physical asset identity and workload API endpoint ownership. A reservation binds its owner to a verified namespace UID and the corresponding enrollment or Cluster identity when available. Create, transfer and release reservations through authorized, fenced operations. Keep credentials, detailed checkpoints and evidence outside the shared reservation records. Introduce **no shared HTTP state service**. The exact native object layout and enforcement points remain subject to the WP9.17 proofs. Serialized lifecycle is **sufficient for GA**; concurrency is deferred.

**D6 — Management HA improves availability, not blast radius; mitigate blast radius by defense-in-depth.** Multi-CP + etcd quorum + backup/restore is a GA gate for **availability only**. Blast radius is reduced by a **set** of controls, not sharding alone: **least privilege** (narrowly-scoped per-cluster/namespace RBAC; no broad standing admin; scoped controller ServiceAccounts), **credential isolation** (per-cluster/per-namespace credentials and host/bootstrap secrets; no shared admin kubeconfig spanning clusters), **network segmentation** (segmented management↔host and inter-namespace paths; default-deny), and — **optionally** — **management-cluster sharding**. **Distinguish the scopes:** least privilege, credential isolation and network segmentation bound the radius of **partial compromises** (a compromised controller, agent, namespace, or credential); only **sharding** bounds the radius of a **full management-plane (control-plane/etcd) compromise**, which otherwise reaches every cluster that plane manages. The proposed GA profile leaves a full-management-plane compromise residual. This proposal requires review by the deploying organization before acceptance of the residual risk. Sharding remains an **optional** deployment choice.

**D7 — Keep centralized operations separate from centralized lifecycle authority; preserve a future secure execution gateway.** The OpenKubes Universal Console is a centralized **operations** plane (observe, propose, aggregate evidence) and holds **no standing privileged lifecycle-mutation authority**. This does **not** foreclose central execution: the design **preserves a path for future, explicitly-authorized execution through a secure execution gateway** — a mutating Executor/Authority surface with its **own identity, authorization and network boundaries**, per-transition authorization and human approval (ADR-034/035), **separate from** the operations/observability/MCP surface (ADR-035 §5: the mutating surface must not be formed by subtracting methods from, or sharing identity with, the agent-facing surface). Compromise of the operations plane is not compromise of lifecycle authority; any future central execution is gated **transition-by-transition** through the gateway, never a standing privilege.

**D8 — Preserve design compatibility with secure pivot and agent credential transition.** Keep all per-cluster lifecycle state **namespaced and movable**; keep guard/policy **reconstructable target-side**; keep a **credential-transition seam** in the UID-bound placement contract that honors Monotonic Security Authority (no silent resurrection of the predecessor plane's authority). **Full pivot qualification is a separate milestone, not a GA prerequisite** — GA requires only design-compatibility.

**D9 — Same Plane recovery assumes an external, not necessarily permanent, recovery authority.** The design must leave room for an **on-demand / ephemeral external bootstrap authority** to reset or rebuild a self-managed cluster; a standing centralized recovery service is **not** required and is **not** built for GA.

**D10 — Preserve existing qualification evidence and artifact identities; keep evidence local where appropriate.** Changes are **additive**: reuse the reproducibility/evidence standard, existing grant/operation identities, input digests, and already-passed WP suites. **Keep operator checkpoints and per-operation evidence local where appropriate**, centralizing only the minimum coordination, protection and reservation records named in D5. Avoid re-identifying already-qualified artifacts.

---

## Normative invariants (INV-051)

- **INV-051-1** One workload cluster per namespace; the namespace is the isolation boundary.
- **INV-051-2** The ADR-047/049 Lifecycle Guard's **security guarantees and authorization model are preserved un-weakened**; targeted multi-cluster implementation changes are permitted (per-namespace registration, `namespaceSelector` handling); **no stateless redesign**.
- **INV-051-3** Per-cluster lifecycle never weakens a sibling: shared-registry changes are permitted only under explicit authorization and only while every sibling registration and its protection remain intact and verified.
- **INV-051-4** Serialization applies to **authorized mutating operator lifecycle operations and their effects, not steady-state CAPI reconciliation**. Takeover requires fencing **plus** positive predecessor-quiescence proof across the operation's reconcile / API / remote-host effect channels; **lease expiry alone never authorizes takeover**.
- **INV-051-5** The operations plane holds no standing privileged mutation authority; any future central execution is per-transition-authorized through a secure execution gateway with separate identity/authz/network boundaries (ADR-034/035).
- **INV-051-6** HA is availability, not blast-radius reduction. Blast radius is mitigated by least privilege + credential isolation + network segmentation (partial compromise); only sharding (optional) bounds a full management-plane compromise.
- **INV-051-7** The same physical host is enrolled/claimed in at most one workload namespace at a time; duplicate cross-namespace enrollment is denied.
- **INV-051-8** GA preserves pivot/credential-transition **design-compatibility**; it does not require qualified pivot.
- **INV-051-9** Change is additive: existing qualification evidence and artifact identities preserved; coordination state minimal; **no shared HTTP state service**.

---

## Security trade-offs

- **Concentrated blast radius, mitigated in depth and subject to customer risk review.** One management cluster is a reconciliation-authority (and potential credential) concentrator. Partial-compromise radius is bounded by least privilege, credential isolation and network segmentation (D6); only a **full control-plane/etcd compromise** reaches all clusters, bounded solely by optional sharding. HA addresses availability, not this residual. The propose-only Console (D7) keeps operations-plane compromise out of the authority path.
- **Monotonic authority on takeover (D5).** Fencing + cross-channel quiescence proof prevents a stale serialization holder from mutating after takeover — the posture ADR-047/049 already applies to upgrade grants (no auto-retry on ambiguous state; positive proof required). Accounting for the asynchronous reconcile and remote-host **effects a serialized operation triggers** closes the TOCTOU gap a bare lease would leave, without gating ordinary steady-state reconciliation.
- **Guard guarantees preserved (D3, guard-preservation clause).** Retains per-transition / UID / old-state / digest binding (INV-047-2/3/10) and the replacement-fallback backstop on no-spare bare metal (ADR-047 §7); multi-cluster implementation changes stay within the authorization model.
- **Operations/authority separation + future gateway (D7).** Prevents the Console becoming a single lifecycle-compromise point, while keeping a safe, per-transition-authorized central-execution path open (ADR-034/035).
- **Cross-namespace host uniqueness (INV-051-7).** Prevents a physical host being double-claimed by two clusters — a bare-metal-specific hazard with no cloud analog.
- **Lifecycle-Durable Security (ADR-000).** Protection, isolation and fencing hold through provision, upgrade, reset and recovery across all namespaces — qualified at two real clusters before scale.

---

## Mandatory GA gates

- **G1 — Namespace isolation proven.** Cross-namespace Secret-denial negative test across ≥2 namespaces (reuse the PR #2 SubjectAccessReview audit): a subject in ns A cannot get/list/watch ns B Secrets.
- **G2 — Guard guarantees preserved + multi-cluster-registered.** Per-namespace registration via `ResolveRegisteredScope`; mutation-protected `namespaceSelector` (INV-047-9); ≥2 clusters independently protected; reset of A leaves B protected; shared webhook untouched; any shared-registry change proven to preserve siblings (D4/INV-051-3); implementation changes shown not to weaken the authorization model.
- **G3 — Namespace/cohort-scoped reset.** Never weakens siblings or foreign clusters; out-of-cohort + UID checks preserved (PR #2).
- **G4 — Serialization with fencing + safe recovery.** Two-operator contention test over authorized mutating operations: expiry-alone-no-takeover proven; successor fences predecessor (token bump + cross-channel quiescence proof) before proceeding; a superseded-token mutation via **each** operation-effect channel (operation-triggered CAPI reconcile / API / remote-host) is shown not to land; steady-state reconciliation shown unaffected.
- **G5 — Management HA + DR.** Multi-CP / etcd quorum + a management-cluster backup/restore drill (expanded under G8).
- **G6 — Host-placement cross-cluster safety + no duplicate enrollment.** A host enrolled/placed in ns A is unclaimable by cluster B; **the same physical host cannot be enrolled or claimed in more than one workload namespace at a time** (duplicate-enrollment attempt detected and denied, INV-051-7); API endpoints cannot collide. Reuse PR #2 / ok-baremetal-byoh PR #54 UID-bound placement enforcement.
- **G7 — Pivot design-compatibility check (design-level, not qualification).** No un-reconstructable cluster-scoped singletons; credential-transition seam present in the placement contract.
- **G8 — Two-real-then-thirty qualification.** **(a)** Independent **full-lifecycle** qualification of **two real workload clusters** — provision, scale, in-place upgrade, protect, reset, decommission — serial, fixture suites as pre-checks then on real hosts, independently reviewed. **(b)** A realistic **30-cluster scale + soak + management-recovery** campaign: controller/resource budget, admission/webhook latency, serialized-upgrade wall-clock, etcd/object growth, a sustained soak (rolling serialized upgrades + resets, zero cross-cluster interference), and a **management-cluster recovery drill** (HA failover + backup/restore under load). Existing evidence and artifact identities preserved (D10/INV-051-9).

---

## Deferred capabilities (with homes)

- **Full Same Plane / federated self-management** and its qualification — separate milestone: qualified BYOH `clusterctl move`, **agent credential transition** protocol, **external (ephemeral) recovery authority** (D9), Console **federation fan-out** + per-cluster credential custody, **secure execution gateway** build-out (D7), self-upgrade ("ouroboros") handling.
- **Concurrent/parallel lifecycle operations**; dynamic host migration between clusters; multi-tenant self-service.
- **Management-cluster sharding** — supported as an **optional** deployment choice, not GA-mandated (D6).
- **Large-scale performance beyond ~30 clusters** (CC-12 benchmarks).
- **Stateless guard redesign** — not approved; not pursued.

---

## Alternatives considered

| Alternative | Why rejected |
|---|---|
| **Same Plane as the initial GA profile** | Foundational ops unqualified (BYOH `clusterctl move` weak upstream #853/#855; agent credential transition; external recovery of a self-manager; Console federation). Too much unqualified surface for a regulated initial GA. SP stays the strategic target via the qualified-pivot bridge. |
| **Stateless Lifecycle Guard redesign** | Weakens ADR-047 (loses per-transition/UID/old-state/digest binding); already rejected by ADR-049. Multi-cluster is achievable via per-namespace registration + targeted implementation changes, without redesign. Not approved. |
| **Serializing steady-state CAPI reconciliation** | Out of scope and harmful: serialization governs **authorized mutating operator operations and their effects**, not continuous reconciliation, which must run unimpeded across workload clusters (D5). |
| **Prescribe a new global admission webhook for serialization fencing** | Premature; over-specifies mechanism. D5 fixes the *guarantees* (mutual exclusion, cross-channel fencing of operation effects, no expiry-takeover, liveness) and leaves the enforcement point open, reusing existing primitives where possible. |
| **Lease-expiry-based takeover (no fencing)** | Violates Monotonic Security Authority: a stale holder's operation effect (reconcile, API, or host-side) could still be mutating. Takeover must fence + prove cross-channel quiescence (D5/INV-051-4). |
| **Treat management HA as blast-radius mitigation** | False equivalence: HA is availability only. Blast radius needs least privilege + credential isolation + network segmentation (partial) and optional sharding (full compromise) (D6). |
| **Console as standing lifecycle authority** | Collapses operations/authority separation (ADR-035), a single lifecycle-compromise point. Central execution must go through a per-transition-authorized secure execution gateway (D7). |
| **Per-cluster ops may freely alter shared Guard infra** | Risks deregistering/weakening siblings. Shared-registry changes allowed only under explicit authorization with sibling protection intact (D4/INV-051-3). |
| **Shared HTTP state service for coordination** | Introduces a central dependency and a new failure/compromise surface. Use a management-cluster-native primitive with minimal state; keep checkpoints/evidence local (D5/D10). |
| **Concurrent lifecycle from day one** | Not required for GA; adds qualification surface. Serialized is sufficient (D5). |
| **Mandatory sharding** | The proposed starting profile uses a single shard. Sharding is a deployment choice subject to customer risk review (D6). |

---

## Consequences

- **Positive.** GA reachable mostly by scoping + qualification over native CAPI/BYOH; guard guarantees, grants, placement, installer, agent, evidence standard and WP qualification reused and preserved; the SP end-state stays reachable without Console/trust re-architecture; fenced cross-channel serialization of operator operations + defense-in-depth blast-radius controls + operations/authority separation support explicit security and recovery review.
- **Costs / risks.** A full-management-plane compromise can reach every managed cluster. Optional sharding bounds the affected fleet. The proposed residual requires customer risk review. G8 measures serialized lifecycle duration at 30 clusters. Fencing requires positive quiescence evidence across reconcile, API and host effects. Protect the `namespaceSelector` label across all workload namespaces. Same Plane adoption retains its separate qualification milestone.

---

## Open questions

1. **Fencing enforcement point(s)** — where superseded-token rejection lives **without a new global admission layer**: candidate points are the Executor, the controllers, the host agent, or the existing guard; and the exact cross-channel (operation-triggered reconcile / API / host) quiescence proof. (D5)
2. **`namespaceSelector` label protection at scale** — the companion admission on `namespaces` that keeps the routing label unforgeable across 30 namespaces (extends INV-047-9).
3. **Serialized-throughput budget** — worst-case wall-clock for a 30-cluster serialized upgrade pass; whether a bounded-parallelism tier is later needed.
4. **Cross-namespace host-uniqueness enforcement** — where duplicate-enrollment is detected (placement contract vs enrollment admission) given namespace-scoped `ByoHost` objects (INV-051-7).
5. **Ephemeral recovery-authority form (SP)** — how an on-demand bootstrap authority resets/rebuilds a self-managed cluster without a standing service (D9).
6. **Secure execution gateway shape (future)** — identity/authz/network boundaries for per-transition central execution (D7; ADR-034/035).
7. **Agent credential transition handshake (SP)** — the Monotonic-Security-Authority-safe re-point of host trust on pivot (deferred milestone).
8. **Serialization authority placement** — relationship of the serialization token authority to the ADR-034 Policy Authority; the scope boundary between an operator operation's effects and steady-state reconciliation.

*These questions are inputs to WP9.17 discovery and architectural approval. The outstanding WP9 qualification items in OKLab issue #3 remain part of combined GA qualification.*

---
