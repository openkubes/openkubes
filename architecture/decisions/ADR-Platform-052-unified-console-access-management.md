# ADR-Platform-052: Unified Console Access Management

**Date:** 2026-12-30
**Status:** Accepted, under architecture authority delegated by the founder (2026-12-30). This record grants no
implementation, migration or release authorization. Each roadmap phase is enabled only after its qualification
evidence (§12) is recorded.
**Refined:** 2026-12-30, after the founder's direction on this record (decisions F1–F4 below) and the first
implementation milestone (§15).
**Amended:** 2026-12-30, after the founder accepted M1. Console Access and Native Kubernetes Access stay separately
managed (D5 amended, founder direction); `inventory.all` is not derived from assignments (§8); M2 implemented (§15).
**Founder decisions (2026-12-30, after M4):** Console access is Viewer-only (D3 amended); scoped OKAI is deferred as a
mandatory future integration requirement (§8). Federated Super Admin moves to UAM-2 with step-up (§5, §15).
**Release:** UAM-1 ships as Console 1.3.0, a dedicated release not bundled with OK-270 or BYOH (release candidate
prepared 2026-12-30; merge, publication and rollout each need founder approval).
**Amendment (approved by the founder 2026-12-30, with requirements):** UAM-3a, Native Access on every registered
cluster with attended owner onboarding, directory identities bound to provider, issuer and subject, a specified
credential lifecycle, distinct revocation states, a cluster-specific audience and multi-cluster assignments (§16).
Target release: Console 1.4.0 (OK-292); delivered as Console 1.4.1 after the 1.4.0 publication failed (§16.14).
**Tracking:** OK-274 (umbrella), OK-277 (central management)
**Supersedes in part:**
- ADR-Platform-046:
  - D-046-2, for Console views only;
  - D-046-4, the cluster-scope prohibition, for one pinned read-only role;
  - §3.2, group capture;
  - "deletion is future behaviour".
- ADR-Platform-046 amendment "Final access model": decision 3 (rows released by per-user LSAR/SSAR) and decision 7
  (no ClusterRoleBindings).
- ADR-Platform-049 amendment "Default resource inventory": decision 3 (R1 for Console views).
- ADR-Platform-037: INV-037-1 (Local accounts for bootstrap and break-glass only).

**Preserved:**
- ADR-046 standalone installation amendment;
- GitOps-optional amendment (one contract, two paths, explicit ownership);
- protected namespaces, presets, admission guard and Editor boundary;
- tenant isolation;
- ADR-038 sessions;
- ADR-049 data-release rules;
- the v1.2.7 `visibility.all` behaviour.

---

## 1. Context

The primary use case is simple. An administrator:
1. selects a Local or federated (for example Keycloak) user;
2. selects one or more clusters;
3. chooses all namespaces or specific ones;
4. assigns an access role.

The administrator should not need to know about internal permissions, OIDC mapping files, native access profiles or
cluster connectivity.

The shipped model cannot do this:
- **Two disconnected sources of authority.** Local users get permissions from a role in PostgreSQL, managed in the UI.
  Federated users get them from a static subject-mapping Secret: no UI, no audit, and a Console restart for every grant.
- **Visibility coupled to Kubernetes access provisioning.** Console resource visibility (R1) requires a per-user
  Kubernetes principal on the target cluster, verified by LSAR/SSAR. A cluster without the optional access components
  (issuer and writer) can never be assigned. Federated users on remote clusters therefore cannot be given read access
  without per-cluster privileged setup.
- **No scoped cluster-wide read.** Nodes, PersistentVolumes and StorageClasses are visible only with the unrestricted
  `inventory.all`, which also gates Ask OKAI.
- **Asymmetric administration.** Users, assignments and settings can be administered only by Local accounts.
- **Disconnected lifecycle.** Disable does not withdraw assignments, federated users cannot be disabled in the Console,
  deletion does not exist, and there is no group mapping.

**Founder decisions on this record (2026-12-30):**
- **F1.** A federated user entry is created automatically after successful authentication, with no access by default.
- **F2.** Retired identities and historical audit attribution are preserved. Privacy erasure and retention are a separate
  decision.
- **F3.** Migration preserves every existing user's effective permissions. No user is silently downgraded or elevated.
- **F4.** UAM ships in its own release workstream, provisionally Console v1.3.0.

## 2. Decision summary

