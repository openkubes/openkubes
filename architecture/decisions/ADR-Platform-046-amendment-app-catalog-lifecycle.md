# ADR-Platform-046 amendment · App Catalog lifecycle with the user's own credential

**Date:** 2026-12-27
**Status:** Proposed. Revised after the G2 re-review (round 2) for independent re-review. Founder decisions: D3 Helm
v4.3.3, D4 the user's own ServiceAccount, D5 no privilege expansion, D8 restricted chart contract (accepted), D9
Kubernetes 1.34–1.37 targets (accepted). Becomes Accepted only after G2 re-review and a founder decision; no
implementation is authorized by this amendment. Amends ADR-Platform-046 D-046-6 and the GitOps-optional amendment
decision 6, and adds one bounded use of the native issuer credential. Everything else in ADR-046 and its amendments,
including the final access model, is unchanged. The detailed contract is the Console document
`docs/architecture/app-catalog-m2.md` (openkubes/ok-console#366).

## Context
The final access model (decision 10) says workload actions in the Console UI are executed as the user's own Kubernetes
identity. Today the Console hands that identity to users only inside a downloaded kubeconfig; the BFF calls Kubernetes
only as the issuer (TokenRequest, LSAR, anchors) or the writer (assignment ServiceAccounts and RoleBindings).
App Catalog M2 installs, upgrades and uninstalls namespace-scoped Helm apps from Git on the user's behalf. Doing that
with a Console-held identity would add standing authority; doing it with the user's own identity needs the BFF to use
the user's token for one operation. Kubernetes RBAC alone does not confine such an operation to one namespace when the
user holds Editor in several, so the Console must also constrain what is written.

## Decision
1. **Personal identity only (D4).** For one user-initiated catalog preflight or operation the BFF resolves exactly one
   **personal Developer mapping** of the signed-in user on the target cluster: their Console-assignment ServiceAccount or
   their file mapping. The shared Super Admin mapping is never used, even where the cluster owner enabled it; the writer
   and the issuer are never used for app objects. Ambiguous (Console and file mapping) or missing mappings are refused.
   The resolution is pinned to actor, tenant, environment, cluster UID, enrollment and ServiceAccount UID, and re-checked
   (session, CSRF, kubeconfig eligibility, current assignment, registration fence, ServiceAccount UID) before any app
   write.
2. **Per-operation token with verified lifetime; the issuer only for anchors.** Separate from issuer renewal and
   kubeconfig issuance:
   - a durable start event, including the anchor name, is committed first;
   - the **native issuer** (its existing role in `openkubes-access`) creates the anchor Secret, commits its UID, and
     requests a token for the pinned ServiceAccount, bound to the anchor (name and UID), API audience,
     `expirationSeconds` 600. A lost create result leaves cleanup required with an unknown UID, never deleted by name;
   - the issued token is verified before use: claims as for kubeconfigs; **actual `exp − iat` greater than 0 and at most
     600 s**; response expiry consistent with `exp`; remaining lifetime sufficient for the whole bounded execution,
     including Helm's rollback and post-verification (hard process deadline). Otherwise the token is discarded unused;
   - on every exit the token is dropped and the issuer deletes the anchor with a UID precondition and observes its
     absence; failures stay cleanup-required and the existing anchor reconciler retries by UID, also after restart;
   - **anchor absence is not token rejection**: Kubernetes can accept a bound token briefly while its object is pending
     deletion. The Console never records revocation or rejection; the window is bounded by the verified expiry.
   The token stays in BFF memory and the environment of one bounded Helm process; never logged, stored, returned to the
   browser or passed as an argument.
3. **Target actions only with the personal token.** With the user's token the BFF reads (server version, API groups,
   current release, live objects), performs server-side dry runs and drift checks, runs the confirmed Helm operation,
   verifies the result and performs explicit re-checks. The issuer never reads releases or app objects. Only the
   confirmed Helm operation mutates app objects; preflight and re-check write nothing but the issuer's temporary anchor.
