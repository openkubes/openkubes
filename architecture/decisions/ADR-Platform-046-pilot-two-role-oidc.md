# ADR-Platform-046 pilot exception · Two-role OIDC access on ok-mgmt

**Date:** 2026-12-21 (revision 4: target environment ok-mgmt; all kind-specific content removed)
**Status:** Proposed. The owner approved ok-mgmt in principle. Implementation waits for independent approval of this revision and an agreed change window.
**Tracking:** [OK-214](https://kubernauts.atlassian.net/browse/OK-214), reusing [OK-99](../../docs/ok-mgmt-oidc-rollout.md)
**Timebox:** 0.5–1 person-day, including qualification.

## Decision

Qualify a two-role Kubernetes access model on **ok-mgmt**. Everything used already exists:

- ok-mgmt's live API-server OIDC (OK-99): `--authentication-config`, issuer `https://keycloak.ok-shared.internal/realms/openkubes`, audience `ok-mgmt`, prefix `oidc:` on username and groups;
- the shared Keycloak, realm `openkubes`, client `ok-mgmt`, which is public, uses PKCE, and has its groups mapper;
- Cilium.

Everything added is **dedicated, additive and removable**.

| Role | Keycloak group (new) | Kubernetes subject | Grant on ok-mgmt |
|---|---|---|---|
| Super Admin | `openkubes-platform-admins` | Group `oidc:openkubes-platform-admins` | ClusterRoleBinding `openkubes-pilot-platform-admins` → `cluster-admin`. **Applied only after MFA is verified (§3).** |
| Developer | `openkubes-developers` | Group `oidc:openkubes-developers` | RoleBinding → Role `openkubes-developer` in `pilot-app-dev` |

**Test users:**
- `pilot-admin`: member of `openkubes-platform-admins`, with OTP.
- `pilot-dev`: member of `openkubes-developers`, no MFA.
- `pilot-none`: no group.

Existing groups, including `platform-admins`, are **not** reused, so no existing identity gains authority.

## Unchanged (explicit)

These stay exactly as they are:

- control plane: the API-server flags and the authentication configuration file;
- Talos machine config, Cilium, networking;
- realm-wide Keycloak settings: token and session lifespans, authentication flows, required actions, identity providers;
- the `ok-mgmt` client and every other client;
- existing users, groups, bindings and workloads;
- the Console, RC.48, and ok-console #252/#253.

## Relation to ADR-046 (pilot only)

| ADR-046 | Pilot position |
|---|---|
| D-046-2: target RBAC is the only authority | **Kept.** |
| D-046-6: no Kubernetes credential in the Console | **Kept.** The Console is not involved. |
| D-046-3: GitOps intent | **Excepted.** Static manifests in this PR, applied by hand with an operator context during the change window. |
| D-046-4 and §4: "Any future cluster-scope preset needs a separate ADR with two-person approval" | **Excepted for one grant:** `cluster-admin` for `oidc:openkubes-platform-admins`, whose only member is `pilot-admin`. **Two-person approval:** the owner and the independent reviewer, both recorded on this PR before the binding is applied. |
| §4.1: admission policies P1–P3 | **Not used.** The controls are Pod Security `restricted`, a default-deny NetworkPolicy, and the absence of RBAC, Namespace and Node verbs. |
| MFA | ADR-046 §3.3 and Decision 1 cover Local accounts. For this pilot, the owner requires MFA for the test Super Admin; Developers need none. |

## 1. Objects (`platform/access/pilot/`)

`access.yaml`, applied with `kubectl apply --server-side`. Every object carries the label `access.openkubes.io/pilot=two-role`.

- **Namespace `pilot-app-dev`:**
  - `pod-security.kubernetes.io/{enforce,warn,audit}=restricted`, at version `latest`;
  - a default-deny NetworkPolicy for ingress and egress;
  - the `default` ServiceAccount has `automountServiceAccountToken: false` and no bindings.
- **Role `openkubes-developer`** in `pilot-app-dev`, with no `aggregationRule`:

  | API group | Resources | Verbs |
  |---|---|---|
  | `apps` | deployments | get, list, watch, create, update, patch, delete |
  | `apps` | deployments/scale | get, update, patch |
  | `apps` | replicasets | get, list, watch |
  | `""` | pods | get, list, watch |
  | `""` | pods/log | get |
  | `""` | configmaps | get, list, watch, create, update, patch, delete |
  | `""` | services, events | get, list, watch |

  **Deferred:**
  - Service writes, Secrets and direct pod creation;
  - exec, attach and port-forward;
  - jobs, PVCs and ingresses;
  - NetworkPolicies, ServiceAccounts, and everything cluster-scoped.

  `pilot-app-dev` is a shared trust boundary. It holds synthetic data only.
- **RoleBinding `openkubes-developers`** → Role `openkubes-developer`, subject Group `oidc:openkubes-developers`.
- **`admin-binding.yaml`**, applied separately and only after §3 passes: ClusterRoleBinding `openkubes-pilot-platform-admins` → `cluster-admin`, subject Group `oidc:openkubes-platform-admins`.

The Keycloak changes are targeted Admin REST calls through the same port-forward and Vault-escrowed admin credential as OK-99:

- create the two groups;
- create the three users with required action `CONFIGURE_TOTP` for `pilot-admin` only;
- add the memberships.

The existing `make realm` target is **not** used, because it also reconciles existing clients.

## 2. Before anything is applied: baseline, isolation plan, rollback

1. **Change window.** Agreed with Codex and Suchit (ok-mgmt and Keycloak users), announced on OK-214. About 60 minutes.
2. **Baseline** (read-only, saved to evidence). Each list is hashed and its count recorded.
   - **ok-mgmt:**
     - the API-server flags;
     - nodes and readiness;
     - namespaces;
     - every ClusterRoleBinding and RoleBinding as a sorted (kind, namespace, name, roleRef, subjects) list;
     - the existing `oidc:` bindings;
     - Cilium status.
   - **Keycloak:**
     - realm token and session lifespans;
     - the browser and direct-grant flows;
     - required actions and identity providers;
     - the group list;
     - for every client: `directAccessGrantsEnabled`, `standardFlowEnabled`, device grant, standard token exchange, `serviceAccountsEnabled`, `publicClient`, and its protocol mappers (looking for any audience mapper that emits `ok-mgmt`);
     - the user count.
3. **Targeted rollback**, prepared and dry-run before apply. `rollback.sh` with a bounded timeout and owned objects only:
   - delete the ClusterRoleBinding `openkubes-pilot-platform-admins`;
   - delete the namespace `pilot-app-dev`, which removes its Role, RoleBinding, NetworkPolicy and workloads;
   - delete the Keycloak users `pilot-admin`, `pilot-dev` and `pilot-none`, and the groups `openkubes-platform-admins` and `openkubes-developers`.

   Each deletion is selected by exact name, plus the pilot label where one exists. The script then re-runs the baseline and compares it. The ClusterRoleBinding can be deleted in seconds, independently of everything else, as the emergency lever.
4. **Go or no-go gates before Developer access:**
   - the namespace and NetworkPolicy exist;
   - isolation check N1 (§4) passes;
   - and only then is the Developer RoleBinding applied.

## 3. MFA gate for the test Super Admin

All of these must pass **before** `admin-binding.yaml` is applied.

| # | Check | Expected |
|---|---|---|
| M1 | The owner signs in **interactively** as `pilot-admin` through kubelogin on client `ok-mgmt`. The required action enrolls an OTP authenticator. A read-only Admin API call confirms the user has an `otp` credential. | OTP credential present |
| M2 | A second sign-in without the OTP code | Refused at the OTP step |
| M3 | Realm browser flow, read-only: its conditional OTP subflow (`Condition - user configured`) is `CONDITIONAL`, and the OTP form inside it is `REQUIRED`. This is Keycloak's default, verified here, not changed. | Matches |
| M4 | **Bypass paths for an `ok-mgmt`-audience token, read-only plus negative tests:** | |
| | a) Password grant on `ok-mgmt` | `unauthorized_client` (`directAccessGrantsEnabled=false`, provisioning default) |
| | b) Device authorization grant on `ok-mgmt` | Disabled, and refused |
| | c) Standard token exchange into audience `ok-mgmt`, from `ok-mgmt` and from any other client | Disabled on every client, and refused |
| | d) Any other client whose audience mapper or client scope emits `aud: ok-mgmt` | None found in the baseline |
| | e) `serviceAccountsEnabled` on `ok-mgmt` | `false` |
| | f) Identity providers or brokered first-login flows in the realm | None. If any exist, their flows are recorded, and the gate fails unless they enforce OTP. |
| | g) A password grant on any other direct-grant-enabled client, for `pilot-admin` | The resulting token's `aud` is not `ok-mgmt`. The API server refuses it with 401. |

