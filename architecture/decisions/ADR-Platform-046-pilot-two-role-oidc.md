# ADR-Platform-046 pilot exception · Native OIDC Super Admin on dedicated BYOH DEV

**Status:** E1 approved in principle. Provisioning requires successful preflight, independent review and an agreed change window. This document approves no live action.

**Outcome (2026-12-21):** qualified on E1 (receipts on this PR) and accepted by the owner, including the negative MFA test. No privileged binding remains. E1 and the pilot Keycloak objects are retained for Console development. The decision is recorded in [ADR-046 amendment: two-role access](ADR-Platform-046-amendment-two-role-access.md) (#615).

**Tracking:** [OK-214](https://kubernauts.atlassian.net/browse/OK-214). [PR #615](https://github.com/openkubes/openkubes/pull/615) carries the no-code Developer credential evaluation on the same pilot.

## Environment and ownership

E1 is a dedicated OpenKubes VM + released BYOH v1.2.0 workload cluster on Hetzner. Use one control-plane VM and one worker, with no HA. Codex owns infrastructure provisioning. Claude owns native OIDC and Secret-bound Developer token qualification. Both tracks use the same private API and cluster UID. Neither track runs on ok-mgmt. The existing clusters, Access Gateway and RC.48 remain unchanged.

Before provisioning, verify:

- Released CLI and bound runtime pins, a compatible OK-managed BYOH management and audit path, and the reviewed AMD64 OK-VM controller, chart and VM API compatibility. If a separate management host is necessary, include it in the reviewed change window.
- Capacity and placement for both VMs, explicit host ownership, storage and private endpoint reservations, and safe cleanup. Reuse existing networking where possible. Pin guest identities, verify the private API route and TLS from the operator, manager and worker, and verify issuer DNS, TLS, discovery and JWKS from the new control plane. Record the workload cluster UID before testing.
- A pilot-only kubeadm configuration with native OIDC and the TokenRequest lifetime settings specified in [PR #615](https://github.com/openkubes/openkubes/pull/615). Keep the certificate recovery path and verify it after applying the configuration.
- Independent review of the exact inputs, an agreed change window and a cleanup plan scoped to recorded resource identities. Stop if preflight requires changes to existing clusters or a shared service configuration beyond the agreed scope.

## Authority and identity

- **Super Admin:** a pilot-only Keycloak identity with MFA and a dedicated issuer/client trust configuration. The workload API server accepts the exact issuer, pilot audience, immutable `sub`, prefixed group and signed MFA assurance verified during qualification. An independent platform admin applies the temporary `cluster-admin` binding to the approved pilot group only after the MFA gate. Record both owner and independent approval of this cluster-scope exception.
- **Developer:** the test identities and stock kubectl flow are specified in [PR #615](https://github.com/openkubes/openkubes/pull/615). The platform administrator manages declarative per-Developer RoleBindings. The Console has no RBAC write permissions and issues no credentials in this pilot.
- Native Kubernetes RBAC remains authoritative. Static, reviewed pilot manifests stand in for the ADR-046 AccessAssignment and GitOps workflow for this exercise. Existing Console roles, realms and client settings are preserved.

## Super Admin qualification

1. Verify recovery certificate access and that pilot OIDC discovery and JWKS work from the control plane. Verify the signed token's issuer, audience, subject, group and MFA assurance and confirm the API server's effective identity.
2. With a fresh browser session and empty kubelogin cache, verify that a missing MFA proof cannot authenticate as the privileged identity. Check enrollment-time sessions, refresh and other enabled grant paths. Keep the privileged binding absent until the checks pass.
3. Apply the pilot-only binding and prove the required native RBAC access. Verify wrong issuer or audience and expired credentials are denied, and measure group and binding revocation for new requests. Record established-watch behavior separately.
4. Remove the pilot privileged binding at the end of the run and verify denial before cleaning up its pilot identity objects. Remove only run-owned resources and credentials. Use the same cluster identity and evidence record for the Developer track.

The qualification results inform a separate architecture decision. This pilot does not select the eventual Developer credential architecture or authorize Console implementation.

## Detailed OIDC procedure (owner: Claude)

The inputs below are reviewed with this PR. E1 infrastructure and the change window belong to Codex. Every Keycloak change is **additive and limited to the pilot client, group and users**. Realm-wide settings, flows and existing clients stay unchanged. `make realm` is not used, because it reconciles existing clients.

### Keycloak (realm `openkubes`, targeted Admin REST calls)

Every object is created only after a collision check that aborts without mutation, and is deleted by the ID recorded at creation.

| Object | Settings |
|---|---|
| Flow `ok-byoh-pilot-browser` | Top-level, pilot-only. Username Password Form (REQUIRED, `default.reference.value=pwd`) and OTP Form (REQUIRED, `default.reference.value=otp`). Both references use `default.reference.maxAge=600`. There is **no cookie/SSO step**, so every authorization request re-authenticates. It is bound only to `ok-byoh-pilot` through `authenticationFlowBindingOverrides.browser`. The realm browser flow and other clients are unchanged. |
| Client `ok-byoh-pilot` | Public. Standard flow with PKCE S256 only. **Disabled:** direct access grants, implicit flow, device authorization grant, standard token exchange, CIBA, service accounts. `fullScopeAllowed=false`. Redirect URIs `http://127.0.0.1:8000/` and `http://127.0.0.1:18000/` only. |
| Client mappers (on this client only) | `groups`: group membership, `full.path=false`. Audience `ok-byoh-pilot`. **`amr`**: `oidc-amr-mapper`, which emits the references of the authenticators actually completed in the session within their max age. |
| Group | `openkubes-platform-admins` |
| Users | `pilot-admin` and `pilot-none`, with required action `CONFIGURE_TOTP` and **no group during enrollment**. `pilot-admin` joins the group only after OTP enrollment and after all of its sessions are ended. |

Realm facts relied on (read-only baseline):
- `resetPasswordAllowed=false` and no SMTP, so there is no self-service recovery channel.
- No identity providers.
- No client flow overrides before the pilot.
- The legacy `TOKEN_EXCHANGE` and `ADMIN_FINE_GRAINED_AUTHZ` (v1) features are disabled.

### API server (E1 control plane only)

The kubeadm static Pod gains `--authentication-config`, `--service-account-max-token-expiration=24h` and `--service-account-extend-token-expiration=false`, plus a read-only directory mount. The previous manifest is retained on the guest.

```yaml
apiVersion: apiserver.config.k8s.io/v1
kind: AuthenticationConfiguration
jwt:
- issuer:
    url: https://keycloak.ok-shared.internal/realms/openkubes
    audiences: [ok-byoh-pilot]
    audienceMatchPolicy: MatchAny
    certificateAuthority: <ok-shared-internal-ca PEM>
  claimValidationRules:
  # MFA is enforced by the API server: a signed amr list containing the string otp.
  # claims has static type any, so the list receiver must be dyn() for the CEL compiler.
  - expression: "has(claims.amr) && type(claims.amr) == list && dyn(claims.amr).exists(m, type(m) == string && m == 'otp')"
    message: "MFA required: signed amr must contain otp"
  - expression: "claims.azp == 'ok-byoh-pilot'"
    message: "authorized party must be ok-byoh-pilot"
  claimMappings:
    username: { claim: sub, prefix: "oidc:" }
    groups:   { claim: groups, prefix: "oidc:" }
  userValidationRules:
  - expression: "!user.username.startsWith('system:')"
    message: reserved username
  - expression: "user.groups.all(g, !g.startsWith('system:'))"
    message: reserved group
```

Only Super Admins use OIDC on E1. Developers use the Secret-bound ServiceAccount tokens of #615. Requiring MFA for every pilot OIDC token is therefore both the simplest and the strictest rule.

**No fallback.** If the API server cannot enforce a trustworthy, correctly typed signed MFA claim, Super Admin qualification is **incomplete**. The binding stays absent and only the certificate recovery path remains. The realm is never changed to make the check pass.

### Super Admin kubeconfig

A kubelogin v1.34.0 `exec` block:
- the issuer as above, with `--oidc-client-id=ok-byoh-pilot`;
- `--grant-type=authcode` and `--oidc-pkce-method=S256`;
- `--oidc-auth-request-extra-params=prompt=login`;
- `--token-cache-storage=disk` with a pilot-only `--token-cache-dir`.

It contains no token or secret.

### Checks (in order; the binding stays absent until M1–M4 pass)

| # | Check |
|---|---|
| R0 | The recovery certificate works before and after the API-server change. Discovery and JWKS succeed from the control plane. The cluster UID is recorded. |
| M1 | Fresh login: the signed ID token has `iss`, `aud: ok-byoh-pilot`, `azp`, `sub`, and `amr` containing `otp` from the executed OTP authenticator. |
| M2 | **Refusals:** a missing or wrong OTP code stays on the OTP form, and a replayed TOTP code is refused. **401 at the API server:** a valid pilot-audience token from the enrollment session (`amr: [pwd]`) and its refresh. **Session reuse:** an existing realm SSO session (realm browser flow via another client) and the pilot's own session cookie both still require password and OTP. **Max age:** a refresh after the AMR max age (600 s) loses `otp` and gets 401. |
| M3 | The realm flows, reset-credentials flow, client overrides, identity providers and features are read and recorded, not changed. |
| M4 | The password grant, device grant, standard token exchange, implicit flow and CIBA are refused on `ok-byoh-pilot`. Tokens from any other client get 401. |
| T1 | `kubectl auth whoami` returns `oidc:<sub>` and `oidc:openkubes-platform-admins`, never the email. |
| T2 | `pilot-admin` before the binding, and `pilot-none` with OTP, have no authority beyond discovery and self-checks. |
| T3 | After an independent platform admin applies `admin-binding.yaml` (#615), `pilot-admin` administers the cluster: nodes, `kube-system`, RBAC. |
| T8 | Deleting the binding: the **same valid token** gets 403 on its next request. The latency is recorded. |
| T9 | Removing `pilot-admin` from the group: a token issued before the removal keeps its group claim until `exp` (300 s). A new login or refresh omits the group and gets 403. |
| T10 | Tampered, expired, wrong-issuer and wrong-audience tokens get 401. |
| T11 | Watches already open during T8 and T9 are observed and recorded, with no termination promise. |
| T12/T13 | The kubeconfig is an `exec` block only. The pilot cache directory is removed at the end. |
| C1 | The binding is removed by default and denial is confirmed. Keycloak objects are deleted by recorded ID, and a read-only comparison confirms the realm otherwise matches its baseline. Keeping any grant requires a separate approval. |

### Limitations

- The 600 s AMR max age means a Super Admin re-authenticates with OTP about every 10 minutes. After that, a kubelogin refresh yields a token the API server rejects, and the cache must be cleared to sign in again. The age is a pilot choice and should be decided for production.
- An ID token issued before group removal, binding removal or the max-age cutoff stays signed until its `exp`. RBAC binding removal takes effect on the next request; group removal does not.
