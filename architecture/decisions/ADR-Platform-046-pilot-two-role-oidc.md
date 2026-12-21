# ADR-Platform-046 pilot exception · Two-role OIDC access (disposable DEV)

**Date:** 2026-12-21 (revision 3: owner's isolation clarifications added to revision 2)
**Status:** Proposed. Approved in principle by the owner. Implementation waits for the independent re-review.
**Tracking:** [OK-214](https://kubernauts.atlassian.net/browse/OK-214)
**Scope:** one disposable kind cluster, one disposable Keycloak, one namespace. Test identities and synthetic data only. There is no connectivity to production, Shared DEV or other local environments, and no credentials or data from them. Everything is removed after qualification.
**Timebox:** 2–3 person-days, including qualification.

## Decision

For this pilot only, Kubernetes access uses two roles:

- **Membership** comes from two Keycloak groups.
- **Identity** is the native API-server OIDC authentication.
- **Authority** is a static RBAC manifest kept in Git and applied by hand.

Whether ADR-046 is simplified permanently is a separate decision, made after qualification.

| Role | Keycloak group | Kubernetes subject | Grant |
|---|---|---|---|
| Super Admin | `openkubes-platform-admins` | Group `oidc:openkubes-platform-admins` | ClusterRoleBinding → `cluster-admin` |
| Developer | `openkubes-developers` | Group `oidc:openkubes-developers` | RoleBinding → **Role** `openkubes-developer`, namespace `app-dev` only |

## Relation to ADR-046 (pilot only)

| ADR-046 | Pilot position |
|---|---|
| D-046-2: target RBAC is the only authority | **Kept.** |
| D-046-6: no Kubernetes credential in the Console | **Kept.** The Console is not involved. |
| D-046-3: access intent through a GitOps PR with approval | **Excepted.** A static manifest in Git, applied with `kubectl apply` by the pilot operator. No AccessAssignment contract, renderer, approval gate or reconciler. |
| D-046-4 and §4: presets bound only by namespaced RoleBindings. "Any future cluster-scope preset needs a separate ADR with two-person approval." | **Excepted for one cluster-scope grant:** `cluster-admin` for the Super Admin group, on the disposable cluster only. **This exception requires two-person approval:** the owner, plus the independent reviewer approving this document on the PR. Both approvals are recorded on the PR before implementation. The Developer grant stays namespaced. |
| §4.1: admission policies P1–P3 | **Not used.** Pod Security `restricted`, a default-deny NetworkPolicy and the absence of RBAC, Namespace and Node verbs are the controls. |
| §3.1: issuer alias and trust map | **Reduced:** one test issuer, prefix `oidc:`, mapped from `sub` (never from email). |
| §7.1: effective-access inspection | Replaced by explicit `whoami` and `can-i` checks (§5). |
| MFA | ADR-046 does not define MFA for OIDC Kubernetes access. Its MFA requirements (§3.3, Decision 1) concern Local accounts, and this pilot uses no Local accounts. The owner's direction requires MFA for Super Admin access outside this pilot. **The absence of MFA here is a DEV-only exception, and it is not approval for production OIDC cluster administration.** |
| Local gateway amendment (OK-258, OK-261) | Not touched. |

## 1. Isolation (enforced and verified before Developer access exists)

**Docker:**
- A dedicated bridge network, `ok-access-pilot`, separate from the shared `kind` network. Docker isolates bridge networks from each other.
- The kind cluster is created on it with `KIND_EXPERIMENTAL_DOCKER_NETWORK=ok-access-pilot`.

**Published endpoints (loopback only):**
- The kind API server is published with `networking.apiServerAddress: 127.0.0.1`.
- Keycloak is published with `-p 127.0.0.1:8443:8443` only. Its management port is not published.
- **Check I1:** `docker port` lists exactly these two endpoints, both on `127.0.0.1`.

Isolation has two separate layers, verified separately:
- **The control plane** (the kind node and its API server) must reach Keycloak for OIDC discovery and JWKS retrieval.
- **Developer workloads** (pods in `app-dev`) must reach nothing.

**Kubernetes:**
- `app-dev` has a default-deny NetworkPolicy for both ingress and egress. It applies to pods only; the API server runs on the node's host network and is not affected.
- Developers can't change NetworkPolicies, because the Role grants no verbs on them.
- The CNI is kind's default kindnet, from the pinned node image (`kindnetd:v20250512-df8de77b` on the current okdev clusters; its ClusterRole includes `networkpolicies`). That it actually enforces policies is **proven by I2a**, not assumed.
- The test workload image is loaded into the node beforehand (`kind load`, pinned digest), so nothing needs to be pulled.

**No foreign credentials:**
- The script runs with a minimal environment and its own `KUBECONFIG` inside the pilot state directory.
- It never reads or writes `~/.kube/config` and never uses another kube context.
- It refuses to run if `docker context` is not the local default.

**Checks before the Developer RoleBinding is applied.** All probes are run by the admin and connect by IP address, so a DNS failure can't be mistaken for isolation.

| # | Check | Expected |
|---|---|---|
| I2a | **The CNI enforces NetworkPolicies.** A synthetic echo pod and a probe pod run in `app-dev`, both with `restricted`-compliant specs. Before the policy: the probe reaches the echo pod and the Keycloak container IP (positive control). After the default-deny policy: the same probes fail. | Reachable before, blocked after. If the positive control fails, or anything stays reachable after the policy, it's a **NO-GO**. The CNI is not changed within the pilot. |
| I2b | **Developer workloads are isolated.** With the policy in place, the probe pod fails to connect to the Keycloak container IP, the API server (service IP and node IP), the Docker host gateway (`host.docker.internal`, Console 8787), an `ok-local-*` node address and a public IP. | Every connection fails. |
| I2c | **The control plane keeps OIDC connectivity.** From the pilot node: `curl --cacert <pilot CA>` against `https://keycloak.localtest.me:8443/realms/pilot/.well-known/openid-configuration` and its `jwks_uri` both return 200. The API server log shows no OIDC provider errors after start. T1 later proves end-to-end token validation. | Discovery and JWKS succeed. |
| I2d | **The control plane is separated from other local environments.** From the pilot node, connections to the `ok-local-*` node addresses on the `kind` network fail, because Docker isolates the two bridge networks. | Connections fail. |

If any check fails, the script stops before Developer access is enabled, then tears everything down. Developer access is never enabled unless I2a–I2d pass.

**Not restricted, and stated as a limitation:** the pilot node itself may reach the Docker host and the internet. Docker Desktop provides this by default, and the control plane needs only Keycloak. Neither the node nor Keycloak holds any credential or data from outside the pilot.

## 2. Minimal configuration

- **Pinned images:**
  - kind node: the image pinned in ok-console `scripts/dev/okdev-clusters.sh`.
  - Keycloak: `quay.io/keycloak/keycloak:26.6.4@sha256:0aae0de7…cbce4`, the pin in ok-console `e2e/oidc/compose.yaml`.
  - The test workload image is pinned by digest.
- **Keycloak:**
  - TLS from a disposable CA. Network alias `keycloak.localtest.me` on `ok-access-pilot`.
  - Realm `pilot`, with groups `openkubes-platform-admins` and `openkubes-developers`.
  - Test users `alice` (Super Admin), `bob` (Developer) and `carol` (no group), each with a random password at setup, stored at mode 0600 in the state directory.
  - Client `kubernetes`: public, PKCE.
  - A `groups` mapper without full path, and audience `kubernetes`.
  - Access and ID token lifespan 120 s.
  - Direct access grants are enabled **for the test script only**. Tokens are fetched with `curl --resolve`, so no host DNS or hosts-file change is needed.
- **API server flags:**
  - `--oidc-issuer-url=https://keycloak.localtest.me:8443/realms/pilot`
  - `--oidc-client-id=kubernetes`
  - `--oidc-username-claim=sub`, `--oidc-username-prefix=oidc:`
  - `--oidc-groups-claim=groups`, `--oidc-groups-prefix=oidc:`
  - `--oidc-ca-file=<disposable CA>`
- **Namespace `app-dev`:**
  - Pod Security `restricted` for `enforce`, `warn` and `audit`, at version `latest`.
  - Default-deny NetworkPolicy.
  - The `default` ServiceAccount has `automountServiceAccountToken: false` and **no bindings**. No other ServiceAccount exists.
  - Synthetic data only: ConfigMaps and workloads with test values. No Secrets.
- **Role `openkubes-developer`:** namespaced in `app-dev`, pinned.

  | API group | Resources | Verbs |
  |---|---|---|
  | `apps` | deployments | get, list, watch, create, update, patch, delete |
  | `apps` | deployments/scale | get, update, patch |
  | `apps` | replicasets | get, list, watch |
  | `""` | pods | get, list, watch |
  | `""` | pods/log | get |
  | `""` | configmaps | get, list, watch, create, update, patch, delete |
  | `""` | services, events | get, list, watch (**Services read-only**) |

  **Deferred:**
  - Service writes, Secrets and direct pod creation;
  - exec, attach and port-forward;
  - jobs, PVCs, ingresses and NetworkPolicies;
  - ServiceAccounts, and everything cluster-scoped.

  `app-dev` is a **shared trust boundary**. Every Developer can manage every workload in it. A workload can only run as `default`, which has no token mounted and no permissions.

## 3. Ownership-scoped lifecycle: `pilot.sh up | test | down`

- **Labels and names.** Every object the script creates carries the label `io.openkubes.pilot=ok-access-pilot`: the Docker network, the Keycloak container, and the kind containers (by kind's own label `io.x-k8s.kind.cluster=ok-access-pilot`). The state directory is a fixed path under the pilot worktree, `.pilot-state/`, which Git ignores.
- **`down` removes only owned resources:**
  - the kind cluster named exactly `ok-access-pilot`;
  - containers and networks carrying the pilot label;
  - the state directory.

  It never prunes, never touches the `kind` network, other kind clusters or other containers, and never touches `~/.kube`.
- **Partial failures.** `up` registers an `EXIT`/`ERR` trap that calls the same `down`. Every step of `down` is idempotent and tolerates missing resources. All waits are bounded (each step ≤ 120 s; whole run ≤ 15 min).
- **Check C1, after `down`.** These must all be empty or absent:
  - pilot-labelled containers or networks;
  - the `ok-access-pilot` kind cluster;
  - `.pilot-state/`;
  - any pilot entry in `~/.kube`.

  The `ok-local-*` clusters must still be running. The 8787 database count baseline must be unchanged.
- **Reproducibility.** `up → test → down` runs twice in a row with the same result.

## 4. Acceptance checks (`pilot.sh test`)

Tokens are fetched for each test user, then decoded locally. Their claims are recorded in the evidence (no signature or secret material).

| # | Check |
|---|---|
| **Identity mapping** | |
| T1 | For each user, `kubectl auth whoami` returns username `oidc:` + the ID token's `sub`, and groups `oidc:` + the ID token's `groups` (plus `system:authenticated`). The username is never the email or `preferred_username`. |
| T2 | `carol`'s token has no `groups` entries for the two groups. She can do only discovery, `whoami` and `can-i` self-checks. |
| **Super Admin** | |
| T3 | `alice` can administer the cluster: nodes, `kube-system`, Namespaces, RBAC objects. |
| **Developer** | |
| T4 | `bob` can, in `app-dev`: create, scale, update and delete a Deployment; create, update and delete a ConfigMap; read Services, pods, logs and events. |
| T5 | `bob` is denied in `kube-system`, `default` and any other namespace. Also denied: cluster-wide reads of nodes, namespaces, clusterroles and clusterrolebindings; create, update or delete on Services, Secrets, Roles, RoleBindings, NetworkPolicies, ServiceAccounts and `serviceaccounts/token`; patch on the `app-dev` Namespace; direct pod creation; `pods/exec`, `pods/attach`, `pods/portforward`; `impersonate`, `escalate`, `bind`. |
| **No privileged workloads, no elevation** | |
| T6 | Deployments from `bob` that request privileged mode, hostPath, hostNetwork, hostPID, root or added capabilities produce no pods. PodSecurity rejects them, shown by the ReplicaSet `FailedCreate` events. A `restricted`-compliant Deployment runs. |
| T7 | `can-i --list` as `system:serviceaccount:app-dev:default` shows only the built-in defaults. No RoleBinding or ClusterRoleBinding names an `app-dev` ServiceAccount. Running pods have no ServiceAccount token mounted. |
| **Revocation (new requests; established connections not promised)** | |
| T8 | **RBAC revocation.** The admin deletes the Developer RoleBinding. `bob`'s next request with the same, still-valid token gets 403. Restoring the binding gives 200 again. |
| T9 | **Group removal.** `bob` is removed from `openkubes-developers`. A token issued **before** the removal still carries the group and is still authorized until its `exp`. This is recorded as actual behaviour, with the measured time. A token issued **after** the removal has no group and gets 403. |
| T10 | **Token expiry.** After `exp` (plus clock-skew tolerance), the pre-removal token gets 401. Tampered, wrong-audience and foreign-issuer tokens also get 401. |
| T11 | **Established connection.** A watch opened by `bob` before T8 and T9 is observed and its behaviour recorded. There is no assertion that it is terminated. |
| **Credentials and cache** | |
| T12 | The generated user kubeconfig contains only a kubelogin `exec` block, with `--token-cache-dir` inside `.pilot-state/`. It has no token, password, client secret or client certificate. |
| T13 | **Cache cleanup.** Tokens and kubelogin caches exist only under `.pilot-state/` at mode 0600 or 0700. After `down` (C1), none remain, and nothing was written to `~/.kube/cache`. |
| **Isolation and lifecycle** | |
| I1, I2a–I2d, C1 | As defined in §1 and §3. |

## 5. Known limitations

1. **Revocation acts on new requests only.**
   - Group removal takes effect at token expiry (120 s in the pilot; production lifetimes are a later decision).
   - RBAC removal is immediate for new requests.
   - Established watches and streams are not guaranteed to end.
2. **No MFA, and direct access grants are on.** Both are DEV-only.
3. **A Keycloak administrator controls all Kubernetes access.**
4. **Admin mistakes are caught by review only:** no admission policies.
5. **One namespace, no team separation.** Developer rights are deliberately minimal.
6. **kind only.** Talos and RKE2 are not qualified, Outbound-only clusters are not supported, and there is no Console integration.
7. **The pilot node is not egress-restricted** (Docker Desktop default). Only Developer workloads are isolated by NetworkPolicy, and that enforcement is proven by I2a.
8. **Public DNS for `localtest.me`.** It is needed only for an optional manual kubelogin sign-in from the host. The scripted checks don't use public DNS.

## Exit

- **GO** requires every check (I1, I2a–I2d, T1–T13, C1) to pass, recorded evidence, and no open high finding from the independent reviewer.
- **NO-GO** on any failed isolation, denial or cleanup check (I1, I2a–I2d, T2, T5–T7, T13, C1). The pilot is torn down and nothing is carried forward.
- After GO, the long-term ADR-046 simplification is proposed separately.