If any M check fails, the ClusterRoleBinding is not applied and the Super Admin part is **NO-GO**. The Developer part can still be qualified. Nothing is changed in Keycloak to make a check pass: no realm or client change, so it is reported instead.

**Residual risk, stated:** a Keycloak realm administrator can still impersonate users or change flows. That is an existing trust in Keycloak administrators, and the pilot does not change it.

## 4. Qualification checks

Tokens come from interactive kubelogin sign-ins on client `ok-mgmt` (authorization code with PKCE; OTP for `pilot-admin`). The kubelogin cache directory is a dedicated, temporary directory that is removed afterwards.

| # | Check |
|---|---|
| **Isolation** | |
| N1 | **Cilium enforces the policy, and Developer workloads are isolated.** An admin-run synthetic probe and an echo pod in `pilot-app-dev`, with `restricted`-compliant specs and IP targets. **Before** the default-deny policy, the probe reaches the echo pod (positive control). **After** it, connections fail to: the echo pod, the API server, the Keycloak MetalLB address, a pod IP in another namespace, and a public IP. The control plane's OIDC path is unaffected (I1). |
| I1 | Control-plane OIDC still works: unchanged API-server flags, and T1 passes. |
| **Identity** | |
| T1 | `kubectl auth whoami` returns `oidc:` + the ID token's `sub`, and `oidc:` + its `groups`, for each test user. The username is never the email. |
| T2 | `pilot-none` can't act in `pilot-app-dev` or anywhere else. Only discovery and self-checks work. |
| **Super Admin (only after §3)** | |
| T3 | `pilot-admin` can administer the cluster: nodes, `kube-system`, RBAC. Shown with **read and dry-run only** (`--dry-run=server`) outside the pilot namespace. Nothing outside the pilot is changed. |
| **Developer** | |
| T4 | `pilot-dev` can, in `pilot-app-dev`: create, scale, update and delete a Deployment; manage ConfigMaps; read Services, pods, logs and events. |
| T5 | `pilot-dev` is denied in every other namespace. Also denied: cluster reads of nodes, namespaces and RBAC objects; Service, Secret, Role, RoleBinding, NetworkPolicy, ServiceAccount and `serviceaccounts/token` writes; Namespace patches; direct pods; `exec`, `attach`, `portforward`; `impersonate`, `escalate`, `bind`. |
| T6 | Privileged, hostPath, hostNetwork, hostPID, root and added-capability Deployments get no pods (PodSecurity `FailedCreate`). A compliant Deployment runs. |
| T7 | `default` in `pilot-app-dev` has only built-in permissions and no bindings. Pods have no token mounted. |
| **Revocation (new requests; open connections not promised)** | |
| T8 | Deleting the RoleBinding denies `pilot-dev`'s **same valid token** (403). Restoring the binding allows it again. |
| T9 | Removing `pilot-dev` from the group: a token issued before the removal keeps working until `exp`. This actual behaviour is recorded with the realm's **existing** lifespan, which is not changed. A token issued after the removal gets 403. |
| T10 | An expired token gets 401. So do a tampered token and a token with a wrong audience (for example from another client). |
| T11 | An open watch during T8 and T9 is observed and recorded. There is no promise it ends. |
| **Credentials** | |
| T12 | The test kubeconfig contains only a kubelogin `exec` block (`--token-cache-dir` set to the temporary directory). It has no token, password, client secret or certificate. |
| T13 | Afterwards, no pilot token or cache remains on the workstation. |
| **Preservation** | |
| P1 | After qualification, the baseline matches again, apart from the declared pilot objects. No existing binding, group, client, flow or lifespan changed. Existing `oidc:` users and x509 access still work (read-only check). |

## 5. After qualification

- The owner decides whether to **keep** the two groups and bindings as the first live increment, or **roll back** (§2.3).
- In either case, the test users are deleted (or their passwords are rotated and they are disabled).
- The long-term ADR-046 simplification is proposed separately.

## Limitations

1. **Revocation acts on new requests.** Group removal takes effect at token expiry, with the realm's unchanged lifespan. Open streams are not guaranteed to end.
2. **Keycloak administrators remain fully trusted.** They can impersonate users and change flows.
3. **Developers have no MFA**, by decision.
4. **Admin mistakes are caught by review only:** no admission policies.
5. **One namespace, no team separation.**
6. **ok-mgmt has a single control plane.** The pilot doesn't touch it, but ok-mgmt availability bounds the pilot.
7. **Workstation prerequisites** (OK-99 precedent): WireGuard to ok-mgmt and Keycloak, and a hosts entry for `keycloak.ok-shared.internal`.
