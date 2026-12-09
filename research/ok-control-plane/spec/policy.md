# Capability policy semantics (v1alpha1)

Structure: [`policy.schema.json`](policy.schema.json). Examples:
[`examples/kagent-lab.policy.yaml`](examples/kagent-lab.policy.yaml),
[`examples/production-gitops.policy.yaml`](examples/production-gitops.policy.yaml).

A policy is loaded only if it passes the JSON Schema **and** every loader rule
below. A failed load keeps the previously active policy; with no active policy,
every mutation is denied.

Implementation (Step 4): [`internal/policy`](../internal/policy/) and
[`internal/jcs`](../internal/jcs/). The loader reports every violation at once,
each as `<rule> <JSON pointer>: <reason>`. `ok-control-plane policy check
--control-plane-namespaces NS[,NS] FILE` runs it from the command line. Rules
that the schema already enforces (P5, P6 minimum, unknown fields) are checked
again in Go, so a schema edit cannot silently remove them.

## Loader rules

| Rule | Requirement |
|---|---|
| P1 | `environment: production` requires `approvals.oneTime.required`, `approvals.mandate.required` and `approvals.reconciliation.required` ≥ 2 (ADR-036 INV-036-9). |
| P2 | Every rule and GitOps owner `target.namespace` is listed in `spec.namespaces`. |
| P3 | `spec.namespaces` never contains `kube-system`, `kube-public`, `kube-node-lease` or a namespace of the control plane itself (from runtime configuration). |
| P4 | Rule names are unique; GitOps owner names are unique. |
| P5 | A rule's tier is never below the plugin's tier floor (`engine.md` §4). Re-checked in code even though the schema restricts it. |
| P6 | `HOTL_ELIGIBLE` rules require `minReplicas` ≥ 2, `podDisruptionBudget: required` and `podTemplateProfile: stateless-unprivileged`. |
| P7 | `restore_rollout` with `HOTL_ELIGIBLE` requires `standing.pinnedTemplateOnly: true`. `standing` is not allowed on any other rule, including a `HITL_REQUIRED` restore. |
| P8 | A `set_deployment_image` rule requires `spec.images`. A proposed image is normalized (`busybox:1.37.0` → `docker.io/library/busybox:1.37.0`; lowercase repositories only) and must start with an allowed registry prefix at a component boundary: `registry.example.com` admits `registry.example.com/x` but not `registry.example.com.evil.io/x` or `registry.example.com:5000/x`. With `requireDigest: true` every proposed image must be `name@sha256:<64 hex>`, without a tag. |
| P9 | `propose_git_pr.parameters.owner` names an existing owner. The rule target lies within the owner's target: same namespace, and its selector contains all of the owner's `matchLabels` (or its names all match the owner). |
| P10 | `scale_deployment.parameters.replicas.min` ≤ `max`. |
| P11 | Unknown fields, duplicate keys, YAML anchors/aliases/merge keys and tags are rejected (`engine.md` §2). |
| P12 | `policy.digest` = sha256(JCS(parsed document)). The digest, not the name, identifies a policy. |

## Evaluation

For a request `(action, target object)`. An unknown action is `DENIED:
UNKNOWN_ACTION`; a namespace or name that is not a valid DNS label/subdomain is
`DENIED: INVALID_TARGET`.

1. **Namespace.** Not in `spec.namespaces` → `DENIED: NAMESPACE_NOT_ALLOWED`.
2. **Rule match.** Rules with this `action` whose target matches the object (by
   `names`, `selector` against the live labels, or `any`):
   0 matches → `DENIED: NO_RULE`; more than 1 → `DENIED: POLICY_AMBIGUOUS` (fail
   closed; fix the policy).
3. **Tier.** `DENIED`, or below the plugin's tier floor → `DENIED: TIER_DENIED`.
   `READ_ONLY` cannot match a mutating action (schema).
4. **GitOps ownership.** If the object matches a declared owner, or `detection: deny`
   and a heuristic is present (labels `argocd.argoproj.io/instance`,
   `kustomize.toolkit.fluxcd.io/name`, `helm.toolkit.fluxcd.io/name`,
   `app.kubernetes.io/managed-by: Helm`; annotations `argocd.argoproj.io/tracking-id`,
   `meta.helm.sh/release-name`; the same set as the lab):
   - every action except `propose_git_pr` → `DENIED: GITOPS_MANAGED`, naming the
     matching `propose_git_pr` rule if one exists. This includes
     `evict_unhealthy_pod`, because the lab refuses it and the policy is never
     looser than the lab (open decision **D8**, below);
   - `propose_git_pr` requires a *declared* owner, namely the rule's
     `parameters.owner` → else `DENIED: GITOPS_OWNER_REQUIRED`; heuristics alone are not enough.
   `detection: off` disables only the heuristics, never declared owners.
5. **Parameters.** Validated by the plugin against `rule.parameters`.
6. **Requirements.** Live predicates are proven by the plugin; unprovable → refuse
   (`REQUIREMENT_NOT_PROVEN: <name>`). They never lower the tier.
7. **Mode.**
   - One-time proposals: tier `HITL_REQUIRED` or `HOTL_ELIGIBLE`. A HOTL-eligible
     action proposed by a human or an agent is still a one-time HITL decision.
   - Mandates: only `HOTL_ELIGIBLE` rules (else `MANDATE_NOT_ALLOWED`). Effective
     caps = the ADR caps tightened by `spec.standingLimits`. A request beyond them
     is refused (`MANDATE_LIMITS_DENIED`), not clamped, so the issued mandate equals
     what the human reviewed (lab parity).

## Policy changes

Activating a new policy digest:

- marks `PENDING` and `AUTHORIZED` proposals whose rule changed (by canonical rule
  content) as `SUPERSEDED`;
- revokes `ACTIVE` and `PENDING_APPROVAL` mandates whose rule changed;
- leaves operations and blocks untouched.

Activation requires the `policy_admin` role. In production it also requires a
second policy admin (P1 applies to policy activation as well).

## RBAC generation

For each execution profile, the executor Role is generated from the active policy:

| Action | Rule |
|---|---|
| `scale_deployment` | `patch` `deployments` (named when the target uses `names`, else namespace-wide) |
| `set_deployment_image`, `restore_rollout` | `patch` `deployments` |
| `evict_unhealthy_pod` | `create` `pods/eviction` |
| `set_ingress_backend` | `patch` `ingresses` (named) |
| `propose_git_pr` | none (Git provider credential instead) |

Read access for planning is generated the same way (`get`/`list` on the kinds the
plugins read, never `secrets`). Kubernetes RBAC cannot express label selectors or
field-level limits, so namespace-wide grants remain an outer bound and the executor
plus admission policy enforce the rest (audit S7).

## Open decisions

| ID | Question | Current behavior | Recommendation |
|---|---|---|---|
| D8 | May `evict_unhealthy_pod` run on a GitOps-managed workload? Eviction does not change declared state, so a GitOps controller does not revert it. | Refused (Step 4), matching the lab (`repair_kubernetes.go` refuses GitOps-managed Deployments). The Step 2 draft allowed it. | Allow it, but only for declared owners whose policy opts in, and only after Step 9 parity, so the lab and the new engine change together. |
