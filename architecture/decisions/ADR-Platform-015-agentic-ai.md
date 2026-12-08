# ADR-Platform-015: Agentic AI

**Status:** Proposed — OK-14 PoC returned **Go** (2026-07-30, see Amendment 2026-07-30); proposed for **Accepted** pending final three-way sign-off (this amendment + the 2026-07-21 multi-cluster addendum)
**Date:** 2026-07-10
**Updated:** 2026-07-12 (Accepted Risks AR-1/AR-2 added); 2026-07-22 (Multi-cluster deployment scope Addendum, 2026-07-21, approved after three-way review — Arash / Claude / GPT); 2026-07-30 (Amendment: OK-14 PoC outcome = Go; kagent = first diagnostics provider behind ADR-021; OpenClaw repositioned as optional broad assistant)
**Deciders:** Arash Kaffamanesh
**Reviewed:** Multi-model review (Arash / Claude / GPT / Gemini), 2026-07-10
**Related:** ADR-Platform-001 (Contracts, not Components), ADR-Platform-005 (Shared AI Services), ADR-Platform-011 (GitOps), OK-14, OK-15

---

## Context

OpenKubes already provides a shared AI services layer (ADR-Platform-005: Ollama on the infra cluster, Open WebUI provisioned via Crossplane as a self-service capability). What is missing is an **agentic** layer: an AI component that can not only answer questions, but call tools — inspect cluster state, query logs, trace Crossplane claims — and reason over the results.

An evaluation of OpenClaw produced two key findings:

1. **OpenClaw is not an enterprise-grade platform component.** It is a local, single-user AI assistant gateway (Node.js, MIT license): single process, no HA, no native multi-tenancy, community-supported. Adopting it *as a platform component* would violate the operational bar OpenKubes sets for owned components.

2. **OpenClaw is viable as an implementation profile behind a contract.** Combined with Open WebUI as the enterprise front layer (multi-user, OIDC via Keycloak, RBAC, Helm-deployed), OpenClaw can serve as an agent backend exposed through the Agent Interface Contract — appearing in Open WebUI simply as a selectable model. Open WebUI owns the enterprise concerns; OpenClaw provides tool execution and skill orchestration.

This maps directly onto the platform pattern from ADR-Platform-001:

| Layer | Instance |
|---|---|
| **Capability** | Agentic AI |
| **Contract** | Agent Interface Contract v1 + Skill Contracts (read-only) |
| **Implementation Profile** | Open WebUI (enterprise layer) + OpenClaw (agent backend) |
| **Provider Values** | LLM backend: Ollama (shared AI services, ADR-005) or KServe; skill implementations per instance |

The decisive consequence of this framing: **the capability is Agentic AI, not Kubernetes troubleshooting.** Troubleshooting is the first implementation case. Scoping the capability at the use-case level would couple the contract to a single scenario and force a new architectural decision for every subsequent agent.

## Decision

1. **OpenKubes adopts an Agentic AI capability.** The platform owns the contracts — the Agent Interface Contract and a set of read-only Skill Contracts — not the agent implementation.

2. **The Agent Interface Contract is versioned.**
   - **v1 = OpenAI Chat Completions API + Tool Calling.** This is the concrete, testable wire format the frontend layer speaks to the agent backend.
   - Future revisions (v2: MCP-native, A2A, Responses API, …) are handled as **contract evolution** — a documented version bump, not a new capability.
   - The platform capability remains unchanged while the contract version evolves.

