# OpenKubes observed-state producer chart

The chart installs the existing observer in hosting-cluster mode. Use the reviewed image from the OpenKubes publication workflow and pin its digest. Supply the registration metadata and the name of an existing TLS Secret with `tls.crt`, `tls.key`, and `client-ca.crt`. The client identity must be the exact allowed SPIFFE URI SAN. Credential material is provisioned outside the chart and never belongs in the values or Helm release record.

For a cert-manager serving Secret, set `tls.clientCaConfigMap` to an existing public
ConfigMap in the release namespace containing `client-ca.crt`. The chart projects
that key alongside only `tls.crt` and `tls.key` from `tls.existingSecret` into the
same whole-volume mount. The serving Secret's `ca.crt` is not the trust anchor
for incoming clients. Omit the option to keep the original single-Secret mount.

The Service is a ClusterIP. Provide a private route and select only its source in `ingress.from`. An empty list denies network ingress in implementations that enforce Kubernetes NetworkPolicy. The authenticated consumer can negotiate the cluster UID on v0alpha2 using the existing mTLS boundary. The observer reads `/version`, Nodes, the `kube-system` Namespace UID, its own Deployment, the default resource inventory and the optional named Workload Inventory scopes. The local observation uses cluster identity with no lifecycle ownership transfer.

## Default resource inventory

By default (`resourceInventory.enabled: true`, no other values) the chart grants a separate ClusterRole with only
`get` and `list` on Nodes, Namespaces, Pods, Deployments, ReplicaSets, StatefulSets, DaemonSets, Services, Jobs,
CronJobs, PersistentVolumeClaims and Events, and only `list` on Ingresses, NetworkPolicies, HorizontalPodAutoscalers,
PodDisruptionBudgets, ServiceAccounts, PersistentVolumes and StorageClasses (the collector lists collections only;
listing ServiceAccounts cluster-wide is accepted within the trusted Producer boundary). It never grants Secrets, ConfigMaps,
wildcards, `watch` or write verbs. The producer emits `data.resourceInventory` (`openkubes.resource-inventory/v1`)
with closed, bounded fields per kind; it never copies Ingress TLS Secret names, ServiceAccount secret references,
StorageClass parameters or PersistentVolume volume source details (see the producer README). No namespace or
Deployment allowlist is needed. Set `resourceInventory.enabled: false` to opt out. Chart 0.8.0 adds this inventory
and chart 0.9.0 adds the last seven kinds; `appVersion` stays `v0alpha2` because the query API is unchanged.

### Current usage (metrics-server)

Set `resourceInventory.usage: true` (chart 0.10.0, default `false`) to add current CPU and memory usage per node and per
namespace from a metrics-server that already runs in the cluster. It adds one ClusterRole (name suffix
`-resource-usage`) with only `list` on `nodes` and `pods` in `metrics.k8s.io`, and changes no other permission. Pod usage is summed
per namespace in the producer; no per-Pod value leaves the cluster. Without metrics-server, or without the grant, usage is
reported as `unavailable` or `forbidden` and the inventory is unchanged. The chart never installs metrics-server. The
setting has no effect with `resourceInventory.enabled: false`.

## Legacy workload inventory

Set `workloadInventory` to an optional map of up to three namespaces to at most eight named Deployments in each namespace. Kubernetes list permissions for ReplicaSets, Pods and Events are limited to those namespaces. The producer fences returned data by controller ownership and Event object UID. The underlying RBAC is not intended to grant access to Secret data, application logs, pod execution or writes. The namespace and the TLS Secret lifecycle belong to the installer.

## Owner-provisioned RBAC (restricted deployers)

By default (`rbac.create: true`) the release creates and owns all observer RBAC. Where a restricted Helm deployer may not
create ClusterRoles or Roles in other namespaces, the cluster owner provisions them and the release sets
`rbac.create: false`. The chart then renders no cluster-scoped object and nothing outside the release namespace. It
keeps the ServiceAccount, its namespace-local Role and RoleBinding and every other object. Helm never adopts, changes or
deletes the owner objects.

The owner renders exactly the omitted objects from the same values and applies them with their own credentials:

```sh
helm template <release> <chart> -n <namespace> -f values.yaml \
  --set rbac.create=false --set rbac.ownerManifest=true > owner-rbac.yaml
```

`rbac.ownerManifest` renders nothing but this RBAC. It is render-only: the chart refuses it on every upgrade and on any
render connected to a cluster (install, `--dry-run=server`), so a release can never drop its local grants or own the owner's
objects.

Re-render and re-apply after changing anything that affects RBAC (the release name or namespace, `nameOverride`,
`resourceInventory`, `workloadInventory`, `diagnosticServices`, `vmInventory`, `clusterApiLifecycle`).

Apply new grants before the release uses them: with `resourceInventory.usage` enabled but the owner manifest not re-applied,
usage is reported as `forbidden`. Applying a smaller manifest removes nothing. After disabling an option the owner deletes the
grants that are no longer rendered, for usage the ClusterRole and ClusterRoleBinding ending in `-observer-resource-usage`.

### Upgrades

