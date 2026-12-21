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