4. **Kubernetes stays the authority; the Console constrains every write (D5).** Presets, Pod Security restricted,
   protected namespaces and the existing admission policies apply unchanged to every write; the Editor rules are not
   widened. In addition the Console:
   - renders once without any credential and installs only a generated chart that emits exactly the confirmed manifest;
     the generated chart's bytes and the normalized object set (parsed objects, canonical form, sorted by identity,
     duplicates refused) are bound separately, the generated chart is rendered and compared before confirmation, and
     the stored release is compared on the same normalized basis after Helm;
   - renders with install semantics for installs and upgrades; values only from Git, never replayed from a release;
   - accepts only objects whose API group and resource are writable by the Editor preset, in the selected namespace;
   - refuses claim-generating templates (StatefulSet `volumeClaimTemplates`, generic ephemeral volumes);
   - limits deletions to objects of the previous confirmed release, verified as unchanged;
   - supports only the restricted chart contract (D8): no Secret objects, no hooks other than `test` (removed), no
     `lookup`, no undeclared dependencies; resource-policy annotations and `crds/` directories are refused; every
     mutating Helm command runs without hooks.
   A dry run before confirmation is advisory and does not promise the admission result at execution.
5. **Ownership from the Console record, not labels; exclusive operational ownership.** Helm merges labels across
   upgrades, so labels are hints only. Install proceeds only when no release of that name and none of its objects exist.
   Upgrade and uninstall proceed only when the live release's revision, status, hooks and normalized object set, every
   object's UID and Helm ownership annotations, and the managed fields (server-side apply dry run as the recorded field
   manager, no conflict and no change) match the Console record, and every newly introduced object is absent. Objects
   are never adopted, also not after an update that changed their UID. While an operation runs, nobody else may change
   the release or its objects: an operating rule, because the Helm CLI offers no atomic exclusion of external writers.
   Observable conflicts or uncertainty set the record to attention; changes that leave no evidence may go undetected.
   The Console does not promise that a release is never modified externally.
6. **Durable attribution and recovery without borrowed identity.** Every preflight and operation has a durable
   operation ID. The claim and the start event, with tenant, cluster, namespace, release, actor, ServiceAccount name and
   UID, previous state and the expected pending state (target revision, confirmed digests, object identities, anchor),
   are committed in one transaction; outcomes distinguish abort (nothing executed) from executed failure. The token's
   `jti` is recorded; Kubernetes audit correlation uses the credential identifier where the API server records it,
   otherwise the ServiceAccount and time window. After an interruption the record goes to attention from database facts
   only; it is resolved solely by an explicit, read-only re-check performed with the personal token of a user whose
   personal mapping is valid in that namespace. No reader, shared administrator or issuer identity inspects releases.
7. **D-046-6 clarified:** the BFF may use a user's per-operation token as above. It still holds no general-purpose or
   cluster-admin credential and gains no standing authority.

## Preserved guarantees
Kubernetes RBAC as the only authority; bounded, pinned presets; namespace-wide trust semantics of Editor; admission
guard negatives; protected namespaces; tokens at most one hour (here at most 600 s, verified) and anchor-bound;
revocation never assumed from a delete; audit of every change with actor and target.

## Consequences
- A new, bounded use of the issuer credential (anchors and TokenRequest only); no new cluster permissions.
- The Console image contains Helm v4.3.3, pinned by per-architecture SHA256; no new service or controller.
- Charts outside the Editor preset or the restricted contract are not installable by Developers.
- Kubernetes RBAC negatives are tested only for what the Editor preset lacks; namespace selection and content equality are
  Console guarantees, tested separately.

## Alternatives considered
- **A Console deployer identity per cluster:** standing write authority in every namespace; rejected.
- **Impersonation by a Console identity:** needs `impersonate` rights; broader standing privilege; rejected.
- **Hand the user a kubeconfig and let them run Helm:** possible today, but no preview, scope check, record or audit.
- **Re-render at execution and compare a hash:** cannot guarantee identical writes (random output, hooks, Secret data);
  replaced by the confirmed chart and the normalized object-set comparison.
- **Automatic recovery reading the cluster with a Console identity:** would borrow authority the user did not grant;
  rejected in favour of an explicit personal re-check.

## Open items for re-review
- Negative tests on disposable clusters: Viewer, unassigned namespace, multi-namespace Editor, out-of-scope objects with
  the Console check disabled (RBAC negatives only), measured token rejection after anchor absence, overlong issuance,
  failed anchor cleanup, same-UID drift, pre-existing new objects, interruption and personal re-check.
- Separate policy follow-up (not part of this amendment): controller-created claims versus the read-only PVC intent of
  the Editor preset (§4), tracked as Jira OK-273. No preset or admission change here.
