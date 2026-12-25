# ADR-Platform-046 amendment · GitOps optional: direct and declarative access management

**Date:** 2026-12-25
**Status:** Accepted in principle by the founder (2026-12-25). Approves implementation of the direct write path (I2a) under
the decisions below; each capability is still enabled only after its evidence (open items) is recorded. Amends
ADR-Platform-046 D-046-3, D-046-6, §5, §14 and §16 Decision 3. Everything else in ADR-046, its amendments and the
federated identity contracts is unchanged.

## Context
ADR-046 made Git the only store for access intent and stopped direct mutation (§5 B). The product must work after a
Helm install without Git, Flux or Argo CD. GitOps stays a supported path.

## Decision
1. **One contract, two management paths.** Access assignments use the existing assignment contracts:
   - native issuer mappings;
   - the Local Gateway profile;
   - OIDC subject mappings;
   - the `AccessAssignment` v0alpha1 shape when published.

   They are managed either **directly** (Console, CLI, API) or **declaratively** (GitOps). Both paths share validation,
   R1 authorization, the bounded presets (D-046-4), the target admission guard (§4.1 P1–P3), revocation semantics (§5.2, §8)
   and audit (§10).
2. **Explicit ownership.** Every assignment record has exactly one owner, `console` or `gitops`, recorded on the record and
   on every rendered Kubernetes object (`access.openkubes.io/managed-by`).
   - Direct writes to a GitOps-owned record are refused (409). The GitOps reconciler never writes Console-owned objects.
   - Ownership moves only by an explicit, audited transfer.
   - The same (subject, cluster, namespace) in both sources is a conflict: the GitOps record wins, and the direct record is
     refused and reported.
3. **Persistence:** the direct path reuses the existing Console PostgreSQL (identity/enrollment stores, existing migrations
   and least-privilege roles). There is no new database, service or controller.
4. **Kubernetes writes (replaces the §5 B STOP):** the direct path applies assignments through a bounded per-cluster writer
   identity.
   - It may create and delete only RoleBindings to the three preset ClusterRoles, in namespaces allowed by the admission
     guard, labelled with ownership and assignment ID.
   - No cluster-scope grants, no Role or ClusterRole writes, no `escalate`; `bind` only on the preset ClusterRoles.
   - The admission guard rejects anything else whoever writes it.
   - Without a configured writer, direct management is read-only (inspection still works).
5. **R1 is management-path independent:** enforcement reads the assignment contracts and verifies with Kubernetes
   authorization. It never depends on Git or a controller.
6. **D-046-6 is clarified:** the BFF may hold the bounded writer credential (decision 4) and may ask namespaced
   `LocalSubjectAccessReview` with existing per-cluster credentials (R1). It still holds no general-purpose or cluster-admin
   credential.

## Preserved guarantees
- Kubernetes RBAC stays the only authority (D-046-2).
- Bounded presets and namespace-wide trust semantics (D-046-4, Decisions 4 and 5).
- Admission guard negatives.
- Federated identity mapping and prefixes (§3.1, Decision 7).
- Signed-MFA rules and per-target truth (D-046-7).
- Revocation reported only when observed.
- Audit of every assignment change, with actor, owner and target.

## Consequences
- §14 I2 splits into **I2a direct write path** (writer identity, ownership, Console/CLI/API) and **I2b GitOps PR path**
  (optional).
- Decision 3 becomes "two paths, one contract, explicit ownership".
- Decision 10 (reconciler identity) applies only to I2b.

## Open items for review
- Exact writer RBAC and its negative tests on two disposable clusters.
- CLI surface (reuse the existing BFF API).
- Ownership-transfer procedure.
- Migration of file-based native mappings into Console ownership.