| # | Decision |
|---|---|
| D1 | **One user directory** in PostgreSQL for Local and federated users. A federated user is recorded at first successful sign-in, with no access, or imported from declarative configuration. |
| D2 | **Two platform roles:** **Super Admin** and **User**, for both identity types. Legacy Local *Administrator* and *Reader* accounts keep their exact effective permissions (F3, §10). |
| D3 | **One access assignment:** user × cluster (one, several or *all clusters*) × namespaces (*all* or a selected list) × access level **Viewer**. It is stored in PostgreSQL, audited, and effective on the next request without a restart. (Amended 2026-12-30, founder decision: Console access is Viewer-only. Viewer and Editor stay the levels of Native Access (D5), unchanged. No Console Editor permission and no write through the Console's own identity.) |
| D4 | **Console resource access is authorized by the Console** from assignments, on observed data the cluster owner already released through the Producer. Per-user Kubernetes SAR is no longer used for Console views. |
| D5 | **Native Kubernetes Access stays a separate assignment, managed independently of Console access** (amended 2026-12-30, founder direction: preserve the separation; the earlier "Allow kubeconfig" switch on a Console access assignment is withdrawn). It is available only on clusters whose owner completed access setup. Kubernetes RBAC stays the only authority for Kubernetes API access. Neither assignment creates, changes or removes the other. |
| D6 | **Cluster-wide read:** an assignment with *all namespaces* includes cluster-scoped resources in the Console. With Kubernetes access, such an assignment (Viewer or Editor) gets one pinned, read-only ClusterRole through a Console-managed ClusterRoleBinding. |
| D7 | **"See all clusters"** (the v1.2.7 `visibility.all` display rows) becomes a per-user option for both identity types, managed in the UI. It never grants resource access. |
| D8 | **Every module uses one authorization function:** role + assignments → `can(user, action, cluster, namespace, kind)`. |
| D9 | **Lifecycle:** Disable and Retire for both identity types. Retire is a tombstone that withdraws assignments and keeps identifiers and audit. |
| D10 | **Groups:** a federated group can hold assignments (later phase). Groups never confer Super Admin. |
| D11 | **Declarative configuration stays supported:** the OIDC subject mapping and future `AccessAssignment` documents. Entries from these sources are owned by them and read-only in the UI. |

## 3. Concepts (the only ones an administrator sees)

- **User.** A Local account or a federated user, shown in one list with a source badge, status and last sign-in.
- **Platform role.** Super Admin (administers the installation) or User (sees only what is assigned).
- **Access assignment** (Console access). Clusters or *All clusters*, namespaces and level.
- **Native Access assignment** (Cluster access, kubeconfig). Managed separately (D5).
- **See all clusters.** Status-only rows for clusters the user is not assigned to.

Internal permissions (`platform.read`, `clusters.read`, `evidence.read`, `inventory.all`, `visibility.all`, …) remain an
implementation detail derived from these concepts (§8). Administrators never edit them.

## 4. Directory (D1)

- **Local users:** `ok_identity.accounts` (existing).
- **Federated users:**
  - a new directory table keyed by `(provider, subject)`, never by email or display name (INV-037-4);
  - it holds a Console UUID, display name, email (display only), state, platform role, the See-all-clusters option,
    owner (`console` or `declarative`), and the first and last sign-in.
- **Recording (F1):**
  - Any user authenticated by the configured OIDC client is recorded at first sign-in with role User and no
    assignments.
  - Without any assignment the sign-in creates no session; the user sees "No access yet". After the first assignment
    the next sign-in creates a session. A subject already listed in the mapping file signs in exactly as before.
  - Authentication is not authority (INV-037-2).
  - Restricting who may authenticate stays the identity provider's job, through client access policy.
  - The directory is capped (10,000 entries, the same as the mapping file). Never-assigned entries are hidden by default.
- **Pre-provisioning:** by exact subject, through the CLI/API and declarative configuration. The UI offers it as an
  advanced option. Assigning by mutable username or email is not supported.

## 5. Platform roles (D2)

- **Super Admin:**
  - everything in the tenant: all clusters, namespaces and kinds;
  - manages users, roles, assignments, settings, registrations and OKAI;
  - for both identity types.
- **Super Admin requirements:**
  - **Possession factor:** Local accounts use TOTP. Federated sessions must present a signed `amr` containing `otp`.
    Without it, the session acts as a User until the next qualifying sign-in.
  - **Fresh authentication** (≤ 15 minutes) for administrative writes. Federated step-up uses
    `prompt=login`/`max_age`.
  - **No self-grant.** Nobody changes their own role or assignments.
  - **Last-Super-Admin guard** across both identity types.
  - **Recovery** stays the attended `kubectl exec … recover` path (standalone amendment).
  - **Groups never confer the role.**
- **User:** nothing beyond their assignments and the See-all-clusters option.

## 6. Access assignments (D3, D6)

| Field | Values |
|---|---|
| User | One user (a group target follows in a later phase) |
| Clusters | One or more clusters, or **All clusters**, which includes clusters registered later |
| Namespaces | **All namespaces**, or a **selected list** |
| Level | **Viewer** (Console access is Viewer-only; Editor is a Native Access level) |

**Console semantics:**
- **Viewer, all namespaces:** every namespaced row on the cluster, including protected namespaces, plus cluster-scoped
  kinds (Nodes, PersistentVolumes, StorageClasses, Namespaces).
- **Viewer, selected namespaces:** rows in those namespaces only, with no cluster-scoped kinds.
- **Changes** (App Catalog install, upgrade, uninstall, and later write actions) are never a Console access level. They
  run as the user's own Kubernetes identity, so the user's Native Access assignment (Viewer or Editor, with the Editor
  boundary and protected namespaces of the final access model) and Kubernetes RBAC decide them (D5).
- **Union:** several assignments combine, with the most permissive scope per namespace.
- **Never released by inventory:** Secrets and ConfigMaps (ADR-049 amendment, decision 2).

**Native Kubernetes Access (a separate assignment, D5):** the existing direct path is reused.
- One Console-managed ServiceAccount per user and cluster.
- RoleBindings to the pinned Viewer or Editor ClusterRoles per namespace. *All namespaces* is reconciled continuously.
- **New:** an assignment (Viewer or Editor) with *all namespaces* additionally gets one ClusterRoleBinding to the pinned
  `openkubes-access-cluster-viewer` ClusterRole.
  - Its rules: get/list/watch on Nodes, Namespaces, PersistentVolumes, StorageClasses, and the namespaced kinds of the
    Viewer preset in all namespaces.
  - Never Secrets, never write verbs.
  - The writer may `bind` only that ClusterRole, and the admission guard rejects any other ClusterRoleBinding.
  - This is the one read-only cluster-scope preset; any other cluster-scope grant still needs a separate decision.
- Removing a Native Access assignment removes its Kubernetes objects and revokes issued kubeconfigs. Console access is
  unchanged, and removing Console access leaves Native Access unchanged.

## 7. Console resource authorization (D4)

- A row is released when **all** hold:
  - the cluster is in the session tenant;
  - the user is Super Admin, **or** an active assignment covers the cluster;
  - for a namespaced row, the assignment covers the namespace;
  - for a cluster-scoped row, an assignment with *all namespaces* covers the cluster.
- **Evaluation:**
  - Server-side, on every request, from PostgreSQL: one indexed read of the user's active assignments, with no cache.
    Changes therefore take effect on the next request: no restart, no new sign-in, and no access-revision counter.
  - The read permissions an assignment implies are derived for that request only and never stored in the session.
    Sessions carry identity and assurance, not authority (INV-038-7).
  - A failed read grants nothing.
  - If a cache is ever introduced, it must be invalidated by a revision incremented in the same transaction as every
    change.
- **Rationale for dropping per-user SAR on Console views:**
  - The Console displays observed state that the cluster owner already chose to release through the Producer's
    read-only, closed-field inventory.
  - Mirroring Kubernetes RBAC per user forced a per-user principal on every cluster, coupled visibility to optional
    privileged setup, and needed issuer LSAR rights.
  - It also left a cache window that allows access after a revoke (OK-269), and made remote clusters unassignable.
  - Kubernetes RBAC stays authoritative wherever Kubernetes is actually accessed: kubeconfig, and Console actions
    executed with the user's identity.
  - The Console shows a user exactly what an administrator assigned to them.
- **Preserved:** fail-closed behaviour (unknown, ambiguous or unavailable state releases nothing); tenant isolation; the
  hidden-target rule; data release rules; bounded responses.

## 8. Authorization function and module matrix (D8)

`can(user, action, target)` is the only decision point. Derived internal permissions remain for contract compatibility:
- `inventory.all` is **not** derived from assignments (amended with M2; tightened at release review). An assignment on
  *all clusters* with *all namespaces* releases exactly what an all-namespaces assignment on each cluster releases:
  every cluster's whole observed view, but no installation-wide totals, placements, Cluster API lifecycle or evidence
  beyond each cluster's observation. It unlocks nothing beyond viewing (no App Catalog lifecycle scope, no
  protected-namespace administration). `inventory.all` stays a Super Admin and mapping-file permission.
- Permissions that only Console access gives a request (`platform.read`, `clusters.read`, `evidence.read`) are honoured
  only where the release filter applies. Routes that check a permission without it (the OIDC kubeconfig and its
  availability, the cluster dry-run) refuse them: Console access never yields a kubeconfig (D5).
- See all clusters opens the same display-only status block as `visibility.all` in the mapping file, for Local and
  federated users.