Helm deletes objects that the deployed revision created and the new one omits. The ServiceAccount therefore records the mode
in `openkubes.io/rbac` (`chart` or `external`), and an upgrade with `rbac.create: false` is refused unless the release's own
ServiceAccount, under its current name, already says `external`. Consequences:

- Keep `rbac.create: true` for a release whose RBAC the chart created. Moving it to owner provisioning is a separate, planned
  ownership migration.
- An owner-provisioned release cannot be renamed with `nameOverride` in an upgrade; install a new release instead.
- Releases from chart 0.9.0 or earlier carry no marker and are refused too. If the owner already provisions their RBAC, set
  the marker once, as described below.
- With `rbac.create: false` the deployer needs `get` on ServiceAccounts in the release namespace, also before the first
  install. Without it Helm stops with a Forbidden error.
- The check reads the cluster. A client-side dry run of such an upgrade is refused; use `--dry-run=server`. Tools that render
  with `helm template` and then prune, such as some GitOps controllers, bypass it: compare the objects they would delete.

To mark an existing release whose RBAC the owner already provisions:

1. Run `helm history <release> -n <namespace>`. The newest revision must be `deployed`. Stop if it is `failed` or `pending`:
   Helm compares an upgrade with the deployed revision, not with the newest one.
2. Run `helm get manifest <release> -n <namespace> --revision <that revision>`. Stop if it contains a ClusterRole, a
   ClusterRoleBinding, or a Role or RoleBinding in another namespace: the release owns it, and the next upgrade would delete it.
3. Run `kubectl -n <namespace> annotate serviceaccount <name> openkubes.io/rbac=external`.

The marker is a trusted statement about what the release owns; the chart cannot read the release's stored manifest. For the
same reason a Helm post-renderer must not add RBAC outside the release namespace to such a release.

If Helm reports that an observer ClusterRole "exists and cannot be imported into the current release", the grants are
owner-provisioned: set `rbac.create: false`. Never use `--take-ownership` for them.

## Outbound connections

Set `outbound.url` to the exact HTTPS observation receiver supplied by enrollment. Put a TLS client certificate and key in `tls.crt` and `tls.key` of the referenced Secret. Put the receiver CA bundle in `client-ca.crt` in the Secret, or in the ConfigMap if `tls.clientCaConfigMap` is set. The chart creates a Pod health endpoint in this mode. Observation traffic only leaves the cluster over mTLS, and the chart creates no Service. The existing v0alpha2 payload carries the Kubernetes cluster UID, the default resource inventory and the configured Workload Inventory. The published body is at most 4 MiB. The cluster needs egress to the receiver and its Kubernetes API.

If the installation uses a private gateway without shared DNS, enrollment can provide `outbound.receiverAddress` for the IPv4 gateway. The chart maps only the hostname in `outbound.url` inside the observer Pod. The HTTPS URL, certificate validation and TLS server name still use the hostname.

For private pull, omit `outbound.url`, set `tls.clientIdentity` and use the existing server certificate and client CA. The chart rejects inbound peers when outbound is enabled.

## Cluster role

`clusterRole` defaults to `workload`. Set `clusterRole: management` when this cluster is itself the
OpenKubes management plane. The producer then reports it once as the management plane from its own
observation, without a separate management identity, and the snapshot is no longer partial for that
reason. Do not combine it with `hosting.managementName`.

## Replacing the hosting producer

The optional `hosting` values use the same producer and chart as regular enrollment. Set `deployment` to the existing host application Deployment in the release namespace, `managementName` to the existing management-cluster reference and `ownershipConfigMap` to an existing ConfigMap containing `ownership.json`. To preserve externally managed catalogue entries during cutover, set `observationsConfigMap` to a ConfigMap containing `observations.json`. Helm reads the referenced ConfigMaps through Pod volumes and leaves their ownership with the installation. Use `environmentName`, `region` and `placementDeployments` to carry existing presentation metadata and bounded placement observations forward. The deployment and placement RBAC grants exact named GETs in the release namespace.

Install the chart alongside the old producer, validate the Kubernetes UID-bound observation and inventory, and then promote the chart's private endpoint to the consumer's primary source. Retain the original endpoint until the new primary has passed acceptance so the consumer can be pointed back to the original source. Leave existing lifecycle and ownership authorities in place.

## Optional authoritative lifecycle observation

Set `clusterApiLifecycle.<namespace>.<name>` to the actual UID of a local Cluster API
`cluster.x-k8s.io/v1beta2` Cluster. The chart grants only `get` on those named
resources. The Producer reports the Cluster's availability independently of the
Kubernetes health of its own cluster. The consumer must authorize the binding
between the Producer's cluster UID, the Cluster API resource UID and the target
cluster UID.

## Optional Cilium receiver egress

On Cilium clusters that already provide the Producer's Kubernetes API egress,
`outbound.ciliumReceiverEgress: true` permits only TCP 443 to the configured
private IPv4 `outbound.receiverAddress`. The policy selects both this release's
Pods and its ServiceAccount. The existing API policy must be preserved. Confirm
that it selects the installed Pod before enabling the receiver policy. The
default emits no egress policy and works with other network plugins.