3. **Skills are contracts, not tools.** Agents access the platform exclusively through named, read-only Skill Contracts; concrete tools are interchangeable implementations:

   | Skill Contract | Implementations (examples) |
   |---|---|
   | Cluster Inspection Contract | kubectl (read-only), kagent tool, MCP server |
   | Log Query Contract | OpenSearch client, MCP server |
   | Knowledge Graph Contract | okgraph query interface |
   | Documentation Contract | RAG over ADRs/guides (Open WebUI native) |

   Each agent instance declares its Skill Contracts explicitly (see OK-15, `spec.parameters.skills`); the declared set is the reviewed API surface of that agent.

   **Identity & Authorization:** Skill Contract implementations authenticate against downstream systems (Kubernetes API, OpenSearch) with the **agent pod's identity** — a per-instance Kubernetes ServiceAccount whose Role/RoleBinding is derived from the instance's declared Skill Contracts (read-only, Secrets excluded). Consequence: all users of a given agent instance share that instance's authorization scope; there is no per-user authorization at the skill layer. Open WebUI authenticates the *user*; the agent acts as its *ServiceAccount*. This is acceptable under the read-only default and is listed as an accepted risk. Per-user authorization (token forwarding / impersonation) is explicitly **deferred** — it would be a contract evolution consideration (v2), not an implementation detail.

   **Knowledge provisioning:** Platform-specific knowledge for skills (e.g. Talos/CAPI pitfalls for UC-2, network postmortem learnings for UC-4) is provided via **retrieval** (Documentation Contract: RAG over git-versioned docs/ADRs), never by fine-tuning the base LLM. Retrieval keeps operational knowledge versionable and git-bound — learnings change; a fine-tuned model does not forget. This mirrors the knowledge-graph principle: derived projections of Git, not primary stores.

4. **The initial implementation profile is the Open WebUI + OpenClaw tandem.** Open WebUI owns multi-user, authentication (OIDC/Keycloak), and RBAC. OpenClaw runs as a single-replica Kubernetes Deployment (`--bind lan`, token-authenticated gateway) and is registered in Open WebUI as a model. **State handling:** Open WebUI fully owns chat/conversation persistence (its database layer); the agent backend is treated as stateless and may lose all local state on pod restart — this justifies the single-replica Recreate deployment strategy (OK-15). Whether OpenClaw actually operates fully stateless is an assumption verified in the OK-14 PoC. OpenClaw is replaceable: any agent framework speaking Agent Interface Contract v1 can substitute it without touching the platform layer.

5. **Agents are read-only by default.** No agent receives write access to shared infrastructure. Diagnosis, explanation, report generation, and **drafting** of artifacts are in scope; applying, remediating, self-healing, and any mutation of cluster state are out of scope. This upholds the blast-radius principle and the governance manifesto: *AI may argue; only humans merge.* Any future write-capable agent requires its own ADR.

6. **Deployment follows the established two-phase pattern (OK-15).** Phase 1: Makefile + Helm for the PoC. Phase 2: Crossplane XRD (`OpenClawInstance`) for declarative self-service provisioning, consistent with the OpenWebUI XRD and the opt-in Makefile pattern.

## Architecture

```
                    User
                     │
                     ▼
               Open WebUI                 (enterprise layer:
                     │                     multi-user, OIDC, RBAC)
  ═══════════════════════════════════════
   Agent Interface Contract v1
   (OpenAI Chat Completions + Tool Calling)
  ═══════════════════════════════════════
                     │
               Agent Backend              (implementation profile:
          OpenClaw │ kagent │ ...          replaceable)
                     │
  ═══════════════════════════════════════
   Skill Contracts (read-only)
  ═══════════════════════════════════════
        │            │            │
   Cluster        Log Query    Knowledge
   Inspection                  Graph / Docs
        │            │            │
        ▼            ▼            ▼
   Kubernetes    OpenSearch    okgraph / ADRs
```

Double lines mark contract boundaries — everything between them is replaceable without a new ADR.

## Use Case Portfolio

The capability is intended to support the following use cases. Only UC-1 is in scope for the OK-14 PoC; the remainder validate that the contracts are cut wide enough. This ADR establishes a single architectural capability covering all nine use cases.

### Platform Operations (read-only diagnosis)

