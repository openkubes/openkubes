# ADR-Platform-046 amendment · Two-role Kubernetes access: native OIDC Super Admin, native bound-token Developer

**Date:** 2026-12-21
**Status:**
- The owner approved the target architecture in principle on 2026-12-21.
- Codex agreed in its independent review ([#615](https://github.com/openkubes/openkubes/pull/615), [#614](https://github.com/openkubes/openkubes/pull/614)).
- **Console implementation, production adoption and Gateway retirement are not approved.**
- **Pending:** the owner's personal acceptance on E1, and final cleanup of the pilot fixtures.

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

**Native RBAC stays authoritative (D-046-2).**

D-046-6 is narrowed for this path. The Console holds a per-cluster **issuer** identity. It can create and delete anchors in `openkubes-access` and mint tokens for the named, pre-provisioned Developer ServiceAccounts. It has no RBAC writes, no ServiceAccount lifecycle and no Secret reads. Three ValidatingAdmissionPolicies bound it:
- only empty, correctly named anchors;
- only Secret- and UID-bound tokens for the requesting Developer's own anchor, API audience only, ≤24 h;
- only token-free Developer workloads on the reviewed images.

## Cluster prerequisites

- **At bootstrap:** `--service-account-max-token-expiration=24h` and `--service-account-extend-token-expiration=false`. Pods started before the flags keep their old extended projected tokens until restarted. On E1, kubelets naturally renewed the 3607 s tokens in place, at about 80 % of their lifetime, with no restarts.
- **The Super Admin `AuthenticationConfiguration`** with the MFA claim rule, the `azp` rule and the `system:` guards.
- **Static manifests:** `platform/access/pilot-byoh/access.yaml` and `admission.yaml` (namespaces, issuer Role, Developer Roles and bindings, default-deny, admission policies).
- **System workload restarts:** never restart `cilium` and `kube-proxy` together, or configure Cilium with a direct API endpoint.

## Revocation semantics

- **Individual credential:** the Console deletes the credential's anchor by UID. New requests get 401 within about 10 s (authentication cache).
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
5. **MFA freshness.** The AMR max age (pilot: 600 s) bounds how long an OTP proof can yield accepted tokens through refresh. It also forces re-authentication at that interval. The production value is an owner decision.
6. **Reachability.** Developer workstations need a network path to the private API, for example a VPN. Otherwise use the Access Gateway.

## Minimal Console implementation plan (not approved; estimate only)

Reuse #252/#253 (credential inventory, Download/Copy/Revoke, admin Users → Kubeconfigs, cap, lifetime policy, audit), the existing kubeconfig generator, and the OIDC kubelogin kubeconfig.

| # | Increment | Reuse | Effort |
|---|---|---|---|
| 1 | Resume #252/#253 with Codex's P1 fixes: clipboard capability check before issuance, failed delivery stays revocable, 0600 guidance, migration 015 owns final validation. P1a (profile-revision revoke-all) becomes moot on this path. | UI, store, tests | 0.5–1 d |
| 2 | Additive migration: credential rows gain `cluster_id`, `anchor_name`, `anchor_uid`, `service_account_uid` and `revocation_state` (Pending/Confirmed); `token_digest` becomes nullable. | 015/016 schema | 0.5 d |
| 3 | **Issuer adapter** behind the existing Download/Copy. It maps the Console account to its pre-provisioned ServiceAccount, creates the anchor `<sa>-cred-<grantId>` (the UID comes back in the create response), calls TokenRequest (8 h default, ≤24 h), and renders a server/CA/token kubeconfig. It stores metadata only. | `bff/kubeconfig/generate.mjs`, lifetime policy, cap | 1–1.5 d |
| 4 | **Revocation reconciler.** Durable intent and audit come first, then UID-pinned, idempotent anchor deletion with retry, then a confirmed-completion state. Self-service revoke-all is serialized with issuance. | Existing revoke routes and audit | 1 d |
| 5 | Issuer credential per cluster: a short-lived issuer token with self-renewal through a named TokenRequest on `console-issuer`, following the gateway worker's pattern. | Gateway renewal approach | 0.5 d |
| 6 | Qualification on E1 (Q1–Q9 against the Console instead of kubectl), independent review by Codex, then owner acceptance. | E1 scripts | 1–1.5 d |

**Total: about 4.5–6 person-days (Claude).**

**Outside the Console, owned by Codex:** the BYOH and cluster bootstrap flags and manifests, and the Super Admin `AuthenticationConfiguration` option in the template, about 1–2 d.

No new UI pages. The only visible change is a "Revocation pending" state.
