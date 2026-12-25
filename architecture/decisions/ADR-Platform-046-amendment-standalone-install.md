# ADR-Platform-046 amendment · Standalone installation: Local identity, first administrator and PostgreSQL

**Date:** 2026-12-25
**Status:** Accepted by founder decision (2026-12-25, "Helm installation: External IdP optional"; "PostgreSQL"; architectural
direction approved by the founder on PR #642).
Resolves ADR-Platform-046 §16 Decision 1 for standalone installs under the §3.3 baseline and extends INV-037-1
accordingly. Each capability is enabled only after the evidence listed below is recorded. Everything else in
ADR-046, its amendments and ADR-037 is unchanged.

## Context
OpenKubes must install securely with one Helm chart and no external identity provider. Today a first administrator
needs either an IdP or a file-provisioned Bootstrap identity, and in-cluster Local sign-in needs a browser client
certificate or the single-operator DEV waiver (OK-258).

## Decision
1. **Local and OIDC, one security model.** A standalone install supports Local accounts, OIDC, or both (D-046-1).
   Authorization is identical: R1 assignments verified by Kubernetes authorization, server-side, fail-closed.
   There is no environment-specific security logic; the same codebase and chart run everywhere. Access is managed
   directly or through GitOps for both identity sources ([GitOps optional](ADR-Platform-046-amendment-gitops-optional.md)),
   and the direct path's records live in the same PostgreSQL (decision 4).
2. **Local MFA is mandatory.** Every Local account authenticates with password plus a possession factor:
   - TOTP (RFC 6238, SHA-1, 6 digits, 30 s, ±1 step), enrolled at first sign-in before any other API is usable;
   - or a pinned browser client certificate (existing OK-258 profile).

   TOTP secrets are encrypted with the existing session envelope keys, each time step is accepted once (replay
   refused), failures count against the existing durable throttle, and enrolment, reset and use are audited. An
   administrator can reset another account's factor (audited, revokes sessions); nobody can read a secret back.
   The password-only single-operator waiver remains DEV-only and is retired once TOTP is qualified.
3. **First administrator: attended, one-time, no bootstrap credential.** After `helm install` the Console has no
   account and refuses Local sign-in. The installer runs an attended command in the Console pod
   (`kubectl exec -it … -- openkubes-console bootstrap-admin --reason "…"`):
   - authority is Kubernetes RBAC on `pods/exec` in the release namespace (the installer's own credential);
   - username and password are read from a protected TTY prompt, never from flags, environment or files;
   - it performs the existing one-time `initialize` under the durable lock, refuses when any administrator exists,
     and writes the audit record in the same transaction (actor `bootstrap`, reason, pod);
   - the new administrator must enrol TOTP at first sign-in.

   There is no default password, generated admin secret, setup URL or persistent bootstrap identity. Offline
   recovery (§3.3) uses the same attended path with `recover`.
4. **PostgreSQL: bundled or external, one chart.** `postgresql.mode=bundled` deploys a single-instance PostgreSQL
   (official image, PVC, TLS from a chart-generated CA, generated credentials preserved across upgrades) for
   straightforward standalone installs. `postgresql.mode=external` takes a TLS connection reference. Both run the
   same migrations Job and least-privilege roles. No operator dependency is required.
5. **One chart.** `openkubes-console` renders the existing reviewed manifests (Deployment, Service, NetworkPolicy,
   ServiceAccount, migrations), chart-generated session keys and Console↔Producer mTLS. OIDC is configuration, not a
   separate variant.

## Preserved guarantees
- Authentication is not authority (D-046-2); Local accounts never authenticate to a Kubernetes API.
- Tenant isolation, credential protection (0600, no secret in flags or logs), fail-closed behaviour, audit.
- Last-administrator guard, durable throttle, short Local sessions, revision check per request (§3.3).

## Evidence before enabling
- TOTP: unit and HTTP negative tests (wrong, replayed, skewed, missing code; enrolment bypass; secret never returned).
- Bootstrap: second run refused; no TTY refused; audit row present; no credential in process arguments or logs.
- Helm: install, sign-in (Local + TOTP, and OIDC), registration, R1 rows and clean uninstall on a disposable kind
  cluster, for bundled and external PostgreSQL.
