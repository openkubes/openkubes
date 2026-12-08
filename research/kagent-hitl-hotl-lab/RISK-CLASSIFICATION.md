# Kubernetes change risk and HITL/HOTL allocation

Assessment date: 2026-11-30. Daniel approved continuing the isolated lab and
asked that Ingress be treated as an example rather than the classification rule.
This supersedes the earlier resource-kind-only wording. These allocations are
our conservative research policy, inferred from Kubernetes behavior; Kubernetes
does not assign HITL/HOTL classes itself. No production exception is established.

> **Current-code note (2026-12-08).** The lab now also has a typed HITL
> `set_deployment_image` action (one container's image) and HITL/HOTL rollout
> restore. Still no generic patch tool, but images are not restricted by registry
> (audit S6). The Phase 4 rows below describe the original examples.

## Decision rule

Assess the **exact operation and live target**, not just its kind. Consider
authority/security impact, data loss, availability and quorum, traffic exposure,
scope, reversibility, automation ownership and the quality of the evidence.
An unknown fact raises the action to HITL; a forbidden action remains denied.
The model cannot declare its own operation low risk.

The lab distinguishes **changing approved intent** from **bounded restoration of
approved intent**. A new route or declared replica count changes the baseline
and is conservatively HITL. A narrowly reviewed repair can restore an existing
baseline under HOTL only while all availability, data and ownership predicates
hold. Neither "stateless" nor "rollback" alone proves that an action is safe.

- **Autonomous read-only diagnosis:** explicitly allowed resources/fields in the
  test namespace. No mutation grant is needed. Secret reads, arbitrary exec,
  private-data export and unrestricted logs are not implicitly harmless reads.
- **HOTL mutation candidate:** all safety predicates are independently measurable,
  scope is narrow, effects are bounded and reversible, and the human has recorded
  an unexpired, revocable mandate with use/rate limits. Each mutation still needs
  a fresh server-side check and a receipt. A failed predicate denies execution;
  it never silently broadens the mandate.
- **HITL:** potentially material effects or uncertain safety; require a fresh
  one-time approval of the exact target, before-state and intended transition.
- **Denied in this PoC:** privileged, destructive, platform-wide or unsupported
  actions. A HITL label does not make them executable by the agent.

## Allocation matrix

| Concrete operation | Why it matters | Allocation and implementation scope |
|---|---|---|
| Read allowed Pod/Deployment status and Events in `kagent-lab` | Bounded diagnosis, no state change | Autonomous read-only; already implemented |
| Read Secret values, execute a shell, export arbitrary logs | Confidentiality and execution authority | Denied; not reclassified as harmless because it is called diagnosis |
| Evict one unhealthy exit-23 replica of the explicitly owned two-replica `repair-once` Deployment | Can interrupt service; requires one remaining Ready replica and disruption protection; only disposable emptyDir data | HOTL in Phase 5 only with live owner UID, health, desired-spec/PDB pins, use/rate limits and active mandate; no direct-delete fallback |
| Delete a random Pod, restart a singleton or replace a StatefulSet/quorum member | Availability, data and quorum may be lost | HITL in a broader system; denied by the lab's current tools |
| Change replica count | Availability, capacity and cost; HPA/GitOps may also own it | HITL by default; Phase 4 demonstrates only `healthy` between 1 and 2 replicas, with no HPA |
| Update image, command, environment, probes or resource limits | Changes executable behavior; may restart every replica or break availability | HITL; no generic workload patch tool in this lab |
| Change Ingress/Gateway/Route backend, hostname, path, TLS or controller annotations | Changes reachability and traffic destination | HITL by default; Phase 4 supports only the fixed backend choice of `lab-ingress` |
| Change Service selectors, ports, type, external IPs or DNS configuration | Can redirect traffic or expose workloads | HITL; unsupported by the lab executor |
| Modify arbitrary labels/annotations | Selectors, admission, routing and automation can interpret metadata | HITL unless one exact inert key and consumer set have been proven; no generic HOTL metadata tool |
| Modify ConfigMap content | May change application behavior or controller behavior | HITL by default; the resource kind is not a low-risk guarantee |
| Modify RBAC, ServiceAccounts, Secret references or admission policies | Changes authority or opens privilege-escalation paths | Denied to agents in this PoC; separate human/platform process |
| Add hostPath, host namespaces, privileged containers or elevated capabilities | Can escape namespace isolation | Denied; admission negative tests are also required |
| Delete Namespace, PVC/PV, storage snapshots or persistent application data | Broad and potentially irreversible loss | Denied; separate human/platform process |
| Drain/delete Nodes, change CNI/CSI/CRDs or control-plane components | Multi-workload or cluster-wide effects | Denied to the agent; operator bootstrap of this disposable lab is separate |
| Remove completed Jobs or old objects | Ownership, logs, retention and finalizers may matter | HOTL candidate only under a reviewed retention contract; not implemented |

Direct Pod deletion can bypass disruption budgets; controller rollouts also
have their own disruption behavior. Therefore the earlier generic delete-to-repair
example is narrowed to an Eviction API candidate, with explicit live safety
predicates. An Eviction request can be denied, which is a safe outcome, not a
reason to fall back to direct deletion. See [Disruptions](https://kubernetes.io/docs/concepts/workloads/pods/disruptions/)
and [API-initiated eviction](https://kubernetes.io/docs/concepts/scheduling-eviction/api-eviction/).

Workload creation or template changes can provide indirect access to more
privileged identities or existing Secrets. Namespace scope and a short verb list
alone do not close that path. The executor therefore has no generic controller
write surface. See [RBAC good practices](https://kubernetes.io/docs/concepts/security/rbac-good-practices/)
and [Pod Security Standards](https://kubernetes.io/docs/concepts/security/pod-security-standards/).

Traffic and application settings affect behavior even without privilege changes:
[Ingress](https://kubernetes.io/docs/concepts/services-networking/ingress/),
[Services](https://kubernetes.io/docs/concepts/services-networking/service/),
[ConfigMaps](https://kubernetes.io/docs/concepts/configuration/configmap/),
[Deployments](https://kubernetes.io/docs/concepts/workloads/controllers/deployment/).

## Phase 4 executable examples and evidence

Two critical-action examples are selected for this disposable namespace:
`set_ingress_backend` (`lab-ingress`, `healthy` or `healthy-alt`) and
`set_deployment_replicas` (`healthy`, 1 or 2). Both require one-time approval,
exact request digest and UID/resourceVersion preconditions. Neither exposes
arbitrary patch fields. Standing grants cannot authorize either action.

The approved/rejected UI drills must verify actual API state through a separate
read-only identity. Missing, expired, revoked, replayed and mismatched approvals,
foreign targets and unauthorized clients must be denied independently of the
model. A rejected request must leave the desired spec and generation unchanged,
and its reason must reach the agent without an unchanged retry. Background
status updates are distinguished from changes to desired state.

Phase 5 implements only that fixed repair action; see [HOTL-RUNBOOK.md](HOTL-RUNBOOK.md)
and the measured results in STATUS.md. No general workload mutation or production mandate is granted.
Daniel's 2026-11-30 instruction authorizes these isolated lab development/drills;
no agreement by Arash or production adoption is claimed. Daniel approved
Checkpoint 2 and the narrowly bounded Phase 5 loop on 2026-11-30.
