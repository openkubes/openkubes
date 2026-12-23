# CloudNativePG namespace scope for ok-shared

The Keycloak `database` target uses this path only for `CLUSTER=ok-shared`.
Set `CNPG_SCOPE_UID` to the independently recorded `kube-system` namespace UID
of the approved cluster. For a rehearsal, call `apply.sh` directly with the
rehearsal kubeconfig and its own recorded UID. Never derive the expected UID
from whichever kubeconfig happens to be active.

Supply the pinned upstream `releases/cnpg-1.30.0.yaml`; Python with PyYAML and
OpenSSL are required. To inspect both phases offline:

```sh
python3 render.py prerequisites "$manifest"
python3 render.py operator "$manifest"
```

For the approved rollout, `keycloak`, `openkubes-console`, and `cnpg-system`
must already exist. On an existing installation, upgrade to the pinned operator
version and take and verify a restorable backup separately before applying this
scope. The driver refuses a different image, partial installations, unexpected
CNPG CRDs, existing namespaced CNPG objects outside the database namespaces,
foreign scope RBAC, mismatched cluster identity, or conflicting `WATCH_NAMESPACE`
configuration. Do not run concurrent operator management while it is changing.

```sh
bash apply.sh apply --manifest "$manifest" --kubeconfig "$kubeconfig" --cluster-uid "$cluster_uid"
```

The controller reads the watch list from the Pod's literal `WATCH_NAMESPACE`
environment setting before creating its cache. A configuration ConfigMap or
Secret alone would load too late to restrict the cache. The RBAC grants for the
database namespaces come from the pinned chart-independent manifest. Local
operator grants in `cnpg-system` cover configuration and webhook Secrets,
operator Deployment discovery, leader election, events and plugin discovery.
The cluster-wide role keeps Nodes and ClusterImageCatalogs read access. A
fail-closed admission policy permits the operator to update only `caBundle` in
the two webhook configurations. Before reducing RBAC, the driver compares the
live webhooks to the pin (allowing API defaults and the CA bundles), waits for
policy type checking, and proves both webhook kinds with impersonated server
dry runs. It also requires a single API server endpoint, checks the database
namespaces' existing ServiceAccounts with SubjectAccessReviews, and verifies
that Pod Security rejects privileged and hostPath Pods in all three namespaces.

The policy covers the Kubernetes 1.34 v1 webhook fields: `name`, `clientConfig`
(`service`, `url`, `caBundle`), `rules`, `failurePolicy`, `matchPolicy`,
`namespaceSelector`, `objectSelector`, `sideEffects`, `timeoutSeconds`,
`admissionReviewVersions`, `matchConditions`, and the mutating-only
`reinvocationPolicy`. It preserves webhook order and metadata such as labels,
annotations, owner references and finalizers, excluding the server-maintained
`resourceVersion`, `generation` and `managedFields`. Recheck the field inventory,
CEL type checking, and both webhook dry-run proofs at every Kubernetes upgrade.

The operator controls its database namespaces. On ok-shared that includes the
Console's credentials and the Keycloak database, so a compromised operator could
act as any Keycloak user, including platform admin in the image registry, and
as the Console. It does not give direct access to the CA Secrets. Whoever adds
a system that trusts Keycloak, or a new credential in these namespaces, must
check again that it does not lead back to the CA key.
Admission can still accept a `Cluster` outside the watched namespaces; that
Cluster would not be reconciled. Add new database namespaces by reviewing and
changing the watch list, namespace checks and Roles/RoleBindings together, and
rehearse the transition before creating a Cluster there. To change the scope
(namespaces, Roles or policy), roll back with the version currently installed,
then apply the new version under separate approval. Mixed digests are refused.

For an existing operator the driver creates the Roles first, then rolls the
Deployment to the namespace-scoped cache. It narrows the broad role only after
the operator acquires leadership and passes health checks, and then restarts and
checks again under final permissions. The tests include dry-run admission and,
when databases already exist, fresh reconciliation checks and cluster health.
On clean bootstrap the role is scoped from the beginning. The Deployment is
marked complete only after the final health check. A completed repeat verifies
without persisting changes. An interrupted existing-install transition can
resume with the broad role and watch environment absent or present, or with the
narrowed role and watch environment present but no completion marker. It must
restart and prove fresh health. Automatic recovery when an old installer brings
back the broad role applies only to a scope added to an existing install, not
one created by clean bootstrap. An unrecognized or foreign state, including an
incomplete upstream bootstrap, stops without falling back to broad access.

To roll back only the scope from a verified scoped upgrade of a previously
broad installation, and only with approval:

```sh
bash apply.sh rollback --manifest "$manifest" --kubeconfig "$kubeconfig" --cluster-uid "$cluster_uid"
```

It rechecks for outside objects, removes the completion marker, and restores
the broad role **before** removing the watch setting. It verifies the replacement
leader and reconciliation before removing its Roles and RoleBindings, then
removes the admission policy and binding last. Identity, ownership, outside
objects and webhook drift still block rollback; unavailable or failed admission,
API endpoint, Pod Security and ServiceAccount probes warn instead. If a CA bundle
update is denied and rollback health fails, inspect the operator log and the
admission denial to identify the policy that rejected it. If this policy was the
cause, first verify the kube-system UID against the recorded UID and the live
`cnpg-manager` ClusterRole rules against the pinned broad baseline. Also verify
that the Deployment's `WATCH_NAMESPACE` and scope digest annotation are absent
and that the policy and binding belong to this driver. Stop if any check fails.
Only after these checks and separate approval to remove the guard, delete its
binding first and then the policy, and retry:

```sh
kubectl --kubeconfig "$kubeconfig" delete validatingadmissionpolicybinding cnpg-manager-webhook-ca-only &&
kubectl --kubeconfig "$kubeconfig" delete validatingadmissionpolicy cnpg-manager-webhook-ca-only &&
bash apply.sh rollback --manifest "$manifest" --kubeconfig "$kubeconfig" --cluster-uid "$cluster_uid"
```

A rollback interrupted after
restoring the broad role or removing the watch setting rechecks the state and
proves fresh health before further cleanup. A clean scoped bootstrap has no broad
state to restore. Scope rollback does not downgrade CNPG, change its CRDs, or
restore database data. Do not use the old broad manifest or Helm uninstall as a
rollback. On ok-shared, `teardown-database` only deletes `keycloak/keycloak-db`
with `CONFIRM=yes` and the expected UID; the shared operator, scope, namespace
and CRDs remain. Full Keycloak teardown is disabled there.

To run the offline tests, set `CNPG_TEST_MANIFEST` to the pinned release file
and run `python3 test_scope.py` from this directory.