| Module / action | User (Console access, Viewer) | Super Admin |
|---|---|---|
| Platform Overview | Totals over assigned scope | Tenant |
| Clusters list | Assigned clusters, plus status rows if See all clusters | All |
| Cluster detail, Resource Explorer, Resource Map, Virtual Machines, Evidence, add-on pages | Scope | All |
| Ask OKAI investigation | — (deferred, see below) | All (`inventory.all`, unchanged) |
| OKAI provider settings | — | Yes (fresh MFA) |
| Get kubeconfig | With a Native Access assignment on the cluster (independent of Console access) | Same rule (owner-authorized admin binding unchanged) |
| App Catalog browse | Yes | Yes |
| App Catalog install / upgrade / uninstall | With the user's own Native Access (Kubernetes RBAC decides), as in v1.2.7 | Same rule |
| App Catalog sources | — | Yes |
| GitOps / Skills-as-Code (contract for OK-270) | View in scope; proposing follows Native Access | Approve and apply |
| Register / deregister clusters, access setup status | — | Yes |
| Users, roles, assignments, credentials | — | Yes (fresh MFA, no self-change) |
| Security, platform and session settings | — | Yes (fresh MFA) |

**Scoped OKAI: mandatory future integration requirement (founder decision, 2026-12-30).** Ask OKAI keeps its v1.2.7
authorization (`inventory.all` only) until scoped investigations are integrated with the OKAI workstream. Before OKAI
is opened to any user without `inventory.all`, every data source an investigation reads (inventory, events, metrics,
evidence, model context) must be limited to the user's Console access scope by the same release filter, with negative
tests for out-of-scope clusters, namespaces and kinds. It is delivered with the OKAI workstream, separately from OK-270.

## 9. Kubernetes access readiness (D5)

- **Per-cluster status:** *Ready*, *Not set up* (with the owner's setup instructions) or *Degraded*.
- **No silent elevation** (final access model, decision 9): the owner still runs access setup with their own
  credentials.
- **Target state:** access setup hands its issuer and writer credentials to the Console through a one-time, attended
  enrollment. They are stored sealed in PostgreSQL (existing issuer custody), so no Secret edit or Console restart is
  needed.
- The mechanism is identical for Local, Pull and Outbound clusters. Reachability and audience prerequisites (OK-275) are
  checked and reported per cluster.
- The approved design of states, onboarding, credential lifecycle and audience is §16 (UAM-3a).

## 10. Declarative configuration and migration (D11)

**OIDC subject mapping (`subjects.json`):**
- Still accepted, and still the authority for what it grants.
- Its entries are **not copied** into the database. They are read from configuration and shown as configuration-owned,
  read-only entries. Console assignments for the same subject only add to the mapping's permissions; they never remove
  any.
- Moving an entry to Console ownership is an explicit, audited transfer (GitOps-optional amendment, decision 2), not an
  automatic import. The transfer must preserve the entry's effective permissions exactly (F3), so it is offered only
  where the Console reproduces them (M6, §15). `inventory.all` has no Console access equivalent (§8: it also opens
  Ask OKAI), and settings permissions need federated Super Admin (UAM-2); such entries stay until then. The file can
  be removed once all entries are Console-owned.

**Local roles (F3):**
- Reader, Administrator and Super Admin keep their exact effective permissions. UAM-1 changes no Local role.
- Any later consolidation into Super Admin/User must map each account to equal effective permissions, or ask for an
  explicit founder decision. It must never downgrade or elevate silently.

**Withdrawal safety: a migration or rollback never restores withdrawn access.**
- A revoked assignment is final. The database refuses to change it, so granting again creates a new, audited record.
- Nothing is imported automatically, so no replay can recreate a withdrawn grant.
- Rollback to the previous release ignores the new tables. The only effect is that database-granted access stops
  (fail closed). Rolling forward again shows exactly the assignments that were active, and withdrawn ones stay
  withdrawn.
- The mapping file and existing Cluster access records keep their own lifecycle and are not changed by UAM-1.

**Existing Cluster access records** stay Native Access assignments, unchanged, keeping their ServiceAccount UID
fencing.

**Migrations:**
- Additive. The previous release keeps running on the migrated schema (rollback reverts to the mapping file and the
  previous rules).
- Nothing is dropped until a later release.

## 11. Lifecycle, audit and recovery (D9)

- **Disable** (both identity types):
  - takes effect at the next request;
  - ends sessions;
  - revokes kubeconfigs and Local Gateway credentials;
  - suspends assignments and removes their Kubernetes objects, recording them for restoration;
  - Enable restores them.

  For federated users, Disable blocks sign-in even while the identity provider still accepts the user.
- **Retire:** a tombstone, as specified by the reviewed Local account retirement amendment draft (to be filed with phase UAM-2), extended to federated users. Retired identities and historical audit attribution are preserved (F2); privacy erasure and retention are decided separately.
  - Assignments are withdrawn and secrets scrubbed.
  - Identifiers and names stay reserved.
  - A retired federated subject is not re-created by sign-in until a Super Admin reactivates it.
  - No hard delete exists in the product.
- **Audit:** every directory, role, assignment, option and credential change, with actor, target, before/after and
  owner, in the same transaction as the change, append-only.
- **Recovery: a database recovery never silently restores withdrawn access.** A backup can contain assignments that
  were withdrawn after it was taken. The database therefore carries a recovery fence: the identity of the PostgreSQL
  instance, timeline, database and assignment table on which assignments were last confirmed.
  - A restore, a point-in-time recovery, a failover to a new timeline, or a copy into another instance, database or
    schema no longer matches the fence. Every assignment then stops granting access (fail closed), and the
    administration page says why.
  - A Super Admin reviews the assignments, removes those that must not be active, and resumes. Resuming confirms the
    fence on the current database and is audited. Revocation stays possible while access is paused.
  - The fence is recorded once and is never cleared by a migration replay. The runtime may update it only through the
    audited resume. It cannot insert or delete it.
  - Trade-off: a planned HA failover or a major upgrade by dump and restore also pauses database-granted access until
    a Super Admin resumes. The configuration-mapped subjects and Local accounts are not affected, so an administrator
    can always sign in and resume.
  - The reconciler re-converges Kubernetes objects: missing ones are re-created, and replaced ServiceAccounts are fenced
    and reported (existing UID rule).
  - Declarative sources re-import.

## 12. Qualification (per phase, before enablement)

1. **Authorization truth table:** generated tests over role × scope × kind × module (§8), including negative cases.
2. **HTTP tests per route:** assignment and withdrawal visible on the next request with no restart; Disable ends access
   immediately.
3. **PostgreSQL integration:** migrations, concurrent administrators, audit atomicity, final revocation, and the previous
   image on the new schema.
4. **End to end:** Local, Pull and Outbound clusters on disposable infrastructure, with Local and federated users (with
   MFA), Console access and Native Access assigned and withdrawn independently, and the founder acceptance script.
5. **Security negatives:** cross-tenant access, self-grant, group-to-Super Admin, stale session after Disable, an Editor
   targeting a protected namespace, any ClusterRoleBinding other than the pinned cluster viewer.

## 13. Consequences

- One administration surface for every user. Federated access no longer needs Secret edits or restarts.
- Console access and Kubernetes access are separate, and each is understandable on its own.
- Remote clusters become assignable for Console access as soon as they report observed state.
- **Accepted trade-off:**
  - The Console can show a user observed rows that the user's own Kubernetes identity could not list.
  - This is intentional: Console access is an administrator decision, and Kubernetes access remains Kubernetes'
    decision.
  - Sensitive kinds are never in the inventory.

## 14. Alternatives considered

- **Keep R1 (per-user SAR) and provision access components on every cluster.** Rejected: it couples read visibility to
  privileged per-cluster setup, multiplies principals, keeps the stale-allow window, and blocks clusters whose API the
  Console cannot reach.
- **Keep federated authority in the mapping file and add a UI that edits the Secret.** Rejected: no per-change audit,
  restarts, and a Secret-writing Console.
- **Custom roles and permission editor.** Rejected for now (KISS). Two platform roles, one Console access level
  (Viewer) and the two Native Access levels cover the use case.
- **`clusters.read` implies tenant-wide visibility.** Rejected by the founder (2026-12-30). See all clusters stays
  explicit.

## 15. Implementation milestones

**M1: the founder's original requirement (implemented locally, functionally qualified in a disposable lab, and
accepted by the founder in a personal browser acceptance, 2026-12-30; not released).** User → cluster →
all or selected namespaces → Viewer:
- A Local Super Admin assigns and revokes Console resource access for a Local or federated user on any activated Local,
  Pull or Outbound cluster.
