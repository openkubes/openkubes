# ADR-Platform-046 amendment · Local Kubernetes access

**Date:** 2026-12-18
**Status:** Accepted for implementation and disposable qualification ([#593](https://github.com/openkubes/openkubes/pull/593), 2026-12-18); live DEV and production need separate decisions. Amended 2026-12-18 to add the default-off `password-single-operator` assurance mode (see *Authentication assurance modes*); its single-operator live DEV activation and personal acceptance were completed and then torn down. Multi-operator and production use still need separate decisions.

**Tracking** · [OK-258](https://kubernauts.atlassian.net/browse/OK-258)

**Decision** · The owner approved implementation and disposable qualification for one ordinary Local operator, one workload cluster and one namespace. Live DEV activation and production use require separate decisions.

## Scope of the amendment

ADR-Platform-046 defers Kubernetes impersonation for Local users and excludes a generic Kubernetes API proxy. Allow a dedicated, opt-in Kubernetes access listener for a narrower case. The first release permits discovery and pod get/list in one owner-authorized namespace. A request must pass both the gateway's path allowlist and effective Kubernetes RBAC for the impersonated user, including the target's exact-user RoleBinding. The gateway credential can impersonate one exact username. It has no group, extra, UID or broad user impersonation grants. Kubernetes adds `system:authenticated` to the impersonated user; bindings to that group also affect effective access. The read-only Producer remains an observer, and lifecycle and connection registration confer no credential issuance authority.

## Per-installation trust

A cluster owner enables one Access Capability for a specific installation, environment, tenant, active enrollment ID and Kubernetes UID. The operator is an explicitly bound identity expressed as an authority and immutable subject. The target operator independently verifies API URL, TLS hostname, public CA and leaf pin against the target cluster UID. The owner provisions the impersonation binding and the namespace Role and RoleBinding through the established configuration path. The current enrollment and evidence must remain valid during gateway use. The initial adapter accepts an Outbound-connected workload. That observation path is independent of the gateway's private route to the API.

Console performs authentication, tenant and access-profile checks. The gateway accepts only short-lived, purpose-specific kubeconfig tokens and never accepts a Console cookie or evidence payload as a credential. The forwarding runtime uses the configured target credential and constructs Kubernetes requests and the impersonated subject itself. The target bearer token, browser session credential and workstation gateway token have separate audiences and uses. A forked worker handles the target credential in the same container and under the same OS user as the BFF; this is process separation, not credential isolation. Only a revocable token digest and bounded correlation records are kept in the installation's existing PostgreSQL database. The centrally observed cluster catalogue stays the source of cluster identity.

## Shared capability

The one implementation ships with OpenKubes Console. Console remains the operating interface for Console users, including eligible users arriving from Kubernautic. Independent Console installations own their own authorization, evidence, credentials and audit. The reusable runtime consumes a verified authorization result bound to its profile revision and exact Kubernetes username. It is independent of how the caller logged in. Any future federated adapter must verify the issuer and identity under the target installation's policy and map the immutable subject before producing that decision. The merged credential-free kubelogin path remains available as a separate federated method. This amendment introduces no Portal API, shared cross-installation authority, new registry, or production Local login profile.

## Lifecycle and failure

Local tokens expire after at most 15 minutes and never outlive their issuing session. Re-downloading for the same session rotates the gateway token. Session revocation, account disablement, enrollment revocation and stale identity evidence deny further requests. The BFF caches its first successful profile load. Each activation forks a new worker that re-reads the profile file and must match the cached revision. A changed revision therefore makes reactivation fail closed until the BFF restarts and loads it. An active worker does not pick up file edits: restart the BFF or drain the old gateway before relying on the change to deny existing grants. Every successful activation gets a new generation, so grants from previous activations are rejected even when the profile revision is unchanged. Every allowed operation has a durable pre-forward audit event. Results are returned only after the outcome is recorded and the grant is rechecked. The target API audits both its gateway identity and the impersonated user. Unavailable trust, authorization, audit or transport denies access. The initial workload and transport bounds exclude watch streams and request upgrades. Production qualification must validate publicly supported Local authentication, tenant and credential isolation, operational controls and rollback.

## Credential lifecycle (OK-261, amended 2026-12-19)

Tracking · [OK-261](https://kubernauts.atlassian.net/browse/OK-261). This section supersedes the first two sentences of *Lifecycle and failure*, the generation-based rejection of grants after reactivation, and the "short-lived" qualifier for workstation tokens in *Per-installation trust*. Everything else in this amendment is unchanged.

- **Independent credential.** Downloading still requires a signed-in Local session, CSRF and the same eligibility checks. The issued gateway credential is then independent of that session: logout, session expiry, Console restart and worker or listener reactivation do not revoke it. The default lifetime is 30 days. Re-downloading replaces the account's previous credential for the same access profile.
- **Revocation at use.** Every request rechecks the credential (not revoked, not expired, current access-profile revision), the pinned operator and its enabled Local account, the active and freshly observed enrollment and native target RBAC. Account disablement, removal from or rotation of the access profile, enrollment revocation and RBAC removal therefore deny access at the next request. A self-service *Revoke kubeconfig* action revokes the account's credentials explicitly, and it works while the gateway or worker is unavailable. Operational rollback revokes all credentials of the retired profile in the database.
- **Storage and audit.** Credentials live in `ok_console.local_gateway_credentials` (migration 013), keyed by grant ID and bound to the Local account ID and profile revision. Only the SHA-256 digest of the token is stored. Issuance, replacement and revocation are audited in the existing insert-only audit without the token. The session-bound `local_gateway_tokens` table is no longer issued or accepted.
- **Installation policy.** A Super Admin sets the lifetime of *new* credentials to a finite number of days (default 30) or to *Never expires* (`expires_at` NULL). A Super Admin is an Administrator who may also change installation policy and grant or remove Super Admin; the first initialized administrator is one, and the last enabled Super Admin cannot be demoted or disabled. Policy changes never extend credentials that were already issued, non-expiring credentials remain revocable, and every change is audited with its new value (migration 014). Production assurance requirements remain separate.
- **Worker credential.** The gateway's own target credential stays short-lived (at most one hour) and separate from user credentials. The worker renews it automatically with a TokenRequest for its dedicated ServiceAccount over the pinned target TLS once a third of its lifetime remains; the target RBAC permits only `create` on `serviceaccounts/token` for that ServiceAccount. Renewal never extends user authorization, and deleting the ServiceAccount or its renewal binding stops renewal and invalidates every worker token.
- **Future.** Multiple independently revocable credentials per user and cluster are recorded as [OK-262](https://kubernauts.atlassian.net/browse/OK-262).

## Authentication assurance modes

The in-cluster profile selects its authentication assurance with `OK_CONSOLE_LOCAL_IDENTITY_ASSURANCE`:

- **`client-cert` (default).** The ordinary Local password plus a pinned browser client certificate, verified by Console at TLS — the original possession-factor profile.
- **`password-single-operator` (default-off, opt-in).** The ordinary Local password together with the server-side PostgreSQL session, CSRF and same-origin check authenticates the one pinned operator; no browser client certificate is required. It additionally requires an explicit single-operator assertion (`OK_CONSOLE_LOCAL_SINGLE_OPERATOR=true`) and forbids the client-certificate settings, so the two modes cannot be confused.

This mode delivers the simplest secure Local Get Kubeconfig for a **trusted single-operator DEV installation on a private endpoint**, served from a dedicated read-only Local-access Console kept separate from the canonical Console that owns OIDC, exceptional sign-in and the Outbound receiver. Everything after sign-in is unchanged from the default mode: the at-most-15-minute revocable grant that never outlives its session, exact-user impersonation, native target RBAC, the worker-held target credential, durable insert-only audit, and generation-based revocation.

Assurance is lowered only at the authentication step and only for this scope. A possession factor — browser client certificate, WebAuthn, or cluster OIDC via the federated kubelogin path — remains **required** before more than one operator, production use, or any publicly reachable endpoint. The single-operator DEV activation and the owner's personal acceptance of this mode were completed on 2026-12-18 (OK-258 D-i), after which the temporary deployment was removed, the issued credentials revoked and the canonical environment verified healthy. Generalizing to multiple Local users and multiple clusters is tracked separately and is not authorized by this amendment.

### Canonical private DEV Console

The owner approves a default-off canonical variant for one ordinary Local operator, one
explicitly approved workload cluster and one namespace on private ok-shared DEV. The
existing Console URL, OIDC, break-glass, enrollment lifecycle and Outbound receiver stay
in use. The Local login form is an explicit choice and uses the existing ordinary Local
endpoint. Its database login sees one ordinary operator, only that operator's Local
sessions and grants, and read-only enrollment. It cannot access OIDC transactions. The
canonical database login keeps its existing grants.

The canonical HTTPS route /ok258-kubernetes forwards to the separate gateway listener.
The gateway validates the exact prefix, rejects browser cookies and Origin headers, and
accepts only scoped gateway bearer tokens. Requests never enter the Console session
handler. The private ingress uses the existing trusted TLS identity. The dedicated
worker retains mutual TLS to the Console and exclusive custody of the short-lived
target credential. Scope and authorization checks, native RBAC and durable audit remain
mandatory. The existing distinct-origin isolated mode is unchanged.

This first enabled DEV window uses one gateway-active canonical replica because lease
generation belongs to an in-process gateway activation. Restore the original replica
count when disabling the extension. Outbound and ordinary Console servicing use
independent listeners and do not depend on worker availability. A successfully revoked
session is cleared in the browser even if the secondary authentication audit insert
fails. The response retains a distinct failure code and the committed session
revocation remains available for audit reconciliation.

No expansion to public endpoints, production, additional Local operators, clusters or
namespaces is authorized by this amendment.
