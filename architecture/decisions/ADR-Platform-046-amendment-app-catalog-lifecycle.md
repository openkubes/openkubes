# ADR-Platform-046 amendment · App Catalog lifecycle with the user's own credential

**Date:** 2026-12-27
**Status:** Proposed. Revised after the G2 review (NO-GO pending ADR corrections) for independent re-review. Founder
decisions: D4 the user's own ServiceAccount, D5 no privilege expansion, D3 Helm v4.3.3. Open: D8 restricted chart
contract, D9 supported target versions. Becomes Accepted only after G2 re-review and a founder decision; no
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
   (session, CSRF, kubeconfig eligibility, current assignment, registration fence, ServiceAccount UID) before any write.
2. **Per-operation token with verified lifetime.** Separate from issuer renewal and kubeconfig issuance:
   - a durable start event is committed before the anchor Secret is created;
   - TokenRequest for the pinned ServiceAccount, bound to the anchor (name and UID), API audience, `expirationSeconds`
     600 requested explicitly;
   - the issued token is verified (claims as for kubeconfigs; actual `exp − iat` at most 3600, the ADR-046 maximum;
     response expiry) and the remaining lifetime must cover the whole operation including rollback and cleanup;
     requested and actual lifetime are recorded;
   - on every exit the anchor is deleted with a UID precondition and then observed absent; failures leave a
     cleanup-required state that the existing anchor reconciler retries by UID, also after restart;
   - **invalidation is not assumed to be immediate**: Kubernetes does not promise synchronous rejection of a bound token
     when its object is deleted; the residual window is bounded by the token expiry. "Deleted" and "observed absent" are
     recorded separately.
   The token stays in BFF memory and the environment of one bounded Helm process; never logged, stored, returned to the
   browser or passed as an argument.
3. **Reads and temporary anchors are distinct from app mutations.** With the user's token the BFF reads (server version,
   API groups, current release, live objects, server-side dry runs) and creates and deletes the temporary anchor. Only
   the confirmed Helm operation mutates app objects.
4. **Kubernetes stays the authority; the Console constrains every write (D5).** Presets, Pod Security restricted,
   protected namespaces and the existing admission policies apply unchanged to every write; the Editor rules are not
   widened. In addition the Console:
   - renders once without any credential and installs only a generated chart that emits exactly the confirmed manifest,
     re-verifying its digest before Helm and the release manifest after Helm;
   - accepts only objects whose API group and resource are writable by the Editor preset, in the selected namespace;
   - refuses claim-generating templates (StatefulSet `volumeClaimTemplates`, generic ephemeral volumes);
   - limits deletions to objects of the previous confirmed manifest, verified as unchanged;
   - supports only the restricted chart contract (D8): no Secret objects, no hooks other than `test` (removed), no
     `lookup`, no undeclared dependencies.
   A dry run before confirmation is advisory and does not promise the admission result at execution.
5. **Ownership from the Console record, not labels.** Helm merges labels across upgrades, so labels are hints only.
   Install proceeds only when no release of that name and none of its objects exist. Upgrade and uninstall proceed only
   when the live release's revision, status and manifest digest, and every object's UID and Helm ownership annotations,
   match the Console record. Missing, replaced, drifted or ambiguous releases are refused; unmanaged and GitOps-managed
   releases are never modified. An external writer can still change an object between the final check and Helm's write;
   Helm's guards and post-verification detect it and the record is marked for attention. This race is documented, not
   prevented.
6. **Durable attribution.** Every preflight and operation has a durable operation ID with actor, target, ServiceAccount
   name and UID, inputs, plan binding, Helm revisions, observed status and result, in INSERT-only start and outcome
   events. The token's `jti` is recorded. Kubernetes audit correlation uses the credential identifier where the API
   server records it, otherwise the ServiceAccount and time window; anchor names are not assumed to appear in audit logs.
7. **D-046-6 clarified:** the BFF may use a user's per-operation token as above. It still holds no general-purpose or
   cluster-admin credential and gains no standing authority.

## Preserved guarantees
Kubernetes RBAC as the only authority; bounded, pinned presets; namespace-wide trust semantics of Editor; admission
guard negatives; protected namespaces; tokens at most one hour (here 600 s requested) and anchor-bound; revocation
reported only when observed; audit of every change with actor and target.

## Consequences
- A new, bounded use of the issuer credential; no new cluster permissions.
- The Console image contains Helm v4.3.3, pinned by per-architecture SHA256; no new service or controller.
- Charts outside the Editor preset or the restricted contract are not installable by Developers.
- Kubernetes RBAC negatives are tested only for what the Editor preset lacks; namespace selection and content equality are
  Console guarantees, tested separately.

## Alternatives considered
- **A Console deployer identity per cluster:** standing write authority in every namespace; rejected.
- **Impersonation by a Console identity:** needs `impersonate` rights; broader standing privilege; rejected.
- **Hand the user a kubeconfig and let them run Helm:** possible today, but no preview, scope check, record or audit.
- **Re-render at execution and compare a hash:** cannot guarantee identical writes (random output, hooks, Secret data);
  replaced by the confirmed chart.

## Open items for re-review
- D8 restricted chart contract and D9 target range 1.34–1.37 (founder decisions).
- Negative tests on disposable clusters: Viewer, unassigned namespace, multi-namespace Editor, out-of-scope objects with
  the Console check disabled (RBAC negatives only), token after operation end.
- Separate policy follow-up (not part of this amendment): controller-created claims versus the read-only PVC intent of
  the Editor preset (§4), tracked as Jira OK-273. No preset or admission change here.