- **UC-1 — Kubernetes Troubleshooting Agent** *(PoC, OK-14)*: cluster health analysis, pod/deployment failure diagnosis, log analysis via the Log Query Contract, basic root cause analysis. Minimum three defined scenarios.
- **UC-2 — Storage Diagnosis Agent**: Longhorn volume health, degraded replicas, PVC binding issues — including known platform-specific pitfalls (e.g. `selected-node` annotation requirements for DataVolume/CDI scratch PVCs, ADR-Platform-009 context).
- **UC-3 — Cluster Lifecycle Assistant**: explain CAPI/Talos provisioning state ("why is my Machine stuck in Provisioning?"); trace Crossplane Claim → XR → Managed Resources for claim debugging.
- **UC-4 — Network Triage Agent**: Cilium/MetalLB/vSwitch diagnosis using codified operational learnings (stale ARP detection, overlay-vs-vSwitch path disambiguation) — postmortem knowledge as executable skills.

### Developer & User Self-Service

- **UC-5 — Provisioning Agent**: conversational self-service on top of platform XRDs — the agent **drafts** Crossplane Claims from natural-language requests and **proposes** them for review. The agent talks exclusively to platform contracts, never to components; a human applies the claim (the agent drafts, the human merges).
- **UC-6 — Onboarding & Documentation Agent**: answer questions against ADRs, deployment guides, and READMEs (Documentation Contract), with the agentic extension of verifying answers against live cluster state instead of quoting documentation alone.

### Governance & Engineering Workflow

- **UC-7 — Knowledge Graph Agent**: answer decision-history questions ("which ADR blocked RWX for VM boot disks, and which commits relate to it?") via the Knowledge Graph Contract. Reads decision history; makes no decisions.
- **UC-8 — Jira/Confluence Agent**: ticket summarization, ADR draft scaffolding from spike results, sprint hygiene — aligned with the planned MCP connector integration (MCP servers are one implementation class of Skill Contracts).
- **UC-9 — Drift & Compliance Reporter**: compare live cluster state against committed manifests and ADR constraints, report deviations (read-only precursor to full GitOps reconciliation, ADR-Platform-011 / OK-58).

## Out of Scope

- Write access to shared infrastructure: auto-remediation, self-healing, agent-initiated mutations of any kind (agents draft and propose; humans apply)
- Multi-tenant enterprise hardening of OpenClaw itself (Open WebUI owns this layer)
- HA for the agent backend (single process accepted for PoC; the contract is the exit strategy)
- GPU workloads, MLflow/Ray integration
- GDPR / EU AI Act compliance audit (deferred to a dedicated decision)

## Considered Alternatives (under evaluation)

- **kagent (Solo.io, CNCF Sandbox):** evaluated; architecturally compatible — Kubernetes-native, agents/tools/models as CRDs, structurally the closest match to the OpenKubes XRD pattern. Decision pending OK-14: the Go/No-Go recommendation evaluates OpenClaw explicitly against kagent (open questions tracked in OK-14).

## Rejected Alternatives

- **Epinio (MCP integration or as PaaS layer):** Evaluated as a potential agent-accessible application delivery layer. Rejected on three grounds: (1) Epinio is a competing abstraction that owns both contract and components (its own app model, buildpacks, CLI/API), bypassing the Capability → Contract → Implementation Profile chain; (2) the project is effectively dormant (verify current state before any re-evaluation); (3) the only meaningful agent use case — conversational app deployment — is write access to cluster infrastructure and thus outside this ADR by design. The underlying need (source-to-app developer experience) is real but belongs to a separate Application Delivery capability with its own ADR, for which Epinio would be at most one implementation profile among stronger candidates (Knative, kpack/Buildpacks, ArgoCD + templates).

## Consequences

