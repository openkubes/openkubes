# ADR-Platform-046 amendment · Final access model: Super Admin and Developer

**Date:** 2026-12-26
**Status:** Accepted by founder decision ("Final Simplified Access Model", decisions D1–D6, 2026-12-26). The first
implementation (ok-console #330) is functional, but security release gates remain open for Editor, owner-authorized
full administration and Developer visibility (see "Current enforcement and open security gates", Jira OK-269).
Amends ADR-Platform-046 D-046-4, §4 and §4.1, the two-role amendment and the GitOps-optional amendment where they
limit direct assignments to one namespace and the Viewer preset. Everything else is unchanged.

## Roles and access levels
- **Two product roles:** Super Admin and Developer. The legacy Administrator role stays for compatibility only.
- **Two Kubernetes access levels** for Developer assignments: **Viewer** and **Editor** (the §4 presets, pinned rules,
  no aggregation). They are not Console roles. `ProjectAdmin` is not used.

## Decision
1. **Super Admin.** Sees every registered cluster of the tenant, every namespace including kube-system, all inventory
   kinds and Nodes; manages users, access assignments and credential revocation. Kubernetes administration happens
   through a kubeconfig issued by the Console. With owner-authorized full administration (decision 2), all Super Admins
   of the tenant share **one** Kubernetes identity per cluster (`openkubes-access/ok-super-admin`). Kubernetes audit
   shows that ServiceAccount; which Super Admin was issued which credential is recorded only in the Console audit.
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
6. **Editor escalation boundary** (Pod Security baseline alone is not sufficient). This is the target boundary; the
   first implementation does not yet enforce all of it (open gate 1 below). Editor is granted only where all hold:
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
   ClusterRoles; get/list namespaces. Still no ClusterRoleBindings, no Role/ClusterRole writes, no `escalate`. For the
   writer's own requests, the writer guard enforces labels, names, roleRef, the single subject, protected namespaces and
   the Pod Security condition. For preset RoleBindings written by anyone, the preset guard enforces only protected
   namespaces and the Pod Security condition, and only at create or update time.
8. **Console issuer** may ask `LocalSubjectAccessReview` in every namespace (yes/no about mapped identities only).
9. **No silent elevation at registration.** Registration installs only the read-only Producer. Access components
   (issuer, writer, presets, admission policies, optional Super Admin binding) are a separate, explicit access setup
   by the cluster owner, identical for Pull and Outbound registrations.
10. **Kubeconfig-first.** Workload actions in the Console UI (scale, restart, delete) follow after R1, executed as the
    user's own Kubernetes identity.
11. **Issuer custody across restarts** (founder decision 2026-12-25, OK-269 Q3; ok-console #341). The issuer's and
    writer's latest renewed token (≤1 h, guard-bound) is stored sealed in PostgreSQL. The seed stays read-only and is
    never written back.
    - Key separation: AES-256-GCM under a key derived with HKDF-SHA256 (own info string) from the installation's
      envelope key; the AAD is the row (environment, tenant, cluster, ServiceAccount UID, issuer identity).
    - Atomic replacement: one statement, only ever by a later-expiring token or a new issuer identity.
    - Adoption: at start, and every 30 s while unready, the later-expiring of seed and stored token, after the usual
      check (subject, ServiceAccount UID, API audience, ≤1 h, not expired).
    - Fail closed: a database error, or a missing or rotated key, means nothing stored. A disabled or replaced
      issuer's row is deleted.
    - Never logged, returned by an API or written to evidence.
    - Owner withdrawal is unchanged: a deleted or re-created ServiceAccount has a new UID, so its stored token is
      refused, and removed RBAC applies at once.
    - After an outage longer than the token lifetime, the cluster owner reseeds; the issuer adopts the seed without a
      restart. Until then, revocations stay queued and issued kubeconfigs work until they expire.
12. **Super Admin availability follows the cluster** (OK-269 Q1 follow-ups; ok-console #342). The cluster-admin
    mapping is offered only while a LocalSubjectAccessReview by the issuer shows that Kubernetes still grants
    `ok-super-admin` everything in `kube-system` (cached 10 s). The reconcile queues revocation of Super Admin
    credentials when the switch is off, Kubernetes denies it, or the ServiceAccount UID changed. An unknown answer
    neither offers nor withdraws anything.
13. **One Native Access lifetime policy** (founder decision 2026-12-25; ok-console #345). Kubeconfigs issued for every
    Native Access account, Super Admin and Developer alike, live 600–3600 seconds, default 3600 (`lifetimeSeconds`).
    There are no role-specific policies. `openkubes-access-issuer-guard` enforces the same one-hour maximum on the cluster.
    Clusters set up before #345 keep the earlier 24-hour guard until the cluster owner applies the current access
    setup, so the effective boundary is confirmed by reading back the installed policy.

## Current enforcement and open security gates
Status of the first implementation (ok-console #330). Functional acceptance passed; an independent security assessment
found the gaps below. They are **mandatory release gates** for the affected capabilities (Editor, owner-authorized full
administration, Developer visibility in the Resource Explorer). Tracking: Jira OK-269. The product model above is
unchanged.

What Kubernetes enforces today:
- **Developer-workload guard:** CREATE and UPDATE requests by `ok-dev-*` identities on Pods, Deployments,
  StatefulSets, DaemonSets, ReplicaSets, Jobs, CronJobs, Services and Secrets (ServiceAccount, projected-token audience,
  `externalIPs`, token Secret type). Every such request is also re-checked against the namespace itself: never
  protected, Pod Security `restricted` enforced, so a relabelled namespace is fenced at once (ok-console #343).
  Nothing else.
- **Pod Security `restricted`:** enforced by Kubernetes for every Pod in an Editor namespace. Kubernetes checks the
  Editor precondition only when the RoleBinding is created; afterwards the Console reconcile (every 15 s, only while the
  Console runs) removes Editor from namespaces that no longer qualify.
- **Issuer and writer seeds (ok-console #332):** `openkubes-issuer-token-guard` limits every token for
  `console-issuer` and `console-writer` to exactly the API audience and at most one hour, whoever requests it.
- **Issuer in `openkubes-access` (ok-console #332):** `openkubes-access-issuer-guard` lets the issuer mint only for
  `ok-dev-*` and `ok-super-admin`, with exactly the API audience, at most one hour (decision 13; ok-console #345,
  previously 24 hours), bound to that ServiceAccount's
  anchor Secret (`<serviceaccount>-cred-<32 hex>`; Kubernetes checks the UID). It allows Secrets only as empty
  Opaque anchors of that shape, and never updates. `openkubes-access-no-token-secrets` refuses ServiceAccount token
  Secrets there for every requester. File-mapped (GitOps) Developer ServiceAccounts are named `ok-dev-<name>`
  (ok-console #339), so this guard and the developer-workload guard cover them too.
- **Editor presets (ok-console #332):** PersistentVolumeClaims and Ingresses are read-only. A PVC can claim a
  pre-provisioned PersistentVolume by name, and ingress annotations feed cluster-wide controllers.

Open gates:
1. **Editor isolation (high).**
   - Existing workloads keep their ServiceAccount; Editor can still delete, scale or change the inputs of those
     workloads.
   - Editor can read and mount every Secret in the namespace.
   - Editor can write ConfigMaps, Secrets and Services that other workloads or controllers consume.
   - Scale subresources are not matched by the workload guard.
   - Eligibility (ok-console #343): Editor is skipped where any ServiceAccount of the namespace holds RBAC grants
     (ServiceAccount, `User system:serviceaccount:…` or namespace-group subjects), except owner-listed usable ones.
     This is checked by the reconcile, not by admission.
2. **Issuer enforcement (high).** Implemented (ok-console #332, #339) and qualified locally. The access acceptance
   impersonates the issuer and verifies refusal of unbound tokens, foreign audiences, lifetimes over the guard maximum
   (24 h in the 55/55 run; one hour since #345, and QA's installed policy reads back `<= 3600`), foreign
   ServiceAccounts, anchors with data, foreign Secret names, Secret updates, token Secrets and seeds over 1 h, plus
   the positive controls (QA, 55/55). **Open until Codex has independently qualified it.**
3. **Assignment reconciliation (high).** Implemented (ok-console #344) and qualified locally (evidence
   `ok269-q/cd-live`). Each pass reads back namespace UIDs, the Console RoleBindings and the Console ServiceAccounts
   (UID).
   - A removed or altered RoleBinding is replaced (live: 8 s and 12 s) and audited.
   - A namespace-scoped record never follows a same-name namespace replacement (`namespace-replaced`).
   - Request path: R1 entries and the kubeconfig mapping use a record only in namespaces observed now, and a
     namespace-scoped record only in the namespace instance (UID) it was applied in. Before this fix the request path
     waited for the next reconcile pass, a gap found by the independent qualification of 68c3792. A record from before
     #344 without a namespace UID counts once the reconcile has recorded it. Candidate: ok-console #352 (draft), open
     until Codex has reviewed it.
   - An interrupted create (Pending > 2 min) is rolled back. Live: the extra grant to a shared ServiceAccount was gone
     in 13 s, and the shared ServiceAccount and its other access stayed.
   - Leftovers of this installation's records are swept, UID-confirmed.
   - A ServiceAccount deleted or replaced outside the Console is fenced: R1 and issuance ignore its records at once,
     a replacement and the records' RoleBindings are removed, and the records report `Missing` until a Super Admin
     reassigns. The recorded UID is immutable, so the Console never adopts another instance.
   Still open: withdrawal depends on a running Console, and Codex qualification.
4. **Resource Explorer authorization (high).** Partly addressed (ok-console #332). Three separate mechanisms:
   - Explicit withdrawal in the Console (revoke, or a namespace no longer bound) drops the cached decisions of that
     ServiceAccount at once, and R1 reads assignments fresh on every request.
   - Identity invalidation: cache entries are keyed by ServiceAccount UID, so a re-created ServiceAccount never reuses
     a decision. Disabling an account ends its sessions.
   - An unready issuer (or Gateway) denies even with a warm cache.
   - ServiceAccount-UID currency (ok-console #344): R1 uses a record only while its ServiceAccount is the observed
     instance (10 s window), and no record at all without an observation.
   Still open: RBAC changed outside the Console shows after the ordinary freshness window of up to 10 s, and
   review load at representative sizes is not measured yet.
5. **Qualification** (local QA, evidence `ok269-q`):
   - Live withdrawal of owner-authorized full administration: **passed**. After the owner deletes the binding and
     ServiceAccount, a previously issued kubeconfig is Forbidden at once and Unauthorized after 10 s. Follow-ups:
     availability still reports cluster-admin until a restart, and credentials bound to the deleted ServiceAccount
     still count toward the per-user cap. Both are addressed by ok-console #342 (decision 12); the live re-run needs
     the owner binding removed and re-applied, which is Codex's step.
   - Issuer renewal beyond the original seed lifetime: **passed**. Issuance worked 26 min after the seed expired.
   - Restart recovery after seed expiration: **passed locally** with sealed custody (decision 11, ok-console #341;
     evidence `ok269-q/custody`). Results:
     - Restart after the seed expired: ready from the stored token (S1).
     - Envelope key unavailable: nothing usable, sign-in fails too, the stored row stays untouched (S2). Recovery once
       the key is back (S3).
     - Stored token expired: 503 fail closed, revocation queued (202) and the old kubeconfig still works (S4).
     - Owner reseed without a restart (#340): adopted within 26 s, and the queued revocations took effect, Unauthorized
       5 s later (S5).
     - No JWT in logs, evidence or the table (S6).
     A Helm upgrade is the same process restart with the same database and the persisted `keys.json` (unchanged
     across upgrades, qualified 2026-12-25). Renewal saves asynchronously, so an unpersisted renewal is no durable
     restart checkpoint. A live Helm upgrade with real `accessProfiles` is still open. It covers migration 025, the
     grants, preserved keys, and a real kubectl denial after a queued revocation. It is planned in Codex's combined
     window on the exact candidate; Terminal 1's first attempt is paused with its evidence (`helm-acc-20261225`).
     Open until Codex has independently qualified it.

   Signed-AMR enforcement and federated tenant isolation remain separate qualification requirements.

## Preserved
Kubernetes RBAC as the only authority; server-side, fail-closed enforcement; tenant isolation; pinned presets;
admission guard; audit of every assignment and credential change; revocation reported only when observed.
