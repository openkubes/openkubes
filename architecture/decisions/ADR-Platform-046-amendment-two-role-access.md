# ADR-Platform-046 amendment · Two-role Kubernetes access: native OIDC Super Admin, native bound-token Developer

**Date:** 2026-12-21
**Status:**
- The owner approved the target architecture in principle on 2026-12-21.
- Codex agreed in its independent review ([#615](https://github.com/openkubes/openkubes/pull/615), [#614](https://github.com/openkubes/openkubes/pull/614)).
- **Console implementation, production adoption and Gateway retirement are not approved.**
- **Owner personal acceptance on E1, 2026-12-21:**
  - **Complete and passed:** the Developer path (stock kubectl, isolation, revocation), Super Admin OIDC login with MFA, and the Super Admin RBAC lifecycle (binding activated and removed by Codex, denial confirmed).
  - **Negative MFA:** invalid and empty OTP submissions were rejected. A fresh password + OTP login then returned the expected identity and group, and `get nodes` was Forbidden without a binding.
- **E1 stays available** for Console development and integration testing. Fixture cleanup is deferred.

**Tracking:** [OK-214](https://kubernauts.atlassian.net/browse/OK-214)

**Evidence:**
- E1 qualification on Hetzner (OK-VM + BYOH v1.2.0, Kubernetes v1.36.6, Cilium, Keycloak 26.6.4).
- Procedures and measurements: [pilot exception](ADR-Platform-046-pilot-two-role-oidc.md), [evaluation](ADR-Platform-046-evaluation-developer-kubeconfig.md).
- Restricted receipts are in Engineering Evidence.

## Decision

| Role | Access path | Authority |
|---|---|---|
| **Super Admin** | Native API-server OIDC with kubelogin. The API server **requires a signed `amr` claim containing `otp`**, produced by a dedicated Keycloak flow (password + OTP, no SSO shortcut) bound only to the cluster's client. | A platform-admin ClusterRoleBinding for the admin group. |
| **Developer** | **Stock kubectl, no plugin.** A ServiceAccount token from the TokenRequest API, bound to a per-credential anchor Secret, used directly against a **reachable private Kubernetes API**. The Console only issues and revokes. | A per-Developer RoleBinding in their own namespace, managed declaratively by the platform admin. |
| **Mediated access** | The existing Access Gateway (OK-258/OK-261) is **retained unchanged** for clusters without a direct API path. | Unchanged. |

**Native RBAC stays authoritative (D-046-2).** Direct issuance is disabled until the cluster owner enables it on an existing enrollment. Registration and observation alone confer no issuance authority. Use the approved cluster UID, private API endpoint and CA, and the platform administrator's Console account-to-ServiceAccount mapping. The issuer and the Developer workstation each need a trusted private API path. The default issued Developer lifetime is eight hours.

D-046-6 is narrowed for this path. The Console holds a per-cluster **issuer** identity. It can create and delete anchors in `openkubes-access` and mint tokens for the named, pre-provisioned Developer ServiceAccounts. It has no RBAC writes, no ServiceAccount lifecycle and no Secret reads. Two ValidatingAdmissionPolicies constrain issuer writes:
- only empty, correctly named anchors;
- only Secret- and UID-bound tokens for the requesting Developer's own anchor, API audience only, ≤24 h.

A separate ValidatingAdmissionPolicy limits Developer workloads to token-free Pods on the reviewed images.

## Native Access Enablement

Native access is an optional post-provisioning capability for explicitly enabled existing cluster enrollments. OpenKubes v1.2.0 provisioning and lifecycle are independent of Console UAM. This implementation changes neither OK CLI nor BYOH provisioning, CAPI templates or the v1.2.0 release.

- **Before enabling native issuance:** verify the existing cluster enforces `--service-account-max-token-expiration=24h` and `--service-account-extend-token-expiration=false`. The E1 pre-change samples still held their previously issued extended credentials. For an existing cluster, account for outstanding tokens while mounted credentials rotate or are replaced.
- **The Super Admin `AuthenticationConfiguration`** with the MFA claim rule, the `azp` rule and the `system:` guards.
- **Cluster policy:** the platform administrator installs reviewed namespace policy, issuer and Developer RBAC, default-deny and Fail/Deny admission policies for each enabled cluster. The manifests under `platform/access/pilot-byoh/` are E1 qualification fixtures with pilot identities and images.
- **System workload restarts:** never restart `cilium` and `kube-proxy` together, or configure Cilium with a direct API endpoint.

E1 observed natural projected-token rotation on all seven sampled system Pods across both nodes (17:08:12–17:12:00 UTC). The same Pod UIDs stayed Ready and received new 3607-second tokens without a restart during the observation. Their container IDs and restart counts matched the baseline. Renewal occurred about 48–49 minutes after the preceding issue time. The restricted evidence is in Engineering Evidence.

## Revocation semantics

- **Individual credential:** the Console deletes the credential's anchor by UID. The E1 API returned 401 to new requests in about 7–10 s after deletion. This is measured cache behavior, not an instantaneous cutoff.
- **Self-service revoke-all:** the Console commits durable intent and audit, serializes with issuance for that account and cluster, and reconciles **every tracked anchor by UID**. Completion is reported only after Kubernetes confirms it.
- **Emergency revoke-all:** the **platform administrator** contains issuance first (see *Containment*), then deletes the compromised Developer ServiceAccount UID. New requests get 401 within about 1–10 s across runs. Same-name recreation does not revive old tokens.
- **Super Admin:**
  - Binding removal denies the next request (0.2 s).
  - Group removal takes effect on refresh and new login. An already-issued ID token keeps its group until `exp` (300 s).

## Limitations (measured on E1)

1. **Open streams.** A watch opened before revocation, or before binding removal, keeps receiving data while new requests are denied, for both roles. E1 did not measure a guaranteed maximum stream lifetime. Use this path only where that behaviour is acceptable. Any use case that needs immediate stream termination needs separate evidence of that control.
2. **Expiry leeway.**
   - ServiceAccount tokens are accepted until about **exp + 60 s**. The 24 h signed cap stands.
   - OIDC ID tokens were rejected at exp + 0.2 s.
3. **Issuer compromise.** It permits new Developer tokens, for any Developer listed in the issuer Role and for at most 24 h each, until the platform admin disables the issuer. It cannot change bindings, read Secrets or mint other identities.
4. **Authentication cache.** Individual revocation is not instantaneous (about 10 s). User-facing text must say so.
5. **MFA freshness.** The AMR max age (pilot: 600 s) bounds how long an OTP proof can yield accepted tokens through refresh. Refreshes that lose signed MFA assurance require a fresh sign-in. An ID token issued before the cutoff can still authenticate until its own expiry. The production value is an owner decision.
6. **Reachability.** Developer workstations need a network path to the private API, for example a VPN. Otherwise use the Access Gateway.

## Console login and local Developers

**Preserved unchanged:**
- Local login and local user management: account creation, activation, deactivation, admin password reset and self-service password change, roles, last-admin guards, sessions and audit.
- **Keycloak stays optional for Console login.** Native OIDC with Keycloak is needed only for the Super Admin *Kubernetes* path.
- **The existing Access Gateway path is preserved.** Reused #252/#253 revocation work must cover all Gateway profile revisions.

**How an authorized Developer gets a native credential:** this works identically for Local and OIDC Console accounts.

1. **The platform admin provisions the cluster side (GitOps):**
   - ServiceAccount `dev-<accountId>` in `openkubes-access`;
   - a RoleBinding in the Developer's namespace(s);
   - the name added to the issuer Role.

   The Console does not write RBAC.
2. **The platform administrator supplies the mapping in owner-controlled configuration attached to the existing enrollment.** The record holds the stable Console account, tenant, enrollment, cluster UID, and the approved ServiceAccount name **and UID**. It is audited. A ServiceAccount name, or a successful TokenRequest, is **not** a mapping.
3. **The Developer signs in** (Local password or OIDC) and uses **Download** or **Copy**. The Console requires all of the following:
   - an active account;
   - the existing kubeconfig permission;
   - an enabled cluster;
   - a mapping record.

   Without the record, the page says "not provisioned on this cluster".
4. **Revocation and the account lifecycle:**
   - **Per credential:** deletes that credential's anchor.
   - **Revoke kubeconfigs:** fences in-flight issuance and durably queues all affected account grants in one transaction. A still-authorized user can request a new credential after reconciliation. **Console deactivation or permission removal:** denies new issuance and durably queues all affected grants across clusters in the same transaction.
   - **Password change or reset:** keeps today's semantics.
   - **External IdP changes** (for example removal from a Keycloak group) do **not** revoke native credentials unless the Console observes them as an account-state change. Tokens then lapse at expiry (≤24 h). An IdP entitlement hook is backlog.

## First implementation slice (E1; not approved; KISS)

**KISS is an explicit requirement.** The slice is:
- **multi-cluster by design:** a separate native issuer for **each explicitly enabled cluster**, with isolated credential state per cluster. live development and acceptance are on E1 only. Test multi-cluster behavior with automated target fixtures;
- reuse of the pinned Kubernetes TLS transport (`access-gateway/renewal.mjs` request path), the authoritative enrollment catalogue and connection tuple, the #252/#253 credential surfaces, and the existing PostgreSQL and audit plumbing;
- **no** new UI pages, services, data stores, provider frameworks, cross-cluster scheduler, RBAC writer, Producer change, or HA/production features.

### Issuer identity (P1: isolated lifecycle)

**Identity and configuration:**
- A dedicated `openkubes-system/console-issuer` ServiceAccount, separate from the gateway worker's identity and custody.
- **One issuer per explicitly enabled cluster.** Each is configured through the existing owner-controlled, multi-cluster kubeconfig access profiles (`bff/kubeconfig/profiles.mjs`: `routeId`, `clusterUid`, `apiServer`, `apiCa`), matched to the active enrollment as today.
- An optional per-profile `nativeIssuer` block carries the issuer ServiceAccount name and UID, the seed file, the API audience, the enable flag and the account mappings. A cluster without it has no issuer. Native-only profiles reuse the same target fields without OIDC fields. Profiles with OIDC retain existing issuer, client and TLS validation.
- Each issuer is bound to installation, tenant, enrollment, cluster UID, issuer ServiceAccount UID and API audience.

**Renewal:**
- **Separate in-memory state per cluster, keyed by installation, tenant, enrollment, cluster UID, issuer ServiceAccount UID and profile generation.** The gateway's module-global credential state is not reused. One cluster's token, timer and readiness never serve another.
- A replaced or disabled profile cancels in-flight work and discards the old token.
- A timer renews when one third of the issued lifetime remains, with bounded backoff, and does not depend on credential reads.
- Each renewed token is checked for subject, ServiceAccount UID, audience and ≤3600 s before use.
- **Readiness is per cluster and fails closed for native issuance on that cluster only.** Other clusters and the Gateway are unaffected. Account-wide offboarding may queue several grants, but each issuance, reconciliation attempt and audit record stays bound to its approved cluster and enrollment.

**Seed:**
- A ≤1 h TokenRequest in a protected, read-only mount. It is never written back or logged.
- *Superseded in part by the final access model amendment, decision 11 (2026-12-25):* the latest renewed issuer and
  writer token is kept sealed in PostgreSQL, so a restart within its lifetime no longer needs a reseed. A restart after
  that token has expired still requires an operator reseed, which an unready issuer picks up without a restart.

**Admission (fourth Fail/Deny policy):**
- It matches TokenRequests for exactly `openkubes-system/console-issuer`, including the initial issuer seed.
- It requires exactly one audience, the approved API audience, and an effective `expirationSeconds` of at most 3600 after Kubernetes defaulting. Console requests the lifetime explicitly and verifies the returned lifetime.

### Containment (P1: three separate actions)

| Action | Who | Effect |
|---|---|---|
| **Stop renewal** | Platform admin removes the renewal RoleBinding | Future self-renewal fails. Issuance continues until the current issuer token expires (≤1 h). Issued Developer credentials are unaffected. |
| **Contain issuance (emergency)** | The owner turns native issuance off in the existing enrollment configuration. The platform admin removes the issuer's mint and renew bindings and deletes the exact `console-issuer` UID. | No new issuance. The issuer token is invalid after propagation (about 1–10 s observed). Issued Developer credentials are **not** revoked by this. |
| **Revoke Developer credentials** | The reconciler deletes known anchors by UID. Where untracked issuance is suspected, the platform admin deletes and recreates the affected Developer ServiceAccounts. | 401 after propagation (about 1–10 s observed) |

**Pending revocations after the issuer is disabled:** the platform admin deletes the listed anchors by UID (the Console shows them as pending), or completes them after a verified reseed. **Issuance is never re-enabled just to drain pending work.**

### Provisioning, ordering and durability (P1)

1. **Pre-checks:** the mapping record and an active, permitted account, under the account's row lock. Deactivation takes the same lock, so they serialize.
2. **Journal first:** journal the grant with the deterministic anchor name `<sa>-cred-<grantId>` (state `Starting`) and audit it.
3. **Create the anchor** and persist its UID **before** minting.
   - If the create result is lost, the grant stays pending and no token is minted. The platform administrator uses the journaled name to verify ownership and delete the empty anchor with its UID precondition.
   - The issuer never mints without a persisted UID, and gets no Secret read access.
4. **Mint the token** with the anchor's name and UID. **Pin the returned claims:**
   - ServiceAccount name and UID equal the mapping;
   - the bound Secret name and UID equal the anchor;
   - audience and lifetime as requested.

   Any mismatch (for example a replaced object) fails closed and compensates.
5. **Commit before returning:** under the same authorization fence used by revoke-all and account changes, recheck the account and permission, grant state, provisioning and enrollment/profile generation. Commit `Issued` metadata and audit before releasing the bearer. An intervening change cancels delivery and leaves the grant for reconciliation. A mint or audit failure schedules durable, UID-scoped compensation. The bearer never reaches PostgreSQL, logs or error bodies.

The connection uses the catalogue's approved endpoint, CA and cluster UID. There is no second endpoint or CA authority.

### Increments

| # | Increment | Effort |
|---|---|---|
| 0 | Extract the compatible #252/#253 surfaces with the open fixes. Preserve migration 015 validation and the Gateway's all-revision revocation. | 1 d |
| 1 | Additive migration in the existing schema: native grant columns (cluster UID, anchor name and UID, ServiceAccount UID, state), with per-cluster enablement and the mapping supplied by owner-controlled enrollment configuration (off by default). | 0.5 d |
| 2 | Native issuance with the ordering above, behind the existing Download/Copy | 1.5–2 d |
| 3 | Reconciler: UID-precondition deletes, pending administrator cleanup for unknown UIDs, pending/confirmed states, and deactivation/permission-removal queuing | 1 d |
| 4 | Isolated issuer lifecycle, including Native Access Enablement on E1: exact issuer TokenRequest admission policy, named self-renewal Role/RoleBinding, protected short-lived seed and focused bypass, disable and reseed checks. | 1.5–2.5 d |
| 4b | **Basic multi-cluster:** one issuer per enabled profile (a map keyed as above), per-cluster readiness, and a reconciler loop over enabled clusters (no scheduler). Use automated tests with two independent target fixtures and identical subjects and audiences. Check seed and request routing, disable or replace one while the other keeps issuing, and reject cross-cluster mappings and anchors. An unavailable cluster must not block other clusters’ revocations. E1 is the only live acceptance environment. | 1–1.5 d |
| 5 | Focused tests for the new boundaries, an E1 end-to-end run through the Console, local-only login with Keycloak off, and Gateway regression. Unchanged boundaries reuse the completed E1 qualification. | 1–1.5 d |

**About 7–9.5 person-days total**, including 1–1.5 additional days for basic multi-cluster isolation. Increment 4 already includes Native Access Enablement on E1. Reuse E1’s qualified API-server, MFA, RBAC, admission, audit, workload/network controls and existing bootstrap manifests without rerunning unchanged qualification or creating a new packaging mechanism.

**Issuer qualification:**
- wrong namespace, name, audience or TTL, plus omitted fields to verify that defaulting still enforces the bound;
- idle renewal, restart, profile replacement, and disable while in flight;
- a focused test that a late response from a replaced profile with the same subject and audience is discarded;
- metadata-only Kubernetes audit for TokenRequests;
- no bearer in PostgreSQL, logs or error bodies.

**Owner decisions (2026-12-21):**
1. Issuer: an existing approved, scoped per-cluster identity, with no daily manual rotation.
2. Native Download: the existing kubeconfig permission plus explicit per-cluster account provisioning.
3. Super Admin MFA interval: 10 minutes on E1; production is qualified separately.

**Implementation waits for the owner's explicit GO.**

**Backlog (deferred):**
- a mapping UI;
- issuer management UI, orchestration and scheduling;
- a continuous issuer credential source and automated recovery without reseeding;
- an IdP entitlement hook;
- HA and production policy (lifetime, AMR max age);
- Gateway changes.