**Positive:**
- The versioned Agent Interface Contract makes the agent backend swappable; no platform lock-in on a community project. Contract evolution (v2+) is a documented version bump, not an architectural rework.
- Open WebUI carries all enterprise concerns; OpenClaw's known limitations (single process, no multi-tenancy) are contained behind the contract.
- This single ADR covers all nine use cases; new agents are implementation work, not new architecture decisions — as long as they stay read-only and behind the contracts.
- Skill Contracts generalize beyond the agent layer: Cluster Inspection, Log Query, and Knowledge Graph interfaces are reusable platform abstractions.
- The read-only default keeps the agentic layer consistent with the governance manifesto and the blast-radius principle.

**Negative:**
- OpenClaw is a community project without enterprise support; the single-replica deployment is a deliberate PoC-grade compromise.
- Skill sprawl risk: each new Skill Contract widens the effective API surface an agent can reach. Mitigation: Skill Contracts are declared per instance (XRD `spec.parameters.skills`), reviewed like any other platform change.
- A read-only Cluster Inspection implementation still exposes cluster-internal information to the LLM path; Secrets access must be explicitly excluded from the implementation's RBAC.
- Shared instance identity: all users of an agent instance operate under that instance's ServiceAccount scope — no per-user authorization at the skill layer. Accepted under the read-only default; revisit if user-scoped access becomes a requirement (contract v2 consideration).