- No Secret edit, no Console restart, no Native Access prerequisite.
- Federated users are recorded at first sign-in (F1).
- Viewer with *all namespaces* releases the cluster's whole observed view, cluster-scoped kinds included. Viewer with
  selected namespaces releases those namespaces only.
- Native Access (Cluster access, kubeconfig) is unchanged and managed separately.
- Storage (migration 033, additive): `ok_console.federated_users`, `ok_console.console_access_grants` (one active grant
  per user and cluster; Revoked is final), the append-only `ok_console.console_access_audit` and the recovery fence
  `ok_console.console_access_fence` (§11).

**M2: clusters (implemented locally and functionally qualified in the lab, 2026-12-30; not released).**
- *All clusters* (D3): one grant covers every activated cluster, including clusters registered later, with no further
  change. It combines with cluster grants (most permissive scope per namespace). Stored as cluster `*` (migration 034,
  additive); a cluster can never be named `*`. All clusters with all namespaces shows every cluster's whole observed view
  without `inventory.all` (§8).
- *See all clusters* (D7): a per-user switch, audited per real change, for Local and federated users. It adds the
  display-only status rows of v1.2.7 `visibility.all` and nothing else. The mapping-file path is unchanged.
- Both are ignored while Console access is paused after a database recovery (§11).
- An M1 build reads an All-clusters grant as a cluster that does not exist (fail closed) and ignores the switch;
  v1.2.7 ignores both tables.

**M4: access per user (implemented locally and functionally qualified in the lab, 2026-12-30; not released).** Users →
Console access lists, for every user, their Cluster access (Native Access, kubeconfig) read-only beside their Console
access, including users with Cluster access only. Cluster access is managed only in its own panel (D5); the summary
follows every change there. A configuration-mapped user is never listed as waiting for access.

**M3 Editor: decided, nothing to build (founder, 2026-12-30).** Console access stays Viewer-only. Native Access keeps
its Viewer and Editor levels. No Console Editor permission, no privileged execution through the Console's own identity.

**M5 scoped OKAI: deferred (founder, 2026-12-30)** as the mandatory future integration requirement in §8. OKAI keeps its
existing restriction to `inventory.all`.

**M6: single sign-on users and the `subjects.json` move (implemented locally and functionally qualified in the lab,
2026-12-30; not released).**
- The Console access panel lists every single sign-on user: source (`subjects.json`, signed in), last sign-in, Console
  access, and for each `subjects.json` entry whether it can move to Console management.
- **Move to Console management** (§10) is offered only when the Console reproduces the entry's effective access
  exactly: the entry grants the platform, cluster and evidence views and nothing more (optionally `visibility.all`),
  lists only this tenant, holds no Native Access (file-declared, Console-owned or Local Gateway, all keyed by the
  mapping identity; unknown blocks), and the user already has Console access, which is not paused.
- The move is one audited transaction (migration 035): it keeps the grants unchanged, switches See all clusters on
  for `visibility.all`, and records the first move. The operator then removes the entry from `subjects.json`, applied at
  the next Console restart as today; until then the entry still applies. Afterwards the user signs in as a
  Console-managed user with the same access.
- Entries with `inventory.all`, settings or registration permissions have no Console access equivalent and stay in
  `subjects.json`, with the reason shown. They move with federated Super Admin (UAM-2). Entries holding Native Access
  move when UAM-3 keys Native Access by the directory entry instead of the mapping identity.

**Federated Super Admin moves to UAM-2.** §5 requires a fresh authentication for every administrative write, and the
federated step-up (`prompt=login`/`max_age`) is UAM-2 scope. Today every administrative surface rechecks a Local
account row, so a federated Super Admin needs the step-up, the last-Super-Admin guard across both identity types and
an actor recheck for federated rows, delivered together. Until then federated administrators stay in `subjects.json`.

**UAM-1 scope after these decisions:** M1, M2, M4 and M6 complete it. Later phases: UAM-2 (Disable and Retire for
federated users, step-up, guards, federated Super Admin), UAM-3 (Native Access everywhere, keyed by the directory
entry; split into UAM-3a and UAM-3b, §16), UAM-4 (groups), UAM-5 (modules, including scoped OKAI).

**Release review (2026-12-30, Console 1.3.0 candidate).** An independent read-only review of the whole UAM-1 change
found no critical or high finding and three medium ones, fixed with a test each that fails without its fix: (1) a session
whose cluster permission came only from Console access could fetch the OIDC kubeconfig of a Pull cluster with a profile
(§8); (2) Resume and Move aborted where the control functions are restricted to the runtime role; (3) All clusters with
all namespaces released the unfiltered snapshot (§8). Recorded as known limitations instead: a volume-snapshot restore of
the same instance keeps the database identity and is not detected by the fence; directory names come from identity
provider claims; the directory lists up to 2,000 single sign-on users.

**UAM-1 consolidated qualification (2026-12-30, same lab, candidate after M6).** M2, M4 and M6 through the Console UI on the
founder-accepted database (migrations 034 and 035): a mapped reader assigned, moved, removed from `subjects.json` and
signed in again with identical clusters, namespaces and status rows; the founder's M1 script again; rollback to the
accepted M1 build (All clusters fails closed) and to the published v1.2.7, then roll-forward to the same state.

**M4 functional qualification (2026-12-30, same lab).** A mapped federated user with Native Access and no Console access,
and users with Console access only, on the Users page; the lab found that a mapped user who has signed in was not
matched (fixed by carrying the Cluster access identity in the view, not by the opaque key).

