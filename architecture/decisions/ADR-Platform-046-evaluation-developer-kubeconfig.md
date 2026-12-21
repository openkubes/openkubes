# ADR-Platform-046 evaluation · Plugin-free Developer kubeconfig: native bound tokens vs Access Gateway

**Date:** 2026-12-21
**Status:** Evaluation and qualification plan for joint review (Claude and Codex). **No Console change, no gateway retirement, no implementation.** The architecture decision follows the native qualification.
**Tracking:** [OK-214](https://kubernauts.atlassian.net/browse/OK-214). Related: #614 (the OIDC/MFA pilot on ok-mgmt, unchanged), ok-console #252/#253 (frozen).

## Requirement

- Developers need only Console access and stock `kubectl`: no kubelogin and no other plugin.
- Credentials have a bounded lifetime and can be revoked individually and all at once.
- Native Kubernetes RBAC is authoritative.
- **Each Developer is isolated to their own namespace(s).**
- Super Admins stay on native OIDC with MFA, as qualified separately in #614.

## The two candidates

| | **A. Existing Access Gateway** (OK-258, OK-261, OK-262) | **B. Native bound ServiceAccount token** |
|---|---|---|
| kubeconfig | Console-issued opaque token. Server = the gateway listener. | Token from the Kubernetes TokenRequest API, bound to a per-credential anchor Secret. Server = the cluster API. |
| Request path | **Through the Console gateway** for every kubectl call | **kubectl → API server directly.** The Console only issues credentials. |
| Identity in Kubernetes | Impersonated exact user (`ok-access:<hash>`), with the gateway ServiceAccount as impersonator | `system:serviceaccount:openkubes-access:dev-<account>`, plus a per-token credential ID (JTI) in user extras (to be verified, Q8) |
| Per-Developer isolation | A per-user RoleBinding in the user's namespace. The gateway's impersonation ClusterRole needs each user's name in `resourceNames`, re-rendered per user. | A per-Developer RoleBinding in their namespace naming their own ServiceAccount. No change to the issuer role per user. |
| Individual revocation | Database flag, checked on every request (immediate) | Delete the anchor Secret. The API server rejects tokens whose bound object is gone (latency measured, Q3). |
| Revoke-all | Database: all grants of the account | Delete and re-create the ServiceAccount, which gives a new UID and invalidates every token for it (Q4) |
| Lifetime | Console policy (default 30 days, or Never) | `expirationSeconds` from Console policy. Minimum 10 minutes. No server cap unless `--service-account-max-token-expiration` is set (Q7). |
| Cluster-side privilege held by the Console | Worker ServiceAccount token: `impersonate` on the named users, plus renewal of its own token | Issuer identity: `create`, `get` and `delete` on `serviceaccounts` and `secrets`, and `create` on `serviceaccounts/token`, **in `openkubes-access` only**. No RBAC verbs. |
| If the Console is compromised | Can act as any impersonable Developer. It sits in the data path, so it can also read or alter responses. | Can mint tokens for any Developer ServiceAccount: the union of Developer namespaces. **Cannot bind roles**, so new ServiceAccounts it creates have no permissions. Is not in the data path. Can choose long lifetimes unless the server cap is set. |
| Console outage | kubectl stops for every Developer | Existing kubeconfigs keep working. Only new downloads stop. |
| Operational surface | Gateway listener, worker process, path allowlist (today pods get/list only). Watch, exec and port-forward through a proxy are hard. | None beyond the API server. The full Developer Role surface works as native kubectl. |
| Existing state | Built, accepted locally, single-operator, **P1 findings open** (§5) | Native Kubernetes. Needs a small Console issuer adapter later (not now). |

## Native qualification (no code)

### Environment: dedicated OK-VM + BYOH pilot on Hetzner (owner direction)

**Facts, from a read-only check on 2026-12-21:**
- The OK-VM qualification guests of 2026-12-14 (`ok-vm-gpu-cp` and `ok-vm-gpu-worker-1/2`, namespace `ok-vm-qualification` on `ok-gpu`) **no longer exist**.
- BYOH enrollment and a real workload API had never run on Hetzner. Back then they were blocked on a release.
- OpenKubes **v1.2.0** is now published (2026-12-20), with BYOH qualified on Scaleway. It produces kubeadm Kubernetes v1.36.6 under Guard protection.

**Environment step E1, a change to the Hetzner production host (approval needed):**
1. Two OK-VM guests on Hetzner: one control plane, one worker.
2. The BYOH v1.2.0 provider on the CAPI management cluster used for Hetzner.
3. `ok up` to a kubeadm workload cluster.

This is the **first BYOH run on Hetzner**. The OK-VM 0.1.0 evidence covers the guest network and the API transport. The BYOH provider install and enrollment have not been verified there.

**Super Admin on this cluster:** the pilot uses the kubeadm admin credential only for platform-admin setup (break-glass). Native OIDC with MFA stays qualified on ok-mgmt (#614). Adding OIDC to the BYOH API server is optional (kubeadm `extraArgs` at creation, about +0.5 d). It is not needed to compare A and B.

### Setup (platform admin, static YAML, kubeadm admin credential)

- **Namespace `openkubes-access`:**
  - Pod Security `restricted` and default-deny NetworkPolicy.
  - No workloads; only platform admins may create pods.
  - ServiceAccounts `dev-a` and `dev-b` with `automountServiceAccountToken: false`.
  - Empty anchor Secrets `cred-a1`, `cred-a2` and `cred-b1`, labelled `openkubes.io/credential-anchor`.
- **Namespace `openkubes-system`:** ServiceAccount `console-issuer`, standing in for the Console. Role `credential-issuer` in `openkubes-access`:
  - `create`, `get`, `list` and `delete` on `serviceaccounts` and `secrets`;
  - `create` on `serviceaccounts/token`.
- **App namespaces `app-a` and `app-b`:** Pod Security `restricted` and default-deny NetworkPolicy. Each gets the Role `openkubes-developer` (the #614 rule set) and a **per-Developer** RoleBinding: `app-a` → `dev-a`, `app-b` → `dev-b`.
- **Token issuance as `console-issuer`**, impersonated by the admin or through its own short-lived token:

  ```
  kubectl create token dev-a -n openkubes-access --bound-object-kind Secret --bound-object-name cred-a1 --duration 10m
  ```

  It is written into a plain kubeconfig: server, CA and `token`.

### Checks

Every check records timestamps. Latency loops issue one request every 250 ms with a bounded run time.

| # | Check | Expected |
|---|---|---|
| Q1 | The kubeconfig contains only server, CA and `token`: no `exec`, no plugin. Stock kubectl works. | Pass |
| Q2 | **Per-Developer isolation.** `dev-a` manages workloads in `app-a`. `dev-a` is denied in `app-b`, in `openkubes-access` (anchors, Secrets, token minting) and in `kube-system`, and has no cluster scope. The same holds symmetrically for `dev-b`. | Allow and deny as stated |
| Q3 | **Individual revocation.** Delete `cred-a1`, then measure the time until the `a1` token gets 401. The `a2` token keeps working. | 401 for `a1`, latency recorded; `a2` unaffected |
| Q4 | **Revoke-all.** Delete and re-create `dev-a`, then measure the time until `a2` gets 401. A newly issued token works. `dev-b` is unaffected. | As stated |
| Q5 | **Actual expiry.** A token with `--duration 10m` works just before `exp` and gets 401 just after. Record the real cut-off and the clock skew. Check that the kubeadm API server does **not** extend it (extension applies to projected pod tokens only). | Cut-off at `exp` |
| Q6 | **Issuer privileges.** `can-i --list` as `console-issuer`. It is denied: RoleBindings, `bind`, `escalate`, Secrets or tokens outside `openkubes-access`, and pods anywhere. | Only the issuer Role |
| Q7 | **Compromise blast radius.** As `console-issuer`: mint for `dev-b`, which reaches only `app-b`. Mint for a kube-system ServiceAccount: denied. Create a new ServiceAccount and mint for it: no permissions. Create its own anchor and mint a one-year token: record the issued `exp`, then show that revoke-all (Q4) still kills it. Record whether `--service-account-max-token-expiration` should be set. | Developer scope only; recommendation recorded |
| Q8 | **Audit identity.** `kubectl auth whoami` with each token shows the ServiceAccount username and the per-token credential ID in extras. If the API-server audit log is enabled on the pilot, the credential ID and anchor appear in events. | Per-credential attribution shown |
| Q9 | **Network isolation of Developer workloads.** The default-deny NetworkPolicy is enforced by the pilot's CNI, shown with a positive and then a negative probe. | Enforced, or recorded as NO-GO for that CNI |
| C1 | **Cleanup.** Delete the pilot namespaces and ServiceAccounts. No pilot token works any more. Tearing the BYOH pilot cluster down, or keeping it, is a separate decision. | Clean |

**Access Gateway comparison data:**
- Existing evidence: OK-261/OK-262 acceptance on 8787, the Phase 1 tests, and the gateway code (`access-gateway/operations.mjs` allowlist, `target.mjs` exact-user impersonation).
- Re-qualifying the gateway against the Hetzner pilot would need a gateway profile, a worker credential and Console-to-pilot reachability. That is optional, and only if the native results are inconclusive.

## Reuse of #252/#253 under each architecture

| Element | A. Gateway | B. Bound tokens |
|---|---|---|
| UI: Download, Copy, Revoke kubeconfigs; admin Users → Kubeconfigs; cap; lifetime policy | Reused as is | Reused as is |
| Credential table (015/016): grant, account, issued, expires, revoked, label, `last_used_at` | Reused | Reused with a different meaning: grant = anchor Secret, plus a cluster column. `token_digest` is no longer needed (column nullable, additive). `last_used_at` is not available natively; drop it or take it from audit logs. |
| **P1a** revoke-all across profile revisions | **Required fix** (Codex) | **Mostly moot:** no profile revision binds the token. Revoke-all = re-create the ServiceAccount, which covers every token for it. |
| **P1b** revocation gated by durable audit | **Required fix** | **Required fix:** the database row, the audit entry and the Kubernetes delete must succeed together. An unreachable cluster is reported as revocation pending, never as success. |
| Clipboard issuance (Codex, #253) | Required: check capability before issuing; failed delivery stays revocable | Same |
| 0600 file guidance (Codex, #253) | Required | Same |
| Migration 015 owning final validation after #256 | Required on resume | Same |
| ADR-046 "replacement on download" wording | Update | Replaced by the B amendment |
| Gateway listener, worker, allowlist, profile | Must be generalized: multiple users, multiple namespaces, wider allowlist | Unused. Kept, not retired, until the decision. |

## Effort

| Step | Effort | Gate |
|---|---|---|
| E1: Hetzner OK-VM + BYOH v1.2.0 pilot cluster (first Hetzner BYOH run) | 1–2 d, with risk on a first run | Owner approval for the production-host change, Codex agreement, change window |
| Native qualification Q1–Q9, C1 | 0.5 d | E1 |
| Joint decision write-up (Claude and Codex) | 0.25 d | Q results |
| *Later, not now:* implement the chosen path, including the #252/#253 P1 fixes | A: about 6–8 d (gateway generalization + P1). B: about 4–6 d (issuer adapter + P1b + schema). | Decision |

## Open points for the joint review

1. **E1 on Hetzner.** Accept the first-run risk and the production-host change, or qualify Q1–Q9 on any conformant cluster first. The mechanism is native.
2. **A server-side lifetime cap** (`--service-account-max-token-expiration`) on BYOH clusters. This is a kubeadm creation-time setting that bounds Q7.
3. **Issuing only per Developer.** No group-wide bindings. Who creates the per-Developer RoleBinding: a platform admin (static, recommended), or the Console with `bind` limited by `resourceNames` to `openkubes-developer` (more automation, larger blast radius)?
