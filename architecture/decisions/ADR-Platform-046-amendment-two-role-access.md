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

## Cluster prerequisites

- **At bootstrap:** `--service-account-max-token-expiration=24h` and `--service-account-extend-token-expiration=false`. The E1 pre-change samples still held their previously issued extended credentials. For an existing cluster, account for outstanding tokens while mounted credentials rotate or are replaced.
- **The Super Admin `AuthenticationConfiguration`** with the MFA claim rule, the `azp` rule and the `system:` guards.
- **Cluster policy:** the platform administrator installs reviewed namespace policy, issuer and Developer RBAC, default-deny and Fail/Deny admission policies for each enabled cluster. The manifests under `platform/access/pilot-byoh/` are E1 qualification fixtures with pilot identities and images.
- **System workload restarts:** never restart `cilium` and `kube-proxy` together, or configure Cilium with a direct API endpoint.

E1 observed natural projected-token rotation on all seven sampled system Pods across both nodes (17:08:12–17:12:00 UTC). The same Pod UIDs stayed Ready and received new 3607-second tokens without a restart during the observation. Their container IDs and restart counts matched the baseline. Renewal occurred about 48–49 minutes after the preceding issue time. The restricted evidence is in Engineering Evidence.

## Revocation semantics

- **Individual credential:** the Console deletes the credential's anchor by UID. The E1 API returned 401 to new requests in about 7–10 s after deletion. This is measured cache behavior, not an instantaneous cutoff.
- **Self-service revoke-all:** the Console commits durable intent and audit, serializes with issuance for that account and cluster, and reconciles **every tracked anchor by UID**. Completion is reported only after Kubernetes confirms it.
- **Emergency revoke-all:** the **platform administrator** first disables the issuer, then deletes the compromised Developer ServiceAccount UID. New requests get 401 within about 1–10 s across runs. Same-name recreation does not revive old tokens.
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
- **Keycloak stays optional for Console login.** Native OIDC with Keycloak is needed only for the Super Admin *Kubernetes* path, not for signing in to the Console.

**How an authorized Developer gets a native credential:** this works identically for Local and OIDC Console accounts.

1. **The platform admin authorizes it declaratively (GitOps), per enabled cluster:**
   - a ServiceAccount `dev-<accountId>` in `openkubes-access`, mapped to the Console account;
   - a RoleBinding in the Developer's namespace(s);
   - the account name added to the issuer Role's `resourceNames`.

   The Console does not write RBAC.
2. **The Developer signs in to the Console.** Local password or OIDC, with the existing session and assurance rules.
3. **They use Download or Copy on the cluster page.**
   - The Console checks that the account is active and holds the existing kubeconfig permission, and that the account's ServiceAccount exists on that cluster. If it doesn't, the page says "not provisioned on this cluster".
   - It then creates the anchor and returns a server/CA/token kubeconfig (8 h default, ≤24 h).
4. **Revocation and the account lifecycle:**
   - **Per credential:** the existing Revoke and admin revoke delete that credential's anchor.
   - **Revoke kubeconfigs, account deactivation or role removal:** revoke **all** of the account's anchors on every cluster through the reconciler. Kubernetes cannot see Console account state, so deactivation must actively revoke.
   - **Password change or reset:** keeps today's semantics (sessions end; credentials are unchanged).

## Minimal Console implementation plan (not approved; estimate only)

Reuse #252/#253 (credential inventory, Download/Copy/Revoke, admin Users → Kubeconfigs, cap, lifetime policy, audit), the existing kubeconfig generator, and the OIDC kubelogin kubeconfig.

| # | Increment | Reuse | Effort |
|---|---|---|---|
| 1 | Extract compatible changes from #252/#253 with the relevant fixes: check clipboard capability before issuance, keep failed delivery revocable, 0600 guidance, and migration 015 owns final validation. Direct revoke-all keys on the account and cluster across revisions. Preserve the existing Gateway path and its separate revocation requirements. | UI, store, tests | 0.5–1 d |
| 2 | Additive migration: credential rows gain `cluster_id`, `anchor_name`, `anchor_uid`, `service_account_uid` and `revocation_state` (Pending/Confirmed); `token_digest` becomes nullable. | 015/016 schema | 0.5 d |
| 3 | **Issuer adapter** behind the existing Download/Copy. It maps the Console account to its pre-provisioned ServiceAccount, creates the anchor `<sa>-cred-<grantId>` (the UID comes back in the create response), calls TokenRequest (8 h default, ≤24 h), and renders a server/CA/token kubeconfig. It stores metadata only. | `bff/kubeconfig/generate.mjs`, lifetime policy, cap | 1–1.5 d |
| 4 | **Revocation reconciler.** Durable intent and audit come first, then UID-pinned, idempotent anchor deletion with retry, then confirmed completion from verified Kubernetes state. Keep the operation pending if the API is unreachable or invalidation is unconfirmed. Self-service revoke-all is serialized with issuance. The existing deactivate and role-change paths enqueue account-wide revocation. | Existing revoke routes, local user lifecycle and audit | 1 d |
| 5 | **Issuer identity (owner: an existing approved, scoped per-cluster identity; no daily manual rotation).** Proposed, pending Codex review: reuse the OK-261 gateway worker credential pattern for a separate `console-issuer` ServiceAccount. Pinned enrollment endpoint, CA and UID; a one-time initial ≤1 h token at enablement; automatic self-renewal through `access-gateway/renewal.mjs`; RBAC `create` on its own token only; plus a fourth admission policy limiting self-renewal to the API audience and ≤1 h. Recovery after a Console outage longer than about 1 h is one new initial token. | `access-gateway/profile.mjs`, `renewal.mjs`, `ok258-access-rbac.mjs` | 0.5–1 d |
| 6 | Qualification on E1 (Q1–Q9 against the Console instead of kubectl), independent review by Codex, then owner acceptance. | E1 scripts | 1–1.5 d |

**Total: about 4.5–6 person-days (Claude)** for one E1-shaped cluster with the approved private issuer path and credential source already available. Estimate a new cross-cluster issuer credential lifecycle separately.

**Owner decisions (2026-12-21):** issuer as above; native Download uses the existing kubeconfig permission plus explicit per-cluster account provisioning; Super Admin MFA interval 10 minutes on E1, with production qualified separately. **Implementation waits for the owner's explicit GO.**

**Outside the Console, owned by Codex:** the BYOH and cluster bootstrap flags and manifests, and the Super Admin `AuthenticationConfiguration` option in the template, about 1–2 d.

No new UI pages. The visible changes are a "Revocation pending" state and a "not provisioned on this cluster" message. Local login, local user management and optional Keycloak sign-in are unchanged, and their existing tests must stay green.