**M2 functional qualification (2026-12-30, same lab).** Through the Console UI: All clusters with a selected namespace on
Local, Pull and Outbound clusters; extension to all namespaces (the whole installation, still no administration and
no kubeconfig); a fourth cluster registered after the grant, covered with no change; See all clusters on and off for a
federated user (status rows only, no resources or detail); upgrade of the founder-accepted database (grants unchanged);
rollback to the accepted M1 build (an All-clusters grant releases nothing) and roll-forward; the M1 acceptance script
again on M2.

**M1 functional qualification (2026-12-30, disposable lab).** Real Keycloak plus single-node clusters connected as
Local, Pull and Outbound, through the Console UI. Covered: the pending first sign-in, assignment of selected
namespaces, Resource Explorer, Resource Map, Observability and Security Posture, extension to all namespaces,
revocation on the next request, no kubeconfig from Console access, Native Access unchanged, persistence across Console
and PostgreSQL restarts, rollback to the released previous version and roll-forward, and a restore from backup paused
by the recovery fence until a Super Admin reviewed and resumed.

**M1 implementation notes:**
- Unmapped federated users get no session until a grant exists. After the first grant they sign in again; later grant
  changes apply on the next request.
- Restricted users see no metrics. This is the same rule as v1.2.7 Native Access assignments. An assignment on all
  clusters with all namespaces sees them (M2).
- Cluster registration keeps requiring a configuration-mapped subject with `clusters.register`.

**Estimate.** M1, M2, M4 and M6 each took about one engineering session, including tests and lab qualification.

## 16. UAM-3a: Native Access across all clusters (approved 2026-12-30 with requirements)

**Founder target:** a Local or federated user → one or more clusters → all eligible or selected namespaces → Viewer or
Editor, on every registered cluster. UAM-1 left Native Access unchanged, so a cluster appears in Cluster access only
when an operator has edited the access-profile Secret and restarted the Console. Federated users qualify only as
`subjects.json` entries. This section is the smallest change that closes that gap. It reuses the final access model
unchanged:
- the owner-applied access setup;
- the issuer, the bounded writer and the presets;
- the admission guards;
- the protected namespaces and the Editor boundary;
- the namespace-UID and ServiceAccount-UID fences;
- issuance of at most one hour, revocation and issuer custody.

Kubernetes RBAC stays the authority. Console access and Native Access stay separate: neither grants, changes or
removes the other.

### 16.1 Decision record

On 2026-12-30 the founder approved D1–D8 (§16.10) for Console 1.4.0, subject to these requirements:
1. Federated identities are bound to the provider, the issuer and the immutable subject. Email and username are never
   authorization keys (§16.4).
2. The credential lifecycle is fully specified before onboarding is implemented: renewal, expiration, rotation,
   recovery, revocation and failure handling. One-hour bootstrap credentials must not leave an unresolved operational
   dependency (§16.5).
3. Requested, pending and confirmed revocation stay distinct, in particular while a cluster is unreachable. Revocation
   is never reported as successful without evidence (§16.6).
4. The Editor security boundaries are preserved. The implications of namespace-wide Secret access and of controller
   input modification are documented (§16.7).
5. Existing Native Access profiles and assignments stay compatible (§16.8).
6. OK-269 and OK-275 are qualified before Native Access is enabled on any further production cluster (§16.11).
7. The independent qualification covers the exact release candidate.

### 16.2 Readiness

- Cluster access lists every activated cluster: the Local Cluster, and active Pull and Outbound enrollments.
- States: *Ready*, *Not set up*, *Waiting for approval* or *Degraded*. A Degraded cluster shows its reason: issuer or
  writer credentials missing, expired, invalid or rejected; API server unreachable or not trusted from the Console;
  renewal failing; audience or cluster UID mismatch; registration inactive; or access-setup drift.
- Each non-Ready state shows the next action: set up, renew credentials, approve, the exact egress the operator must
  allow (the Console never changes network policy), or a cluster-owner action.
- Each cluster has exactly one credential source: Console-managed (onboarded) or the existing profile file, which
  stays supported for declarative installations (D8).

### 16.3 Attended onboarding (owner-authorized; no Secret edit, no restart)

1. A Local Super Admin, with a fresh authentication, starts onboarding for one cluster. The Console issues a
   single-use code bound to the cluster, its pinned UID and its enrollment (or the Local pin). The code is valid for 30
   minutes and is stored only as a hash.
2. The cluster owner runs a reviewable `kubectl` and `curl` script with their own cluster-admin credential, which the
   Console never holds. It:
   - applies the access setup;
   - creates one-hour tokens for the issuer and the writer, with the cluster's audience;
   - submits them with the ServiceAccount UIDs, the API server, its CA and the audience.
3. The Console refuses the submission, storing nothing, unless all of these hold:
   - the code is valid and is consumed atomically;
   - the token claims match exactly: subject, ServiceAccount UID, one audience, at most one hour, and at least 45
     minutes remaining;
   - each token authenticates (`SelfSubjectReview`) over the submitted CA;
   - the cluster's `kube-system` UID equals the registered cluster's pin;
   - negative access reviews show that neither identity holds more than the access setup grants (no silent elevation).
4. A Super Admin reviews the fingerprints and approves with a fresh authentication. A submission that is not approved
   within 30 minutes is discarded.
5. Approval activates the cluster only after both identities have renewed once (§16.5). Activation stores the profile
   in PostgreSQL and seals the renewed tokens in the existing issuer custody. The issuer and the writer start without
   a restart.
6. *Renew* repeats the flow with a renewal code. Changed ServiceAccount UIDs, API server, CA or audience are a
   rotation and need approval as a change (§16.5).
7. *Disable Native Access* follows §16.6.

### 16.4 Directory identities

- Native Access accepts enabled Local accounts, active directory entries and `subjects.json` entries.
- A federated record stores the identity provider's immutable subject as three values: the configured provider ID,
  the configured OIDC issuer URL, and the `sub` claim. Display name, email and username are never stored as keys and
  never compared.
- A record is keyed by the Console identity the subject signs in as: its `subjects.json` identity if one exists,
  otherwise its directory entry. It matches a session only when the session's provider and subject are equal, the
  configured issuer is the record's issuer, and the directory entry (if any) is Active. A changed issuer matches
  nothing.
- A new assignment for a subject that already holds a live record on the cluster reuses that record's identity and
  ServiceAccount: one kubeconfig identity per person and cluster.
- **One ServiceAccount per person** (independent qualification B1). A subject-bound record's ServiceAccount name is
  derived from the subject, never from the Console identity. An identity's live records on a cluster belong to one
  subject: if a `subjects.json` identity is pointed at another person while the earlier person still holds live
  records there, a new assignment is refused (`IDENTITY_REASSIGNED`) and access never moves. Migration 036 enforces
  the same in PostgreSQL: a live ServiceAccount never spans two subjects.
- Records created before UAM-3a carry no subject. They keep their identity and ServiceAccount and match by identity,
  exactly as before: no re-keying. At the first UAM-3a assignment of that identity on the cluster they are bound to
  the assigned person's subject (set once, audited `AssignmentReconciled`), so they never follow a re-pointed entry
  afterwards.
