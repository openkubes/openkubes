# ADR-Platform-046 pilot exception · Two-role OIDC access (disposable DEV)

**Date:** 2026-12-21
**Status:** Proposed. Needs independent review and owner approval **before** implementation.
**Tracking:** [OK-214](https://kubernauts.atlassian.net/browse/OK-214)
**Scope:** one disposable kind cluster and one disposable Keycloak. No production or Shared DEV connectivity, credentials or data. Removed after qualification.

## Decision

For this pilot only, Kubernetes access uses two roles:

- **Membership** comes from two Keycloak groups.
- **Kubernetes sees** them through native API-server OIDC authentication.
- **Authority** is a static RBAC manifest kept in Git and applied by hand.

The pilot result decides whether ADR-046 is simplified permanently. That simplification is a separate decision, made after qualification.

| Role | Keycloak group | Kubernetes subject | Grant |
|---|---|---|---|
| Super Admin | `openkubes-platform-admins` | Group `oidc:openkubes-platform-admins` | ClusterRoleBinding → `cluster-admin` |
| Developer | `openkubes-developers` | Group `oidc:openkubes-developers` | RoleBinding → `openkubes-developer`, only in namespace `app-dev` |

## Exceptions to ADR-046 (pilot only)

| ADR-046 | Pilot exception |
|---|---|
| D-046-3, GitOps intent | Static manifests in Git, applied with `kubectl apply` by the pilot operator. No AccessAssignment contract, renderer, approval gate or reconciler. |
| D-046-4, namespaced presets only | One cluster-scope grant: `cluster-admin` for the Super Admin group. Two roles replace the three presets. |
| §3.3, Decision 1 (MFA) | **No MFA in this pilot.** This is a DEV-only exception. It does **not** approve OIDC cluster administration without MFA anywhere else. |
| §4.1, P1–P3 | No admission policies. Pod Security `restricted` on `app-dev` is the only workload control. |
| §3.1, issuer alias and trust map | One test issuer, prefix `oidc:`. |
| §7.1, effective-access inspection | Replaced by `kubectl auth whoami` and `can-i` checks during qualification. |

The pilot keeps:

- **D-046-2:** target Kubernetes RBAC is the only authority.
- **D-046-6:** no Console change and no Kubernetes credential in the Console.
- The Local gateway amendment, which this pilot does not touch.

## Minimal configuration

- **Isolation:**
  - The kind cluster `ok-access-pilot` runs on its own Docker network, `ok-access-pilot`.
  - Kubernetes is pinned to the kind node image already pinned in ok-console `scripts/dev/okdev-clusters.sh`.
  - Its kubeconfig is written to the pilot state directory, never `~/.kube/config`.
  - The existing `ok-local-*` clusters, Console 8787 and Shared DEV are not touched.
- **Keycloak:**
  - Image `quay.io/keycloak/keycloak:26.6.4@sha256:0aae0de7…cbce4`, the same pin as ok-console `e2e/oidc/compose.yaml`.
  - HTTPS with a disposable CA, on the pilot network with the alias `keycloak.localtest.me`, and published only on `127.0.0.1:8443`.
  - Realm `pilot`, holding the two groups and three test users: `alice` (Super Admin), `bob` (Developer) and `carol` (no group).
  - Each user gets a random password at setup. Passwords are stored in the pilot state directory with mode 0600.
  - Client `kubernetes`: public, PKCE.
  - `groups` mapper without full path; audience `kubernetes`.
  - Access and ID token lifespan 120 s, kept short so the test can observe expiry.
  - Direct access grants are enabled **for the test script only**: it fetches tokens with `curl --resolve`, with no host DNS change. The interactive kubelogin path stays the documented user path.
- **API server flags:**
  - `--oidc-issuer-url=https://keycloak.localtest.me:8443/realms/pilot`
  - `--oidc-client-id=kubernetes`
  - `--oidc-username-claim=sub`, `--oidc-username-prefix=oidc:`
  - `--oidc-groups-claim=groups`, `--oidc-groups-prefix=oidc:`
  - `--oidc-ca-file=<disposable CA>`
- **Namespace `app-dev`:** Pod Security `restricted` for `enforce`, `warn` and `audit`, at `latest`.
- **ClusterRole `openkubes-developer`:** minimal, pinned, with no `aggregationRule`.

  | API group | Resources | Verbs |
  |---|---|---|
  | `apps` | deployments | get, list, watch, create, update, patch, delete |
  | `apps` | deployments/scale | get, update, patch |
  | `apps` | replicasets | get, list, watch |
  | `""` | pods | get, list, watch |
  | `""` | pods/log | get |
  | `""` | services, configmaps | get, list, watch, create, update, patch, delete |
  | `""` | events | get, list, watch |

  **Deferred:**
  - Secrets, and direct pod creation;
  - exec, attach and port-forward;
  - jobs, PVCs and ingresses;
  - ServiceAccounts, and everything cluster-scoped.

  The namespace is a **shared trust boundary**. Every Developer can manage every workload in it, and a workload runs as any ServiceAccount of the namespace. The only ServiceAccount there is `default`, which has no bindings.

## Acceptance (scripted: `pilot.sh up | test | down`, bounded timeouts)

| # | Demonstration |
|---|---|
| A1 | `alice`: `whoami` shows `oidc:<sub>` and `oidc:openkubes-platform-admins`. She can administer the cluster: nodes, `kube-system`, RBAC. |
| A2 | `bob`: `whoami` shows group `oidc:openkubes-developers`. In `app-dev` he can create, scale, update and delete a Deployment, and manage Services and ConfigMaps. He can read pods, logs and events. |
| A3 | `bob` is denied in `kube-system` and `default`. He is denied cluster-wide reads of nodes, namespaces and clusterroles. He is denied create/patch on Roles, RoleBindings, ClusterRoleBindings, Namespaces (including `app-dev` labels) and Nodes. Also denied: `impersonate`, `escalate`, `bind`, Secrets, `pods/exec`, `pods/portforward`, and direct pod creation. |
| A4 | A Deployment by `bob` that asks for privileged mode, hostPath, hostNetwork or root gets no pods. PodSecurity rejects them, shown by the ReplicaSet `FailedCreate` event. The `default` ServiceAccount of `app-dev` has no permissions beyond the defaults (`can-i --list`). No binding in the cluster names an `app-dev` ServiceAccount. |
| A5 | `carol` (authenticated, no group) can only do discovery and `whoami`. Requests with a tampered token, a wrong-audience token or an expired token are rejected (401). |
| A6 | **RBAC revocation:** an admin deletes the Developer RoleBinding. `bob`'s next request with the **same valid token** is denied (403). Restoring the binding allows him again. |
| A7 | **Group removal:** `bob` is removed from `openkubes-developers`. His already-issued token keeps the group until it expires (at most 120 s, measured and recorded). A newly issued token no longer contains the group, so its requests are denied. |
| A8 | **Established connections:** a watch opened by `bob` before revocation is observed and its behaviour recorded. No promise is made that open connections are terminated. |
| A9 | The generated user kubeconfig contains only a kubelogin `exec` block. It has no token, password, client secret or client certificate. |
| A10 | `pilot.sh down` removes the cluster, the Keycloak container, the pilot network and the state directory. Afterwards no `ok-access-pilot` resource exists, and the `ok-local-*` clusters and 8787 are unchanged. Running `pilot.sh up` again reproduces the environment. |

**Documented, not tested in the pilot:**

- The interactive kubelogin sign-in, an optional manual step. On the host, `localtest.me` resolves to 127.0.0.1 through public DNS, and kubelogin must be installed with a pinned version.

## Known limitations

1. **Revocation affects new requests only.**
   - Group removal takes effect when the token expires (120 s in the pilot; production lifetimes are a later decision).
   - RBAC removal is immediate for new requests.
   - Open watches and streams are not guaranteed to end.
2. **No MFA, and direct access grants are on.** Both are DEV-only.
3. **A Keycloak administrator controls all Kubernetes access.**
4. **Admin mistakes are caught by review only:** no admission policies.
5. **One namespace, no team separation.**
6. **kind only.** Talos and RKE2 are not qualified, Outbound-only clusters are not supported, and there is no Console integration.

## Exit

- **GO:** every check from A1 to A10 passes, and the independent review has no open high finding.
- After GO, propose the long-term ADR-046 simplification separately: two roles, static RBAC, Keycloak groups, gateway frozen.
- **NO-GO** on any failed denial (A3–A5). In that case the pilot is torn down and nothing is carried forward.
