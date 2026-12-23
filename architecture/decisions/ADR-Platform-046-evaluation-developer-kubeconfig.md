# ADR-Platform-046 evaluation · Plugin-free Developer kubeconfig: native bound tokens vs Access Gateway

**Date:** 2026-12-21
**Status:** Evaluation and qualification plan for joint review (Claude and Codex). **No Console change, no gateway retirement, no implementation.** The architecture decision follows the native qualification.
**Tracking:** [OK-214](https://kubernauts.atlassian.net/browse/OK-214). Related: [#614](https://github.com/openkubes/openkubes/pull/614) (the same dedicated BYOH pilot), ok-console #252/#253 (frozen).

## Requirement

- Developers need only Console access and stock `kubectl`: no kubelogin and no other plugin.
- Credentials have a bounded lifetime and can be revoked individually and all at once.
- Native Kubernetes RBAC is authoritative.
- **Each Developer is isolated to their own namespace(s).**
- Super Admins stay on native OIDC with MFA, qualified on the same cluster under [#614](https://github.com/openkubes/openkubes/pull/614).

## The two candidates

| | **A. Existing Access Gateway** (OK-258, OK-261, OK-262) | **B. Native bound ServiceAccount token** |
|---|---|---|
| kubeconfig | Console-issued opaque token. Server = the gateway listener. | Token from the Kubernetes TokenRequest API, bound to a per-credential anchor Secret. Server = the cluster API. |
| Request path | **Through the Console gateway** for every kubectl call | **kubectl → API server directly.** The Console only issues credentials. |
| Identity in Kubernetes | Impersonated exact user (`ok-access:<hash>`), with the gateway ServiceAccount as impersonator | `system:serviceaccount:openkubes-access:dev-<account>`, plus a per-token credential ID (JTI) in user extras (verified on E1, Q8) |
| Per-Developer isolation | A per-user RoleBinding in the user's namespace. The gateway's impersonation ClusterRole needs each user's name in `resourceNames`, re-rendered per user. | A per-Developer RoleBinding in their namespace naming their own ServiceAccount. No change to the issuer role per user. |
| Individual revocation | Database flag, checked on every request (immediate) | Delete the anchor Secret. The API server rejects tokens whose bound object is gone (E1: 401 within ~10 s, Q3). |
| Revoke-all | Database: all grants of the account | Stop issuance and delete the ServiceAccount. An operator may recreate it for an explicit re-enable. The old UID stays invalid (Q4) |
| Lifetime | Console policy (default 30 days, or Never) | Proposed Developer default 8 hours, server-side maximum 24 hours. E1: signed 28800 s; above 24 h is denied by admission or capped at 86400 s (Q5/Q7). |
| Cluster-side privilege held by the Console | Worker ServiceAccount token: `impersonate` on the named users, plus renewal of its own token | Issuer identity: named `create` on `serviceaccounts/token` for pre-provisioned Developers and only required anchor Secret operations in `openkubes-access`. No RBAC writes or ServiceAccount lifecycle permissions. |
| If the Console is compromised | Can act as any impersonable Developer. It sits in the data path, so it can also read or alter responses. | Can mint tokens for any Developer ServiceAccount: the union of Developer namespaces. Cannot change bindings or create ServiceAccounts. The issuer is outside the data path and subject to the 24-hour server maximum. |
| Console outage | kubectl stops for every Developer | Existing kubeconfigs keep working. Only new downloads stop. |
| Operational surface | Gateway listener, worker process, path allowlist (today pods get/list only). Watch, exec and port-forward through a proxy are hard. | None beyond the API server. The full Developer Role surface works as native kubectl. |
| Existing state | Built, accepted locally, single-operator, **P1 findings open** (§5) | Native Kubernetes. Needs a small Console issuer adapter later (not now). |

## Native qualification (no code)

### Environment: one dedicated OpenKubes VM + BYOH pilot

Use the E1 cluster defined in [#614](https://github.com/openkubes/openkubes/pull/614): Hetzner, released OK CLI v1.2.0, one control plane and one worker, no HA. Codex owns E1 infrastructure. Claude owns the two qualification tracks. E1 provisioning passed preflight and independent review. The owner waived a formal change window for the agreed E1 DEV scope. Use native OIDC with MFA for Super Admin on this same pilot API. Reserve the kubeadm certificate for controlled bootstrap and recovery. No qualification on ok-mgmt.

The dedicated pilot API server uses `--service-account-max-token-expiration=24h` and `--service-account-extend-token-expiration=false`. The latter disables the legacy projected-token extension that can otherwise exceed the configured maximum. The proposed Developer issuance default is 8 hours. Compare TokenRequest status with signed `iat` and `exp`. Verify system pods can start, renew projected credentials and continue authenticated API calls with the new token. Do not apply these settings to existing clusters.

### Setup (platform admin, static YAML, kubeadm admin credential)

- **Namespace `openkubes-access`:**
  - Pod Security `restricted` and default-deny NetworkPolicy.
  - No workloads; only platform admins may create pods.
  - ServiceAccounts `dev-a` and `dev-b` with `automountServiceAccountToken: false`.
  - Anchors are created by the issuer at issuance, named `<serviceaccount>-cred-<id>` (for example `dev-a-cred-a1`), empty, `Opaque` and labelled `openkubes.io/credential-anchor: <serviceaccount>`.
- **Namespace `openkubes-system`:** ServiceAccount `console-issuer`, standing in for the Console. Role `credential-issuer` in `openkubes-access`:
  - only required anchor Secret operations in the dedicated credentials namespace;
  - named `create` on `serviceaccounts/token` for the two pre-provisioned accounts.
  - No RBAC writes or ServiceAccount creation or deletion. The platform administrator owns the per-Developer RoleBindings and ServiceAccount lifecycle. Verify those denials explicitly.
- **Declarative manifests:**
  - `platform/access/pilot-byoh/access.yaml`: all objects except the admin binding.
  - `admission.yaml`: three native ValidatingAdmissionPolicies with `failurePolicy: Fail` and `Deny` bindings. Namespaces are matched by the API-server-set `kubernetes.io/metadata.name`.
    - **Anchor guard:** in `openkubes-access`, only empty `Opaque` anchors with the name/label format above. No service-account annotations, no finalizers.
    - **TokenRequest guard:** every TokenRequest in `openkubes-access` is bound to a Secret by name and UID. The name must be the requesting ServiceAccount's own `<sa>-cred-` prefix. Only the API audience, at most 24 h.
    - **Developer workload guard:** in `app-a`/`app-b`, pods and their templates must set `automountServiceAccountToken: false`, use only the `default` ServiceAccount and no projected token, and use only the reviewed pre-loaded fixture image.
  - `admin-binding.yaml`: applied only after the #614 MFA gate, by an independent platform admin.
- **App namespaces `app-a` and `app-b`:** Pod Security `restricted` and default-deny NetworkPolicy. Each gets the Role `openkubes-developer` (the #614 rule set) and a **per-Developer** RoleBinding: `app-a` → `dev-a`, `app-b` → `dev-b`.
- **Token issuance as `console-issuer`**, impersonated by the admin or through its own short-lived token:

  ```
  kubectl create token dev-a -n openkubes-access --bound-object-kind Secret --bound-object-name dev-a-cred-a1 --bound-object-uid <uid returned by the anchor create> --duration 8h
  ```

  It is written into a plain kubeconfig: server, CA and `token`.

### Checks

Every check records timestamps. Latency loops issue one request every 250 ms with a bounded run time.

| # | Check | Expected |
|---|---|---|
| Q1 | The kubeconfig contains only server, CA and `token`: no `exec`, no plugin. Stock kubectl works. | Pass |
| Q2 | **Per-Developer isolation.** `dev-a` manages workloads in `app-a`. `dev-a` is denied in `app-b`, in `openkubes-access` (anchors, Secrets, token minting) and in `kube-system`, and has no cluster scope. The same holds symmetrically for `dev-b`. | Allow and deny as stated |
| Q3 | **Individual revocation.** Delete `cred-a1`, then measure the time until the `a1` token gets 401. The `a2` token keeps working. | 401 for `a1`, latency recorded; `a2` unaffected |
| Q4 | **Revoke-all.** With two live dev-a tokens, stop new issuance and have the platform administrator delete `dev-a`. Verify both tokens return 401 and dev-b still works. Recreating dev-a with the same name does not reactivate old credentials. | Sustained denial for both old credentials, latency recorded |
| Q5 | **Actual expiry.** A token with `--duration 10m` works just before `exp` and gets 401 just after. Record the real cut-off and the clock skew. Check that the kubeadm API server does **not** extend it (extension applies to projected pod tokens only). | Effective cutoff recorded against `exp`, including clock leeway and a warmed authentication cache |
| Q6 | **Issuer privileges.** `can-i --list` as `console-issuer`. It is denied: RoleBindings, `bind`, `escalate`, Secrets or tokens outside `openkubes-access`, and pods anywhere. | Only the issuer Role |
| Q6b | **No legacy-token bypass, denied at admission.** As `console-issuer`: a valid empty anchor is accepted. The following are **denied before storage** and verified absent: a legacy `kubernetes.io/service-account-token` Secret, an Opaque Secret with a service-account annotation, a non-empty Secret, a finalizer, a malformed name, a label naming another Developer, and a missing marker. The same non-empty Secret is accepted in an unrelated pilot namespace, which shows the scope. The policy type-check report is clean. The issuer has no get/list/watch/update/patch on Secrets. | Denied by admission; no legacy token is ever created |
| Q6c | **TokenRequest guard.** As `console-issuer`, the following are denied before a token is returned: unbound, bound without a UID, a cross-Developer anchor, a foreign audience, more than 24 h, and a wrong UID. | Denied |
| Q6d | **Developer workload guard.** A Developer deployment is denied when it omits or enables token automount, selects another ServiceAccount, projects a token, or uses an unreviewed image. A compliant deployment runs token-free. | Denied / token-free |
| Q7 | **Issuer blast radius and lifetime.** Verify named issuance, deny minting for an unrelated account, and measure an 8h request and a request above 24h. Review the signed lifetimes, projected-token renewal and system component health under the 24h ceiling. | 8h Developer default, signed lifetime at most 24h, no regression in system workloads |
| Q8 | **Audit identity.** `kubectl auth whoami` with each token shows the ServiceAccount username and the per-token credential ID in extras. If the API-server audit log is enabled on the pilot, the issuance and use events correlate via credential ID, with anchor UID recorded in metadata and no token bodies logged. | Per-credential attribution shown |
| Q9 | **Network isolation of Developer workloads.** The default-deny NetworkPolicy is enforced by the pilot's CNI, shown with a positive and then a negative probe. | Enforced, or recorded as NO-GO for that CNI |
| C1 | **Cleanup.** Delete the pilot namespaces and ServiceAccounts. No pilot token works any more. Use E1's ownership-scoped cleanup and preserve evidence. | Clean |

**Access Gateway comparison data:**
- Existing evidence: OK-261/OK-262 acceptance on 8787, the Phase 1 tests, and the gateway code (`access-gateway/operations.mjs` allowlist, `target.mjs` exact-user impersonation).
- Re-qualifying the gateway against the Hetzner pilot would need a gateway profile, a worker credential and Console-to-pilot reachability. That is optional, and only if the native results are inconclusive.

## Reuse of #252/#253 under each architecture

| Element | A. Gateway | B. Bound tokens |
|---|---|---|
| UI: Download, Copy, Revoke kubeconfigs; admin Users → Kubeconfigs; cap; lifetime policy | Reused as is | Reused as is |
| Credential table (015/016): grant, account, issued, expires, revoked, label, `last_used_at` | Reused | Reused with a different meaning: grant = anchor Secret, plus a cluster column. `token_digest` is no longer needed (column nullable, additive). `last_used_at` is not available natively; drop it or take it from audit logs. |
| **P1a** revoke-all across profile revisions | **Required fix** (Codex) | Track and reconcile every anchor for the account and cluster across revisions. Self-service leaves the ServiceAccount intact. |
| **P1b** revocation gated by durable audit | **Required fix** | **Required fix:** commit revocation intent and its audit in PostgreSQL before idempotent, UID-pinned Kubernetes reconciliation. Report pending until Kubernetes invalidation is confirmed. Retry safely after partial failure and record confirmed completion separately. |
| Clipboard issuance (Codex, #253) | Required: check capability before issuing; failed delivery stays revocable | Same |
| 0600 file guidance (Codex, #253) | Required | Same |
| Migration 015 owning final validation after #256 | Required on resume | Same |
| ADR-046 "replacement on download" wording | Update | Replaced by the B amendment |
| Gateway listener, worker, allowlist, profile | Must be generalized: multiple users, multiple namespaces, wider allowlist | Unused. Kept, not retired, until the decision. |

## Effort

| Step | Effort | Gate |
|---|---|---|
| E1: Hetzner OK-VM + BYOH v1.2.0 pilot cluster (first Hetzner BYOH run) | Historical 1–2 d preflight estimate | Provisioning and independent review completed. This is separate from the current Native Access Enablement effort. The owner waived a formal change window for this E1 DEV pilot. |
| Native qualification Q1–Q9, C1 | 0.5 d | E1 |
| Joint decision write-up (Claude and Codex) | 0.25 d | Q results |
| *Later, not now:* implement the chosen path, including the #252/#253 P1 fixes | A: about 6–8 d (gateway generalization + P1). B: about 4–6 d (issuer adapter + P1b + schema). | Decision |

## E1 results (2026-12-21)

Measured on E1 (Kubernetes v1.36.6, Cilium, Keycloak 26.6.4) at #614 `4aeb494` and this PR's `909bfc3`. The restricted evidence is in Engineering Evidence (`e1-access-qualification-20261221`).

| Property | B. Native bound token (measured) | Super Admin native OIDC + MFA (#614, measured) |
|---|---|---|
| Client | Stock kubectl; the kubeconfig holds only server, CA and `token` | kubelogin `exec` (Super Admins only) |
| Identity and audit | `system:serviceaccount:openkubes-access:dev-a` with `credential-id: JTI=…`. The issuance audit event carries `issued-credential-id`, which matches the later writes. No token bodies in audit. | `oidc:<sub>`, groups `oidc:<group>` |
| Isolation | Per-Developer RoleBinding: own namespace only. Denied in other namespaces, Secrets, exec, port-forward, RBAC, token minting and cluster scope. | `cluster-admin` only through the pilot group binding, and only with MFA |
| MFA | n/a (Developer) | API server rejects tokens without signed `amr ∋ otp`. Enrollment-session tokens and their refresh get 401; refresh after the 600 s AMR max age gets 401; realm SSO does not satisfy the pilot flow; other grants are refused |
| Lifetime | 8 h issued exactly (`exp-iat=28800`, equal to `status.expirationTimestamp`). Over 24 h: denied by admission (guarded namespace) or capped at 86400 s by the server. | ID token 300 s; OTP proof usable for 600 s |
| Expiry cutoff | Works until exp+61.9 s; 401 at exp+62.6 s (~60 s ServiceAccount leeway, clock skew 0.01 s) | 401 at exp+0.2 s |
| Individual revocation | Anchor delete → 401 in 7.4 s cold, 9.5–9.9 s warm (authentication cache); siblings unaffected | Binding delete → 403 in 0.2 s for the same token |
| Revoke-all | ServiceAccount delete → 401 in about **1–10 s** across runs (1.3 s; Codex's independent two-live-token run 9.97 s and 10.06 s). Same-name recreation does not revive old tokens. | Group removal: the live token works until `exp` (≤300 s); refresh and new logins get 403 |
| Established streams | **A watch opened before revocation keeps receiving data** while new requests are denied. E1 did not measure a guaranteed maximum stream lifetime. | Same after binding removal (T11) |
| Legacy-token bypass (Q6b) | Denied at admission before storage (7 malformed or legacy variants); a valid empty anchor is accepted | n/a |
| Issuance guard (Q6c) | Unbound, no UID, cross-Developer anchor, foreign audience, >24 h and wrong UID are denied before issuance | n/a |
| Workload guard (Q6d) | Developer pods must be token-free, use the default ServiceAccount and the reviewed image | n/a |
| Network (Q9) | Cilium enforces default-deny; the API, node, kubelet and outside endpoints are blocked from Developer pods | n/a |
| System workloads (S1) | The pre-restart samples still held old **1-year** extended projected tokens. Healthy **3607 s** replacement credentials were verified after restart. Natural renewal observed on all seven original system Pod UIDs across both nodes, with identical container IDs and restart counts. Each received a new 3607 s token after about 48–49 min, and all remained Ready. The qualified API-server flags prevent extension of newly issued tokens. Restarting `cilium` and `kube-proxy` together broke the worker Cilium init; Codex fixed it with a direct API endpoint. | n/a |

The parent `ok-infra` baseline comparison found that `longhorn-static` had been replaced before E1 access qualification. Managed fields are consistent with Longhorn reconciliation. The original deletion trigger is unknown. No current PV, PVC or E1 root volume references the class. The restricted baseline comparison is in Engineering Evidence.

## Decision (owner approved in principle 2026-12-21; Codex agreed)

Recorded as [ADR-046 amendment: two-role access](ADR-Platform-046-amendment-two-role-access.md). Personal acceptance passed. E1 and its fixtures are retained for development and acceptance. Console implementation needs separate owner approval.

**Adopt B, native Secret-bound ServiceAccount tokens, for plugin-free Developer access. Keep native OIDC with API-server-enforced signed MFA for Super Admins.** Keep the Access Gateway unchanged and not retired, as the existing path for clusters the Developer workstation cannot reach directly.

Why B:
- It met every requirement natively on E1: stock kubectl, bounded lifetime, individual anchor revocation within about 10 s, emergency ServiceAccount revocation in about 1–10 s, per-Developer isolation, and per-credential audit. The proposed Console reconcile loop still needs implementation and testing.
- The Console stays out of the request path. RBAC and issuer admission bound a compromise to the approved Developer identities. An active compromised issuer can keep minting until containment. Each issued token has a signed maximum lifetime of 24 h. The issuer cannot change RBAC or manage ServiceAccounts.
- A needs the gateway generalized, plus its P1 fixes, and keeps the Console in the data path.

Conditions carried into implementation:
1. Before opting an existing cluster into Native Access Enablement, verify the approved API-server and admission controls, including `--service-account-max-token-expiration=24h` and `--service-account-extend-token-expiration=false`. E1 already has these controls and its manifests are qualification fixtures. Cluster provisioning and lifecycle remain independent of Console UAM.
2. **ServiceAccount deletion stays with the platform administrator.**
   - **Console self-service revoke-all:** commits durable intent and audit, serializes with issuance for the account and cluster, and reconciles every tracked anchor by UID. It reports completion only after Kubernetes confirms it.
   - **Platform emergency revoke-all:** disables the issuer before deleting the compromised account UID.
   - **Ranges for user-facing text:** about 1–10 s for revocation, a 24 h signed cap, and about 60 s of expiry leeway.
   - **Issuer compromise:** permits new issuance until it is contained.
3. **Open watches** can continue to receive data after new requests are denied, for both roles. No guaranteed maximum stream lifetime was measured. Choose this path only for capabilities where that is acceptable. A use case that needs immediate stream termination needs separate evidence of that control.
4. Super Admin AMR max age: 600 s means re-authentication about every 10 minutes. The owner decides the production value.
5. For an existing cluster, account for previously issued projected tokens and verify replacement or rotation. Avoid restarting `cilium` and `kube-proxy` together, or configure Cilium with a direct API endpoint.

## Decision gate

The owner approved the target architecture in principle after independent review of the shared E1 evidence. Personal acceptance passed. Implementation approval remains pending. Keep the existing Access Gateway, RC.48 and existing clusters unchanged. No Console implementation is authorized by E1.