- A directory user must have signed in once (the directory entry must exist) before they can be assigned.
- A directory user with Native Access but no Console access signs in to a session that holds only
  `native.kubeconfig` (D1). It lists and downloads their own kubeconfigs and releases no Console resource. A database
  paused by the recovery fence admits neither kind of session.

### 16.5 Credential lifecycle

Credentials of one onboarded cluster:

| Credential | Held by | Lifetime | Stored |
|---|---|---|---|
| Onboarding or renewal code | Super Admin → owner | 30 min, single use | hash only |
| Bootstrap tokens (issuer, writer) | owner script → Console | ≤ 1 h, ≥ 45 min left at submission | Console memory only, never stored |
| Issuer and writer tokens | Console | ≤ 1 h, renewed by the cluster | issuer custody (sealed, AAD-bound) |
| User kubeconfig tokens | user | ≤ 1 h, bound to an anchor Secret | never; only grant and anchor metadata |

- **Renewal.** Each of the issuer and the writer renews itself with a TokenRequest for its own ServiceAccount at 2/3
  of its token's lifetime. It retries until the token expires. Each renewed token is sealed in custody, and a stored
  token is only ever replaced by one that expires later.
- **Bootstrap tokens.** The owner's tokens are held in the Console's memory, never in the database, a log or the
  audit. The database keeps only the non-secret submission (API server, CA, audience, ServiceAccount UIDs, checks).
  The submission must be approved within 30 minutes and before the tokens have less than 10 minutes left. A Console
  restart discards the tokens: the request then shows *submission lost* and the flow starts again. This is the reason
  Native Access requires one Console replica.
- **Activation without bootstrap dependency.** Approval first renews both identities from their bootstrap tokens. Only
  if both renewals succeed is the cluster activated with the renewed tokens. The bootstrap tokens are then discarded
  and never used again. If a renewal fails, nothing is activated, the reason is shown, and the owner repeats the flow.
  From activation on, the cluster depends only on the Console's own renewals.
- **Expiration.** An identity whose renewals fail until its token expires is *Degraded: credentials expired*, with the
  cause (unreachable, untrusted, rejected or failed). This happens when the Console is stopped, or the cluster is
  unreachable, for longer than the remaining lifetime, at most about 20 minutes after the last renewal. Then:
  - issuance stops and every Kubernetes decision for the cluster denies (fail closed);
  - removal requests stay pending (§16.6);
  - kubeconfigs issued earlier keep working until their own expiry.
  Recovery is *Renew* (§16.3, step 6). There is no long-lived credential to fall back on, by design.
- **Rotation.** Renew with new ServiceAccount UIDs (the owner re-created the identities), a new API server, a new CA
  or a new audience shows the fingerprint differences. It needs a Super Admin approval with fresh authentication. On
  approval the old issuer and writer stop and the new ones start. User ServiceAccounts and their records are not
  affected; their UID fences still apply.
- **Recovery.**
  - A restart, upgrade or rollback within the token lifetime restores the issuer and the writer from custody.
  - A longer outage, a lost or changed envelope key, or a database restored from backup leaves the credentials
    expired or unreadable. A restored database also trips the recovery fence. The cluster is Degraded until *Renew*.
- **Revocation of the Console's own credentials.** The owner deletes the issuer or writer ServiceAccount, which
  invalidates every token of that identity at once. The cluster turns Degraded (credentials rejected). User kubeconfig
  tokens belong to the user ServiceAccounts and are revoked separately (§16.6).
- **Failure handling.** Every failure is classified and shown in readiness. No failure grants more, issues a
  kubeconfig, or reports a revocation as done:
  - missing, expired, invalid or rejected credentials;
  - unreachable, untrusted, renewal failed;
  - UID mismatch, inactive registration.

### 16.6 Revocation: requested, pending, confirmed

| State | Meaning | Shown as |
|---|---|---|
| Requested | Durable record with actor and time (assignment `Revoking`, kubeconfig `RevokePending`). The Console stops granting at once: R1 and issuance no longer count it. | Removal requested |
| Pending | Kubernetes removal not confirmed yet, with the reason: writer not ready, cluster unreachable, or deletion unconfirmed. Kubeconfigs issued earlier remain valid until expiry (≤ 1 h) or until the owner deletes the ServiceAccount. | Removal requested, not confirmed, with the reason and the owner command |
| Confirmed | Every object observed absent (UID-scoped deletes answer NotFound): RoleBindings and, when no other record holds it, the ServiceAccount; for a kubeconfig, its anchor Secret. | Removed (assignment `Revoked`, kubeconfig `Revoked`) |

- Remove access records the request first, then deletes what it can. It reports *Removed* only on confirmation. A
  missing or unready writer no longer refuses the request.
- The reconcile completes pending requests whenever the cluster's writer is ready.
- A kubeconfig whose anchor UID is unknown becomes `CleanupRequired` and is never reported as revoked.
- *Disable Native Access* requests revocation of every assignment and kubeconfig on the cluster and stops issuance at
  once. It keeps the writer and issuer only to confirm removals. The cluster is reported *Disabled* once every removal
  is confirmed; until then it is *Disable pending*, with the open items. The owner can always cut access at once by
  deleting namespace `openkubes-access` and the access setup.
- **Super Admin withdrawal** (OK-269). Full administration is a separate ServiceAccount (`ok-super-admin`, bound to
  `cluster-admin` only where the owner enabled it). Its kubeconfigs are withdrawn (queued `RevokePending`, anchors
  deleted, tokens dead) when the account leaves Super Admin or is deactivated, when the cluster's switch is off
  (Renew with full administration off: the owner's script deletes the binding and the ServiceAccount, and the
  Console refuses a submission while either exists), or when the owner deletes the ServiceAccount. Kubeconfigs of
  the person's ordinary assignments are not touched.
- Removing one of a person's records while another live record on the cluster keeps the same ServiceAccount
  removes only that record's RoleBindings; the kubeconfigs keep the remaining rights.
- One Console process holds the owner's bootstrap tokens and the Console-managed profile set: wherever
  Console-managed Native Access is possible, the chart runs one replica with the Recreate strategy
  (independent qualification M1).

### 16.7 Editor boundary and its implications

The Editor preset and its guards are unchanged:
- namespaced write on workloads, Services, ConfigMaps, Secrets, Jobs and HPAs;
- never RBAC, ServiceAccounts, namespaces, CRDs or cluster scope;
- only in namespaces that enforce Pod Security `restricted` and where no ServiceAccount holds grants;
- never in protected namespaces;
- no ServiceAccount-token Secrets.

It implies, and the documentation states:
- **Secrets.** An Editor can read, create, change and delete every Secret in its namespaces, and can mount any of them
  into a Pod. Every credential stored there, such as application passwords, TLS keys and pull secrets, is disclosed to
  that Editor. Viewers cannot read Secrets.
