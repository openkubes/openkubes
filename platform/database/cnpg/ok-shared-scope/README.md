# CloudNativePG namespace scope for ok-shared

The Keycloak `database` target uses this path only for `CLUSTER=ok-shared`.
Set `CNPG_SCOPE_UID` to the independently recorded `kube-system` namespace UID
of the approved cluster. For a rehearsal, call `apply.sh` directly with the
rehearsal kubeconfig and its own recorded UID. Never derive the expected UID
from whichever kubeconfig happens to be active.

Supply the pinned upstream `releases/cnpg-1.30.0.yaml`; Python with PyYAML is
required. To inspect both phases offline:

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
The cluster-wide role keeps Nodes and ClusterImageCatalogs read access and can
get/patch the two named admission webhook objects. The operator retains workload
and Secret access in the watched namespaces; this is not isolation between
applications inside those namespaces, nor protection from a compromised webhook.
Admission can still accept a `Cluster` outside the watched namespaces; that
Cluster would not be reconciled. Add new database namespaces by reviewing and
changing the watch list, namespace checks and Roles/RoleBindings together, and
rehearse the transition before creating a Cluster there.

For an existing operator the driver creates the Roles first, then rolls the
Deployment to the namespace-scoped cache. It narrows the broad role only after
the operator acquires leadership and passes health checks, and then restarts and
checks again under final permissions. The tests include dry-run admission and,
when databases already exist, fresh reconciliation checks and cluster health.
On clean bootstrap the role is scoped from the beginning. A repeat verifies
without persisting changes. Failures stop in place; there is no automatic retry
or broad fallback. Inspect the remaining state before any manual recovery.

To roll back only the scope from a verified scoped upgrade of a previously
broad installation, and only with approval:

```sh
bash apply.sh rollback --manifest "$manifest" --kubeconfig "$kubeconfig" --cluster-uid "$cluster_uid"
```

It rechecks for outside objects, restores the broad role **before** removing the
watch setting, verifies the replacement leader and reconciliation, and then
removes only its Roles and RoleBindings. A clean scoped bootstrap has no broad
state to restore. Scope rollback does not downgrade CNPG, change its CRDs, or
restore database data. Do not use the old broad manifest or Helm uninstall as a
rollback. On ok-shared, `teardown-database` only deletes `keycloak/keycloak-db`
with `CONFIRM=yes` and the expected UID; the shared operator, scope, namespace
and CRDs remain. Full Keycloak teardown is disabled there.

To run the offline tests, set `CNPG_TEST_MANIFEST` to the pinned release file
and run `python3 test_scope.py` from this directory.
