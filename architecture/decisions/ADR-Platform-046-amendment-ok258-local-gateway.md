# ADR-Platform-046 amendment · Local Kubernetes access

**Date:** 2026-12-18
**Status:** Accepted for implementation and disposable qualification ([#593](https://github.com/openkubes/openkubes/pull/593), 2026-12-18); live DEV and production need separate decisions.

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