- **Controller inputs.** An Editor can change objects that other controllers act on: ConfigMaps, Secrets, Deployments
  and Services that an operator, a GitOps reconciler or a mesh reads. A controller with wider privileges may then act
  on Editor-chosen input. The guards keep the Editor's own Pods unprivileged; they cannot vet what a controller does
  with its inputs.
- Editor is therefore namespace-wide trust: grant it only to people trusted with everything in that namespace. Keep
  namespaces that feed privileged controllers protected, or Viewer-only.

### 16.8 Backward compatibility

- Profile files keep working unchanged (D8). ok-infra's Local profile stays file-based.
- Assignments created before UAM-3a match by identity, unchanged. Federated records created from 1.4.0 on also carry
  the subject.
- Migration 036 is additive. A 1.3.0 Console on the 1.4.0 schema:
  - ignores the subject columns;
  - treats `Revoking` as not effective but never completes it, so the 1.4.0 reconcile completes it after a
    re-upgrade;
  - ignores Console-managed profiles;
  - does not admit Native-only sessions.
- API: the assignment list adds readiness, subject-bound flags and assignable federated users. Remove access returns
  `requested` and `pending` instead of 503 `WRITER_NOT_READY`.

### 16.9 Cluster-specific audience (OK-275) and multi-cluster assignments

- Each cluster profile carries exactly one audience: the API server's own, read by the owner script and confirmed by
  the owner. It is bound to the cluster UID, API endpoint, CA, tenant and enrollment or Local pin.
- The issuer admission guards, the onboarding check, renewal, issuance and kubeconfig generation all enforce the same
  value. Stale, multiple, missing or foreign audiences are refused. No control-plane change.
- One assignment names one or more clusters explicitly, with *all eligible namespaces* or selected namespaces, at
  Viewer or Editor. It is stored and applied as one independent record set per cluster, and the result is reported
  per cluster: applied, skipped (with its reason) or failed. There is no cross-cluster atomicity and no standing
  future-cluster grant (D5).

### 16.10 Approved decisions

- **D1:** Native-only users get sessions limited to their own Cluster access.
- **D2:** the identity provider's subject (provider, issuer, subject) is the Native Access key; existing records keep
  matching.
- **D3:** onboarding by owner script with a single-use 30-minute code, then Super Admin approval with fresh
  authentication.
- **D4:** the writer may read its own access-setup objects by name (read-only) for drift detection.
- **D5:** multi-cluster assignments name explicit clusters only.
- **D6:** direct API reachability is required for the Console and for users. An Outbound proxy is a follow-up.
- **D7:** release as Console 1.4.0. The read-only cluster-scope preset of §6 follows as UAM-3b.
- **D8:** profile files stay supported, one credential source per cluster.

### 16.11 Security gates before any further production cluster

- OK-269 findings 1–4 stay remediated and are re-qualified on the exact 1.4.0 candidate, together with Super Admin
  withdrawal, renewal beyond the first token, and restart and upgrade recovery.
- OK-275 is delivered and qualified with a non-default audience.
- The Editor implications (§16.7) need the founder's explicit acceptance.
- The complete workflow is qualified in an isolated lab:
  - disposable Local, Pull and Outbound clusters and a real identity provider;
  - every onboarding refusal case;
  - Local and directory-only federated users at Viewer and Editor across several clusters;
  - protected namespaces and Pod Security;
  - every revocation path, including an unreachable cluster;
  - separation from Console access;
  - restart, upgrade, rollback and the recovery fence.
- An independent qualification of the exact candidate follows the lab. Merge, publication, rollout and each
  production cluster's onboarding need separate founder approval.

### 16.12 Qualification record (2026-12-30)

Final candidate: Console 1.4.0 at ok-console commit `56369e0` (branch `console/uam-3a`, not merged or published).
Evidence: the sealed UAM-3a final qualification record in the program evidence store.

- **Independent qualification** (an independent agent outside this workstream):
  - `5fe4b5a`: NO-GO. B1 blocker: after a `subjects.json` identity was re-pointed, two people could share one
    ServiceAccount. M1: the chart did not guarantee a single Console process. M2: Renew could not withdraw full
    administration. Plus minors.
  - `b93c331`: GO with conditions.
  - `8f566d5`: GO.
  - `56369e0`: GO.
- **Corrections** after the review: B1 (§16.4), M1 and M2 (§16.6), minors m2–m8.
- **Two lab findings, both fixed before the final candidate:**
  - after an outage longer than the token lifetime, readiness said *credentials missing* instead of *expired*;
  - the browser Renew form did not offer the full-administration switch.
- **Lab** (disposable Local, Pull and Outbound k3s clusters and Keycloak; all on the final candidate unless noted):
  - expiry after an outage longer than the renewal window: all managed clusters *Degraded, credentials expired*;
    no kubeconfig; a removal requested during the outage stays pending. Expiry and the three Renews ran on
    `0e46631`; the code paths are identical in `56369e0`;
  - Renew of every managed cluster (also browser-driven); the pending removal is confirmed after Renew;
  - OK-269: Super Admin withdrawal through a role change (within 60 s) and through Renew with full administration
    off (binding and ServiceAccount removed, earlier kubeconfig dead, no new one);
  - Keycloak username and email change: the renamed person keeps their access. A new person with the old username
    and email gets no session, no Native Access and no kubeconfig, and the records stay bound to the subject;
  - OK-275: the cluster-specific audience is kept on Renew; a wrong audience is refused by the script before
    anything is applied;
  - removal while a cluster is unreachable: requested, never reported removed; confirmed once the cluster is back;
  - restart, rollback to 1.3.0 (migrations replay; Console-managed clusters closed, profile files work), forward;
  - one Console process: Recreate, one replica.
- **Tests:**
  - fresh-database PostgreSQL suite: 330 passed, 3 skipped;
  - the non-PostgreSQL suite fails no test that the unchanged 1.3.0 baseline passes, in four reproducible runs;
  - migration replay on a real 1.3.0 database: upgrade, replay, rollback, forward, and the pending removal survives.
- **Accepted residuals, recorded in the release-readiness report:**
  - records created before 1.4.0 are bound at their first 1.4.0 assignment (remove an earlier re-pointed entry's
    access first);
  - the 036 subject trigger stays active after a rollback;
  - the chart uses Recreate for every Local-identity installation;
  - submission verification still runs inside the code transaction;
  - drift is checked at each submission, not continuously;
  - UI notes E1–E3.
- **Founder acceptance (2026-12-30):** the Editor implications (§16.7) within the qualified namespace boundaries, the
  single-replica architecture, the Recreate strategy and the temporary upgrade interruption. Personal browser
  acceptance is pending. Merge, publication, rollout and each production cluster's onboarding need separate founder
  approval.

### 16.13 Release preparation: mandatory upgrade preflight (2026-12-30)

1.3.0 recorded no one who signed in as a `subjects.json` entry (its sign-in audit holds no subject, and its sessions
are sealed). So no automatic check can tell whether an entry was pointed at another person after its access was
granted. 1.4.0 binds that access to whoever the entry names at its first 1.4.0 assignment (§16.4). The founder made
an upgrade preflight mandatory instead of changing product behaviour:

