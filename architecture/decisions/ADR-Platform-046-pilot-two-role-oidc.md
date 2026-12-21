# ADR-Platform-046 pilot exception · Native OIDC Super Admin on dedicated BYOH DEV

**Status:** E1 approved in principle. Provisioning requires successful preflight, independent review and an agreed change window. This document approves no live action.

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

| Object | Settings |
|---|---|
| Client `ok-byoh-pilot` | Public. Standard flow with PKCE S256 only. **Disabled:** direct access grants, implicit flow, device authorization grant, standard token exchange, CIBA, service accounts. Redirect URIs `http://127.0.0.1:8000/` and `http://127.0.0.1:18000/` only. |
| Client mappers (on this client only) | `groups`: group membership, no full path, in the ID token. Audience `ok-byoh-pilot`. **`amr`**: the authentication-method-reference mapper, in the ID token. |
| Group | `openkubes-platform-admins` |
| Users | `pilot-admin`: in the group, required action `CONFIGURE_TOTP`. `pilot-none`: no group, required action `CONFIGURE_TOTP`. |

### API server (E1 control plane only)

```yaml
apiVersion: apiserver.config.k8s.io/v1        # v1beta1 if v1.36.6 does not serve v1; recorded
kind: AuthenticationConfiguration
jwt:
- issuer:
    url: https://keycloak.ok-shared.internal/realms/openkubes
    audiences: [ok-byoh-pilot]
    certificateAuthority: <ok-shared-internal-ca PEM>
  claimValidationRules:
  # MFA is enforced by the API server itself: every pilot OIDC token must prove OTP.
  - expression: "has(claims.amr) && 'otp' in claims.amr"
    message: MFA (otp) required
  claimMappings:
    username: { claim: sub, prefix: "oidc:" }
    groups:   { claim: groups, prefix: "oidc:" }
  userValidationRules:
  - expression: "!user.username.startsWith('system:')"
    message: reserved username
```

Only Super Admins use OIDC on E1 (Developers use the Secret-bound ServiceAccount tokens of #615), so requiring MFA for every pilot OIDC token is both the simplest and the strictest rule.

**Fallback:** if Keycloak 26.6.4 does not emit `otp` in `amr` without a realm-wide flow change, the claim rule is **not** weakened and the realm is **not** changed. MFA then rests on Keycloak's default conditional OTP, verified by M2–M4, and the gap is recorded for the owner.

### Super Admin kubeconfig

A kubelogin v1.34.0 `exec` block:
- issuer as above, `--oidc-client-id=ok-byoh-pilot`;
- `--grant-type=authcode`, `--oidc-pkce-method=S256`;
- `--oidc-auth-request-extra-params=prompt=login`;
- `--token-cache-storage=disk` with a pilot-only `--token-cache-dir`.

It contains no token or secret.

### Checks (in order; the binding stays absent until M1–M4 pass)

| # | Check |
|---|---|
| R0 | The recovery certificate works. Discovery and JWKS succeed from the control plane. The cluster UID is recorded. |
| M1 | The owner signs in as `pilot-admin` and enrolls OTP. A read-only Admin API call shows an `otp` credential. The decoded ID token shows `iss`, `aud: ok-byoh-pilot`, `sub`, `groups: [openkubes-platform-admins]` and `amr` containing `otp`. |
| M2 | With a fresh browser session and an empty cache, sign-in without the OTP code is refused. A token without `otp` in `amr`, if one can be obtained, gets **401** from the API server (claim rule). |
| M3 | The realm browser flow's conditional OTP is read and recorded, not changed. |
| M4 | Bypass paths for `aud: ok-byoh-pilot`. Password grant, device grant and token exchange are refused (`unauthorized_client`). No other client emits that audience. Identity providers are absent, or their first-login flows enforce OTP. A refresh-token exchange keeps `amr`, or is re-checked by the claim rule. Tokens from any other client get 401. |
| T1 | `kubectl auth whoami` returns `oidc:<sub>` and `oidc:openkubes-platform-admins`, never the email. |
| T2 | `pilot-none`, with OTP, has no authority beyond discovery and self-checks. Without OTP it gets 401. |
| T3 | After the platform admin applies `admin-binding.yaml` (#615), `pilot-admin` administers the cluster: nodes, `kube-system`, RBAC. |
| T8 | Deleting the binding: the **same valid token** gets 403 on its next request. The latency is recorded. |
| T9 | Removing `pilot-admin` from the group: a token issued before the removal works until `exp` (the realm's existing lifespan, measured). A new token gets 403. |
| T10 | Expired, tampered, wrong-issuer and wrong-audience tokens get 401. |
| T11 | Watches already open during T8/T9 are observed and recorded, with no termination promise. |
| T12/T13 | The kubeconfig is an `exec` block only. The pilot cache directory is removed at the end. Nothing is written to `~/.kube/cache` or the keychain. |
| C1 | Remove the binding and confirm denial. Then delete `pilot-admin`, `pilot-none`, the group and the client `ok-byoh-pilot`. A read-only comparison confirms the realm otherwise matches its baseline. |
