# ADR-Platform-046 amendment · App Catalog lifecycle with the user's own credential

**Date:** 2026-12-27
**Status:** Proposed. Direction accepted by the founder for independent G2 review (2026-12-27: D4 own ServiceAccount
and D5 no privilege expansion approved; Helm version deferred to G2). Becomes Accepted only after G2 and a founder
decision; no implementation is authorized by this amendment. Amends ADR-Platform-046 D-046-6 and the GitOps-optional amendment decision 6,
and adds one use of the native issuer. Everything else in ADR-046 and its amendments, including the final access model,
is unchanged.

## Context
The final access model (decision 10) says workload actions in the Console UI are executed as the user's own Kubernetes
identity. Today the Console hands that identity to users only inside a downloaded kubeconfig; the BFF itself calls
Kubernetes only as the issuer (TokenRequest, LSAR, anchors) or the writer (assignment ServiceAccounts and RoleBindings).
App Catalog M2 installs, upgrades and uninstalls namespace-scoped Helm apps from Git on the user's behalf. Doing that
with any Console-held identity would add standing authority; doing it with the user's own identity needs the BFF to use
the user's token for the duration of one operation.

## Decision
1. **Per-operation user token.** For one user-initiated catalog operation (preflight, install, upgrade, uninstall) the
   BFF may obtain, through the existing native issuer, a token for **that user's own** Console-managed or file-mapped
   Developer ServiceAccount on the target cluster:
   - the same eligibility checks as kubeconfig issuance (session, cluster visibility, mapping, target fence);
   - TokenRequest bound to a fresh anchor Secret named for the operation, API audience, the minimum existing lifetime
     (600 s), claims verified as for kubeconfigs;
   - the anchor is deleted when the operation ends, invalidating the token;
   - the token stays in BFF memory and in the environment of one bounded Helm process; it is never logged, stored,
     returned to the browser or passed as an argument.
2. **Never another identity (founder D4).** The shared Super Admin ServiceAccount, the writer and the issuer are never used for app
   objects. A Super Admin deploys through their own Editor assignment.
3. **Kubernetes stays the authority; no privilege expansion (founder D5).** Presets (Viewer, Editor), Pod Security
   restricted, protected namespaces and the existing admission policies apply unchanged to every object written. The
   Editor rules are not widened for the catalog; charts needing objects outside them are not installable by Developers.
   Viewers remain read-only.
4. **Console scope check in addition.** Before any request, every rendered object (including hooks) must be a
   namespaced kind writable by the Editor preset and belong to the target namespace; otherwise the operation is refused.
   CRDs and cluster-scoped objects are never applied.
5. **Ownership.** Catalog deployments are owned by `console`. The Console modifies only releases it created and refuses
   unmanaged or externally changed releases. GitOps ownership stays a later decision.
6. **Audit.** Every operation records the Console actor, the ServiceAccount, the anchor, the commit, the chart digest,
   the values digests, the plan identifier, the Helm revisions and the result. The anchor name lets the Kubernetes audit
   log be matched to the Console record.
7. **D-046-6 clarified:** the BFF may use a user's per-operation token as above. It still holds no general-purpose or
   cluster-admin credential and gains no standing authority.

## Preserved guarantees
Kubernetes RBAC as the only authority; bounded, pinned presets; namespace-wide trust semantics of Editor; admission
guard negatives; protected namespaces; tokens at most one hour (here 10 minutes) and anchor-bound; revocation reported
only when observed; audit of every change with actor and target.

## Consequences
- A new, bounded use of the issuer; no new cluster permissions for the issuer.
- The Console image contains a pinned Helm CLI; no new service or controller.
- Charts needing objects outside the Editor preset are not installable by Developers.

## Alternatives considered
- **A Console deployer identity per cluster:** standing write authority in every namespace; rejected.
- **Impersonation by a Console identity:** needs `impersonate` rights on users or ServiceAccounts; a broader standing
  privilege than TokenRequest for the user's own ServiceAccount; rejected.
- **Hand the user a kubeconfig and let them run Helm:** possible today, but no preview, scope check, record or audit.

## Open items for review
- Helm major version (founder: prefer Helm 4 if compatibility, maturity and lifecycle behaviour are shown) and the
  exact flags used (rollback on failure, release labels, server dry run).
- Whether 600 s is enough for the slowest qualified chart, or the operation timeout must be lower.
- Negative tests on a disposable cluster: Viewer, unassigned namespace, out-of-scope objects with the Console check
  disabled, token after operation end.
- §4 preset table aligned with the implemented rules in the same change (documentation only; no rule changes).
- Pre-existing, outside this amendment: Editor may create StatefulSets whose controller creates PVCs from
  `volumeClaimTemplates`; the catalog scope check refuses them, the kubectl path is unchanged.