- The chart ships `files/upgrade/preflight-1.4.0.sh` (read-only). It checks one Console process (replicas and any
  HorizontalPodAutoscaler, when Console-managed Native Access will be on). Inside the running Console container it
  lists single sign-on Native Access without a subject: per `subjects.json` entry with the subject the entry names now
  (review), entries several subjects sign in as, access whose entry is gone, and removals still in progress. Directory
  users are already tied to their subject. It uses the installed Console's own database connection rules.
- The Deployment template refuses an upgrade from Console 1.3.0 or earlier until `upgrade.preflight` is `"1.4.0"`. It
  uses `lookup` on the release's own Deployment version label. The guard runs when Helm renders against the cluster.
  Roll forward with `helm upgrade`, not `helm rollback` to a 1.4.0 revision. Template-only pipelines must run the
  preflight themselves.
- The preflight is a snapshot: no grants or `subjects.json` changes between the preflight and the upgrade.
- Product runtime code is unchanged from the qualified `56369e0`. The final candidate adds only the chart guard,
  the preflight, docs and tests. The independent reviewer found conditions (rollback and template-only paths, an
  argument loop, the permission list, an entry named like a directory identity, the connection rules), all closed;
  final verdict GO. The preflight was run against a real 1.3.0 database and in the lab against a 1.3.0 release.
  The guard was exercised in the lab: refused without the acknowledgement, upgraded with it, and 1.4.x needs none.

### 16.14 Delivery release: Console 1.4.1 (2026-12-31)

**1.4.0 failed publication.** It is not a supported release:
- The founder signed and pushed `console-v1.4.0` (on ok-console `a80c78a`). Its publication failed the vulnerability
  gate: GHSA-2xrw-5p2q-h55j (js-yaml before 4.3.3, HIGH, availability) was published hours before the tag.
- The release workflow of the time pushed the image before scanning it. So an unsigned 1.4.0 image became public, and
  no 1.4.0 chart was published.
- The signed tag stays as it is.

**1.4.1 contains UAM-3a unchanged.** It differs from 1.4.0 in two things:
- js-yaml 4.3.3. App Catalog is the only runtime user of js-yaml.
- A gate-first release workflow. Every platform of the image is scanned before anything is public, and exactly the
  scanned image is signed, pinned by the chart and tagged.

The upgrade preflight keeps its name and its acknowledgement value `1.4.0` (§16.13). The value marks the boundary
1.3.0 → 1.4.x, not the version installed.

### 16.15 UAM-3b: cluster-wide read for All-namespaces assignments (2026-12-31)

A requirements reconciliation found that an All-namespaces assignment did not give the cluster-wide read the original
requirement named (`kubectl get pods -A`, namespaces, nodes). The founder approved completing the deferred UAM-3b
(D7) for Console 1.5.0 with the existing mechanism, no new user-facing role and no redesign:

- **Scope.** Every All-namespaces assignment, Viewer or Editor, Local or OIDC, gets read-only access across the
  cluster through one Console-managed ClusterRoleBinding to the fixed ClusterRole `openkubes-access-cluster-viewer`.
  Namespace-scoped Viewer and Editor behaviour is unchanged, and writing stays limited to qualifying namespaces.
- **Option 2, narrowed.** The cluster viewer excludes Secrets, ConfigMaps, pod logs and (founder decision after the
  qualification) KubeVirt VirtualMachines, whose cloud-init user data often carries credentials. It adds namespaces,
  nodes, PersistentVolumes and StorageClasses to the Viewer kinds. The excluded kinds stay readable only through the
  namespace presets in eligible namespaces.
- **RBAC limitation.** Kubernetes RBAC grants whole objects and cannot hide fields. Pod and workload specifications,
  including literal environment values, stay readable cluster-wide for all-namespaces assignments, protected
  namespaces included; `kubectl get pods -A` is the requirement. Credentials belong in Secrets, and all namespaces is
  for people who may see every workload specification. The access setup documentation says so.
- **Writer guard.** The writer may create and delete only ClusterRoleBindings that bind its own ServiceAccounts to
  the cluster viewer. Updates are refused, and RoleBindings may still reference only the presets. A cluster reports
  cluster read as Ready only while the ClusterRole and the writer guard are exactly as rendered. Otherwise the binding
  is skipped with a reason (setup update required, changed, or unknown).
- **Lifecycle.** The ClusterRoleBinding follows the RoleBinding lifecycle: readback, repair, sweep of attributable
  bindings, rollback, confirmed removal and the ServiceAccount fence. A removal is never reported complete without
  Kubernetes confirming it, and no kubeconfig is issued while a leftover Console binding of the ServiceAccount exists.
- **OK-294 adjusted.** Viewer for all namespaces is valid on a Ready cluster with no bindable namespace. Editor for all
  namespaces on a Ready cluster with no Editor namespace is refused.
- **Assignment form.** "All ready clusters" may be selected. Console access and Native Access stay separate
  assignments; a combined form is deferred.
- **Upgrade.** Console-managed clusters receive the new access setup by Renew; profile-file clusters by the owner
  applying the access setup. Until then, access is unchanged and the Console asks for the setup update.
- **Rollback acceptance gate.** Console 1.4.x does not know these bindings and leaves them in place. A binding then
  keeps granting cluster read after its assignment is removed, and a person assigned again later receives it back
  (same ServiceAccount name); both were reproduced in the lab. A rollback below 1.5.0 is accepted only after a gated
  owner procedure: freeze assignment changes, roll back, delete the Console-managed ClusterRoleBindings on each
  cluster (label `access.openkubes.io/managed-by=console`), verify none is left and no Console ServiceAccount can list
  pods across namespaces, then lift the freeze. The deletion follows the rollback because a running 1.5.0 re-creates
  the bindings of live assignments. The release notes must carry the gate.
- **Can the existing mechanism prevent an unsafe rollback? Not completely.** `helm rollback` replays the stored
  manifests and hooks of the earlier revision, and `helm upgrade` to an earlier chart renders that chart: a 1.5.0
  chart guard or hook runs on neither path (the 1.4.0 preflight guard works only forward). Released 1.4.x code cannot
  change. Kubernetes garbage collection cannot tie a cluster-scoped binding to a namespaced ServiceAccount. The writer
  guard stays on the clusters after a rollback, and a guard rule taking the Console bindings as parameters could
  refuse re-creating a ServiceAccount that a leftover binding names; but 1.4.x keeps a person's ServiceAccount while
  another of their records remains, so that path would stay open, and the rule would be new admission logic. The gated
  owner procedure is therefore the control.
- **Qualification.** The candidate passed an independent review (fixes applied) and an isolated lab qualification on
  real Kubernetes API servers: both upgrade paths, the writer guard's negative cases, a 16-case acceptance matrix,
  parity with kubectl, lifecycle, rollback and roll-forward, and the UI. The VirtualMachine exclusion and the rollback
  gate were requalified on the amended candidate, with VirtualMachine objects present. Full Cluster Administration
  stays on hold.
  Merge, publication and each production rollout need separate founder approval.
