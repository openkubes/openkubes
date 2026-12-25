# ADR-Platform-046 amendment · Final access model: Super Admin and Developer

**Date:** 2026-12-26
**Status:** Accepted by founder decision ("Final Simplified Access Model", decisions D1–D6, 2026-12-26).
Amends ADR-Platform-046 D-046-4, §4 and §4.1, the two-role amendment and the GitOps-optional amendment where they
limit direct assignments to one namespace and the Viewer preset. Everything else is unchanged.

## Roles and access levels
- **Two product roles:** Super Admin and Developer. The legacy Administrator role stays for compatibility only.
- **Two Kubernetes access levels** for Developer assignments: **Viewer** and **Editor** (the §4 presets, pinned rules,
  no aggregation). They are not Console roles. `ProjectAdmin` is not used.

## Decision
1. **Super Admin.** Sees every registered cluster of the tenant, every namespace including kube-system, all inventory
   kinds and Nodes; manages users, access assignments and credential revocation. Kubernetes administration happens
   with the Super Admin's own Kubernetes identity through a kubeconfig.
2. **Owner-authorized full administration.** A cluster owner enables full Kubernetes administration for the tenant's
   Super Admins explicitly, with their own credentials, during onboarding or later ("access setup"): it binds
   `cluster-admin` to the Console-managed Super Admin ServiceAccount in `openkubes-access`. The Console never creates
   this binding and its writer can never bind `cluster-admin`. Without it, a Super Admin assigns themselves Editor.
3. **Developer.** Sees only assigned clusters and, in them, the assigned namespaces: a selected list or "all
   namespaces except protected ones". Rows appear only where Kubernetes allows `list` (LSAR/SSAR per namespace and
   kind). The kubeconfig carries exactly the assigned rights. Several assignments per user and cluster may combine
   levels per namespace; RBAC is additive.
4. **Assignments (direct path).** User + cluster + namespaces (list or all) + level. One Console-managed ServiceAccount
   per user and cluster (one kubeconfig); one RoleBinding per namespace to the Viewer or Editor ClusterRole. "All
   namespaces" is reconciled continuously, adding new namespaces and skipping protected ones. Removing access deletes
   the RoleBindings (and the ServiceAccount when none remain); revoking kubeconfigs only invalidates issued tokens.
5. **Protected namespaces** (central, configurable per installation; default: `kube-system`, `kube-public`,
   `kube-node-lease`, `openkubes-*`, `argocd`, `flux-system`, `crossplane-system`, `cert-manager`, the Console
   namespace) are never assignment targets for Developers, at either level.
6. **Editor escalation boundary** (Pod Security baseline alone is not sufficient). Editor is granted only where all hold:
   - the namespace enforces Pod Security **restricted** (checked by the admission guard from the namespace object at
     binding time; the reconcile skips other namespaces and the UI says why);
   - developer-created Pods and workload templates may run only as the namespace `default` ServiceAccount or a
     ServiceAccount the cluster owner lists in the namespace annotation
     `access.openkubes.io/developer-usable-serviceaccounts` (an admission policy cannot read ServiceAccount objects, and
     neither preset can write namespaces); projected tokens for audiences other than the API server default need a
     usable ServiceAccount; Developers may not create ServiceAccount token Secrets; no `spec.externalIPs` on Services
     (validating admission on requests by Console-managed Developer identities);
   - the namespace `default` ServiceAccount (and the namespace's ServiceAccount group) holds no RBAC grants; the
     reconcile skips Editor otherwise (this replaces an `automountServiceAccountToken: false` requirement, which would
     reject ordinary `kubectl create deployment`);
   - the Editor rules contain no RBAC objects, ServiceAccounts, namespaces, exec/attach/port-forward, ephemeral
     containers, CRDs or platform-controller resources (Argo CD, Flux, Crossplane, cert-manager);
   - cluster-owner precondition, stated in access setup: no long-lived ServiceAccount token Secrets in Editor
     namespaces (default since Kubernetes 1.24; cleaned up since 1.29).
   Secrets inside an Editor namespace remain namespace-wide trust (§4).
7. **Console writer** (GitOps-optional amendment, decision 4, widened): create/delete ServiceAccounts in
   `openkubes-access`; create/delete RoleBindings in any non-protected namespace, `bind` only on the Viewer and Editor
   ClusterRoles; get/list namespaces. Still no ClusterRoleBindings, no Role/ClusterRole writes, no `escalate`. The
   admission guard enforces labels, roleRef, subject, protected namespaces and the Pod Security condition whoever writes.
8. **Console issuer** may ask `LocalSubjectAccessReview` in every namespace (yes/no about mapped identities only).
9. **No silent elevation at registration.** Registration installs only the read-only Producer. Access components
   (issuer, writer, presets, admission policies, optional Super Admin binding) are a separate, explicit access setup
   by the cluster owner, identical for Pull and Outbound registrations.
10. **Kubeconfig-first.** Workload actions in the Console UI (scale, restart, delete) follow after R1, executed as the
    user's own Kubernetes identity.

## Preserved
Kubernetes RBAC as the only authority; server-side, fail-closed enforcement; tenant isolation; pinned presets;
admission guard; audit of every assignment and credential change; revocation reported only when observed.
