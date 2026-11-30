# OpenKubes implementation proposal

2026-11-30 · Research result from OK-236 · No platform mutation authority granted

## Decision

**GO** for the isolated, reproducible lab and further contract design. **REVISE**
before any OpenKubes production implementation. **DEFER** autonomous production
repair. The experiment demonstrates independently enforced operational authority,
including a revocable standing repair mandate. It does not establish a production
exception: the proposed OpenKubes path still requires human approval for each
concrete agent-initiated mutation, consistent with the recorded guidance.

## Problem and observed behavior

A model's permission request, native approval button or plausible success story
does not prove authority or a Kubernetes effect. In this lab, a fixed backend
swap and replica change executed only with independently recorded one-time
approval; rejection preserved actual desired state. A separate executor restored
a deliberately transient fixture under bounded authority. Genuine periodic Jobs,
single-use exhaustion, revocation, independent read-back and admission denials
were measured. Model prose repeatedly confused IDs, command syntax, rate limits
and health scope. The execution boundary refused unsafe requests despite those
errors. STATUS.md preserves both successful and failed cases.

## Proposed building blocks

1. **Provider-neutral action proposal.** Define a contract carrying cluster,
   namespace, action/target, owner UID, observed generation/version, exact intended
   transition, canonical digest, expiry and evidence references. Start with one
   reviewed primitive; do not expose generic workload patch, shell or raw YAML.
   Classify exact effects and safety predicates rather than resource kinds.
2. **Independent decision service and executor.** Authenticate the real human
   issuer, bind one decision to the exact proposal, reserve it durably, revalidate
   live state and execute with narrow per-tier identities. Model/UI workflow
   state cannot mint authority. Keep future research mandates behind a separately
   approved policy; never implement them by extending an agent RoleBinding.
3. **Authoritative result and observation contracts.** Separate permission state,
   API acknowledgement, uncertain outcome and independently observed effect.
   Include approval/request IDs, executing identity, exact request digest,
   timestamps and read-back provenance. An observer must not be the writer.
4. **Runtime and admission defenses.** Preserve selected read-only access,
   controller management isolation, credential separation, token restrictions and
   enforced network boundaries. Add reviewed workload admission invariants.
   Neither admission success nor namespace RBAC substitutes for per-action
   authorization. Controller/bootstrap privileges remain explicit infrastructure
   trust, distinct from model access.

Keep the experiment in `research/`. A production capability needs an ADR, a
provider-neutral contract, an implementation profile, provider values and a real
consumer. Reuse the existing diagnostics contract's evidence concepts where they
fit; this PoC does not amend that normative API. Cluster-specific values belong
in the private provider repository through a separately reviewed change, not a
dependency from the public contract repository.

## Integration and acceptance gates

The console should render exact scope, authoritative decision and observed result
from structured records. A human sees and approves the concrete transition;
the authenticated decision is committed before execution is released. Free model
text may explain it, but must not display invented authority or success. The lab's
native UI plus separate CLI proves the separation; its two-step workflow is not
the proposed production experience.

Require negative conformance cases for absent/expired/revoked authority, scope
mismatch, replay, wrong identity and indirect workload escalation. Deliberately
break enforcement and require semantic test failures. Add concurrency, live
submit-crash/reconciliation, dependency drift, retention and disaster-recovery
tests. Define incident ownership for UNKNOWN outcomes; never retry an ambiguous
mutation automatically. Verify the actual executing identity's rights and the
network/controller boundary for each supported provider.

Before rollout, replace local issuer keys and unsigned PVC files with reviewed
human IAM, durable decision/audit infrastructure, service authentication and an
explicit trust model. Specify clock/expiry semantics, atomic consumption,
single-writer or distributed coordination, quotas and safe recovery. The current
lab is not HA, tamper-proof or a proof of continuous application availability.

## Scope and follow-up

Reuse typed proposal validation, fail-closed state transitions, exact API
preconditions and independent evidence checks as design inputs. Do not copy the
old broad write profile or treat a successful local repair as a general workload
safety classification. Persistent data, quorum, singleton and externally managed
workloads need separate contracts and remain unsupported here.

Keep kagent 0.9.12 and local `gpt-oss:20b` as the measured baseline. kagent 1.x
migration remains a follow-up. The [local multi-model evaluation](MODEL-EVALUATION.md)
now scores tool/ID use, terminal rejection, command accuracy and structured
evidence-bounded claims using real inference and scripted replies. It requires
manual prose review and a later native kagent regression before adoption; model
selection must never widen authority.

OpenShell remains an optional comparison, not an installed component. Its
[documented architecture](https://docs.nvidia.com/openshell/latest/about/architecture)
adds process/filesystem and mediated network/credential controls. Evaluate that
additional runtime boundary against the agent's built-in shell/file surface;
measure compatibility and failure behavior. It would complement Kubernetes RBAC,
network policy and admission, while application-specific approval consumption,
UID/spec checks and independent effect evidence still require their own design.

The next decision is a reviewed contract/ADR proposal with one bounded action and
explicit human ownership. No production connection, private-cluster modification,
Jira update or platform permission is part of this experiment.