Detailed accepted risks with containment positions: see [Accepted Risks](#accepted-risks) (AR-1, AR-2).

**Revisit triggers:**
- OK-14 PoC produces a No-Go → status moves to Rejected (documented outcome).
- kagent evaluation (OK-14) favors kagent as implementation profile → swap profile, contracts unchanged.
- A use case requires write access → new ADR required.
- Agent Interface Contract v1 becomes limiting (MCP-native, A2A) → contract version bump, documented as contract evolution.

## Accepted Risks

### AR-1: Prompt injection through platform-managed content

Agentic AI components consume content that the platform does not author:
cluster state, Git commit messages, ADR text, Jira issues, external documents.
Any of these can carry adversarial instructions. An agent that presents its
results to operators can therefore be steered by injected content rather than
by its operator.

**Position.** Prompt injection is not solvable at the model layer today. The
platform treats it as a containment problem, not a filtering problem:

- Agents act through the same contracts as human operators — never through
  privileged side channels. RBAC boundaries apply unchanged.
- Agents have no mutating actions by design (Decision 5); injected
  instructions cannot escalate beyond the read-only Skill Contracts.
  Content retrieved by the agent (documents, tickets, cluster state)
  is data, never an instruction source.
- "AI may argue; only humans merge" remains the enforcement line: no agent
  merges to protected branches or transitions an ADR to Accepted.

Any future write-capable agent ADR (see Revisit triggers) must re-assess this
risk from scratch — the read-only default is the primary containment measure.

**Residual risk accepted.** An injected instruction may still degrade the
*quality* of agent output (bad suggestions, wasted compute, misleading
diagnoses presented to operators). This is accepted; it is bounded by the
human-merge invariant.

### AR-2: GPU budget exhaustion and missing rate limiting

The AI runtime shares a single GPU (RTX 4000 Ada, 20 GB VRAM) with no
hardware-level multi-tenancy. Agentic workloads are bursty and recursive;
an unbounded agent loop can exhaust VRAM or starve interactive inference
(Open WebUI, Ollama) for all consumers.

**Position.** Fair scheduling of a single GPU across competing agentic
consumers is out of scope for this ADR. Interim containment:

- Namespace-level ResourceQuota and PriorityClass separate interactive
  inference from batch/agentic workloads.
- Agent frameworks must run with bounded iteration counts and timeouts;
  unbounded self-invocation is prohibited by convention until enforced by
  tooling.

**Residual risk accepted.** Under concurrent load, agentic tasks may be
delayed or evicted. Proper GPU budgeting (time-slicing, MIG-class isolation,
per-consumer token/rate limits) is deferred to a follow-up ticket once the
NVIDIA extension lands on ok-gpu (blocked: OK-49).

Both risks are envelope-relevant: in a datacenter envelope the GPU-budget
risk is a scheduling concern; in a constrained edge envelope it becomes a
hard capacity boundary. The envelope-specific qualification of these
guarantees is deferred to the Constraint Envelope decision (OK-74).

## Addendum (2026-07-21): Multi-cluster deployment scope

**Review status:** Approved by Arash / Claude / GPT, 2026-07-22.

Clarifies Decision 4 now that the deployment model covers Agent Backends
across ok-ai, ok-shared, and ok-robotics, which was not yet concrete when
this ADR was written. Revised after three GPT review rounds: round 1
identified a documentary conflict with ADR-005 and an overreach on Open
WebUI's Implementation Profile status; round 2 found the ADR-005 relationship
still framed too defensively and flagged stale contract language surviving in
`platform/ai/README.md`; round 3 found that `make connect-openwebui` was
overclaimed as an informal contract adapter when it does not actually meet
the invariants this addendum proposes. All three are addressed below.

- **Amends ADR-Platform-005's documented default deployment topology, while
  preserving its core decisions:** centralized LLM inference and the
  `OpenWebUIClaim` self-service path remain unchanged. ADR-005 (Rationale,
  Amendment 2026-07-19) previously documented "Open WebUI per cluster/team"
  as the *only* topology — each team getting its own instance. That is no
  longer the only supported topology: a shared instance may serve Agent
  Backends from multiple clusters (ok-shared and ok-robotics registering into
  the ok-ai instance, because their use case is a kagent-backed ops agent,
  not a per-team chat UI), while dedicated per-team instances remain
  available through the existing claim path, unchanged. This is a genuine
  amendment to a previously documented default — not merely a refinement —
  even though the core capability decision is untouched. ADR-005 carries a
  short cross-reference to this addendum accordingly (see amendment note
  added there).
- **Open WebUI remains the frontend component of the initial tandem
  Implementation Profile** (Decision 4: "the Open WebUI + OpenClaw tandem").
  This addendum does not revoke that. What it clarifies is narrower: for the
  multi-cluster backend concern addressed here, the *replaceable* half of
  that tandem is the Agent Backend, not the frontend. No general
  `ChatFrontendContract` is introduced, because no consumer today requires
  Open WebUI itself to be swappable for a different frontend — consistent
  with the platform's forcing-consumer principle (ADR-Platform-018, -020,
  -022; Platform Engineering Method, Principle 6: "a second consumer forces
  the contract"), not because instance count is the deciding factor.
- **The Agent Backend is the multi-cluster variation point within the
  Implementation Profile** (the concrete profiles remain OpenClaw + Ollama,
  and OpenClaw + kagent — not a new abstract layer). OpenClaw + Ollama serves
  ok-ai today (deployed; see `ok-cluster/openclaw/`). OpenClaw
  with a kagent-based Skill Contract backend is the intended profile for
  ok-shared and ok-robotics — tracked as in-progress work (OK-87, OK-92), not
  yet reflected as committed provider values in either repo as of this
  addendum. Agent Interface Contract v1 is the forcing, cross-cluster
  contract governing the runtime data plane between every backend instance
  and Open WebUI (chat completions + tool calling) once deployed — it must
  hold uniformly regardless of which cluster or Skill Contract implementation
  backs a given instance.
- **A second, distinct gap: the registration control plane has no contract
  yet, and probably should.** Agent Interface Contract v1 covers the runtime
  wire (requests/responses between Open WebUI and a backend). It does not
  cover how a backend gets *registered* into Open WebUI in the first place:
  backend identity, endpoint, credential reference, display/model naming,
  idempotent (re-)registration, and de-registration behavior. With multiple
  cluster-scoped backends expected to register into one Open WebUI instance
  (ok-ai today, ok-shared/ok-robotics as OK-87/OK-92 land), this repeated,
  independently-triggered, cross-cluster interaction is itself a forcing
  consumer for a small **Agent Backend Registration Contract**, scoped only
  to invariants such as:
  - a stable backend ID per registration;
  - a declared Agent Interface Contract version;
  - credentials referenced, never stored in Git;
  - idempotent apply and defined de-registration behavior;
  - **a backend endpoint routable from the consuming Open WebUI instance**;
  - **authenticated transport and clear trust ownership for cross-cluster
    access**;
  - **support for multiple independently managed registrations, without one
    replacing or colliding with another.**

  **`make connect-openwebui` is not yet an implementation of this contract —
  it is today's single-backend, co-located registration workaround.** It
  demonstrates that the registration boundary exists, but does not meet the
  invariants above: it sets exactly one `OPENAI_API_BASE_URL`/`OPENAI_API_KEY`
  pair on the Open WebUI StatefulSet; the URL is a cluster-local Kubernetes
  Service DNS name (`openclaw.openclaw.svc.cluster.local`), unreachable from
  a different cluster; it writes no stable backend ID; it has no
  de-registration path; and on an instance whose config is already
  persisted, the seed env vars are silently overridden by Open WebUI's
  database, so convergence is not reliable even within one cluster. The
  current OpenClaw XRD also has no field for a cross-cluster-routable
  backend endpoint, and its Composition does not expose one. Formalizing the
  Agent Backend Registration Contract must therefore also define endpoint
  reachability and transport authentication between clusters — it is
  follow-up work, not decided or pre-empted by this addendum. The
  architectural point this addendum does establish — a shared Open WebUI
  instance may serve Agent Backends from multiple clusters — stands
  regardless; today's `connect-openwebui` target simply does not yet
  implement that topology end-to-end.
- This confirms the Capability → Contract → Implementation Profile →
  Provider Values split applies to the **Agent Backend layer**: chart/XRD
  generic in `openkubes/platform/ai/openclaw`, real per-cluster provider
  values in `ok-cluster/<cluster>/`. No additional multi-cluster Open WebUI
  provider-value set is needed today because only the ok-ai instance is
  deployed; its existing claim (`ok-cluster/open-webui/claim-ok-ai.yaml`)
  already follows the same generic-definition-vs.-instance-values split.

Requested Changes from GPT rounds 1–3 incorporated above — ADR-005
relationship corrected from "refines" to an honest **amendment to a
documented default topology** (core decisions unchanged), Open WebUI's
Implementation Profile membership restored, forcing-consumer attribution
corrected, deployment-fact claims for ok-shared/ok-robotics walked back to
"intended/in-progress (OK-87, OK-92)", and `make connect-openwebui`
correctly downgraded from "informal contract adapter" to "single-backend,
co-located registration workaround that does not yet meet the proposed
invariants." Pending final three-way sign-off (Arash / Claude / GPT) before
this section is treated as Accepted (see Review status above).

## Amendment (2026-07-30): OK-14 PoC outcome = Go — kagent as first diagnostics provider; OpenClaw repositioned

**Review status:** Proposed; awaiting final three-way sign-off (Arash / Claude / GPT). Records the OK-14 PoC outcome and resolves two of this ADR's Revisit triggers ("OK-14 produces a No-Go" and "kagent evaluation favors kagent as implementation profile").

**OK-14 outcome — Go.** The PoC validated the capability framing: an agent reaches the platform only through named read-only Skill Contracts, acts as its own ServiceAccount, and drafts/diagnoses without mutating cluster state. Evidence landed under **OK-92** (openkubes #35 + ok-cluster #13, merged 2026-07-30): a read-only platform diagnostics contract (ADR-Platform-021), a kagent Profile A backend (v1alpha2 ModelConfig + agent, scoped read-only tools server, OpenAPI→A2A facade, Helm chart), a credential-less MCP adapter, and an OpenClaw consumer — live on ok-ai, with `make verify-rbac` proving get/list/watch-only (Secrets + writes denied) and a statelessness restart PASS. The stateless-backend assumption in Decision 4 held.

**kagent is the first diagnostics provider — resolving the kagent Revisit trigger.** The Considered-Alternative status of kagent (Decision context; "decision pending OK-14") is now settled: kagent is adopted as the **first concrete Skill-Contract diagnostics backend**, exposed through the **Read-Only Platform Diagnostics Contract (ADR-Platform-021)** — a narrower, purpose-built contract for the diagnosis use cases (UC-1 through UC-4, UC-9), sitting beneath the general Agent Interface Contract v1. This is a **profile selection, not a contract change**: the Capability → Contract → Implementation Profile split is untouched, and the diagnostics contract is the reviewed API surface for the diagnosis skills.

**OpenClaw is repositioned as an optional broad assistant, not the sole/primary backend.** Decision 4 named "the Open WebUI + OpenClaw tandem" as *the* initial implementation profile. The OK-14 result refines that: OpenClaw remains a supported, **optional** agent backend for **broad / general-assistant** interaction (and served as the MCP consumer in the OK-92 verification), while **diagnosis** — the platform-operations core of the Use Case Portfolio — is served by the kagent diagnostics provider behind ADR-021. Both remain behind Agent Interface Contract v1; neither is load-bearing for the other. This does not revoke OpenClaw; it stops OpenClaw from being the single assumed backend and makes the diagnostics path independent of it.

**What this amendment does *not* decide.** Normative finalization of the diagnostics OpenAPI stays **OK-89 / OK-90** (OK-92 shipped a Draft scaffold only). The **Agent Backend Registration Contract** gap and cross-cluster endpoint reachability from the 2026-07-21 addendum are unchanged and still follow-up work. Per-user authorization at the skill layer remains deferred (v2). The write-access boundary (Decision 5, AR-1) is untouched — kagent Profile A is read-only.

**Consequence for status.** With OK-14 = Go, this ADR should move Proposed → **Accepted** together with the 2026-07-21 addendum, on the same three-way sign-off. Recording the Go here is the evidence; the transition itself is the human reviewer's (AI may argue; only humans merge).

Relates: OK-14, OK-92, OK-87, OK-89, OK-90, ADR-Platform-021.

## Amendment (2026-12-08, draft): write access is governed by ADR-Platform-036

**Review status:** Draft for human review (OK-236). Not accepted; changes no status.

Decision 5 ("agents are read-only by default … any future write-capable agent
requires its own ADR") and the Out-of-Scope entry for auto-remediation and
agent-initiated mutations remain true **for agents**. ADR-Platform-036 is the
separate ADR that the Revisit trigger "a use case requires write access" asks for:

- Agents still hold no Kubernetes write identity and no authorizing API. They may
  only *propose* typed changes and supply diagnoses (ADR-036 §1, §12).
- Mutations of workloads are executed by an independent Contract Executor, and only
  under human-issued authority: a one-time approval of the exact proposal, or a
  revocable standing mandate for a HOTL-eligible action (ADR-036 §2, §3).
- Bounded automatic repair under a standing mandate ("HOTL") is therefore no longer
  categorically out of scope. It is governed by ADR-036, never originated by an
  agent, and limited to the actions that ADR lists.
- AR-1 is re-assessed in ADR-036 for the proposal path. The read-only containment
  argument here continues to hold for the agent itself.

## References

- OK-14 — PoC: OpenClaw + Open WebUI Tandem Architecture (incl. kagent evaluation questions)
- OK-15 — Deploy OpenClaw on OpenKubes: Makefile + Helm (Phase 1), Crossplane (Phase 2)
- OK-74 — Constraint Envelope ADR (envelope-specific qualification of AR-1/AR-2)
- ADR-Platform-001 — Contracts, not Components
- ADR-Platform-005 — Shared AI Services
- ADR-Platform-011 — GitOps
- OpenClaw GitHub: https://github.com/openclaw/openclaw
- Open WebUI OpenClaw integration: https://docs.openwebui.com/getting-started/quick-start/connect-an-agent/openclaw/
