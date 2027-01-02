# OpenKubes Console observed-state producer

### Hosting workload observations

In hosting-cluster mode, `OK_OBSERVER_WORKLOAD_DEPLOYMENTS` optionally selects
up to 20 comma-separated Deployment names in `OK_OBSERVER_HOSTING_NAMESPACE`.
The observer uses named GET requests; grant `get` only for those resourceNames.
Each observed Deployment produces an existing placement record with an
`observed-deployment-` ID and its own Evidence. Names include the namespace;
Evidence revisions carry resourceVersion and available/desired replicas.
No Pod environment, Secret, logs, or container configuration is projected.
These records describe current Kubernetes placements, not WorkloadClaims.
An unavailable API read fails the snapshot instead of preserving a previous
Ready observation. An empty selection preserves the existing behavior.

This small service is the read-only producer for the Console BFF query
contracts `observed.openkubes.io/v0alpha1` and
`observed.openkubes.io/v0alpha2`.

It exposes two GET resources:

```text
GET /api/console-observed-state/v0alpha1  # API version observed.openkubes.io/v0alpha1
GET /api/console-observed-state/v0alpha2  # API version observed.openkubes.io/v0alpha2
```

## Honest semantic boundary

The producer has two explicit source modes. It never discovers or switches a
mode automatically:

- `kubevirt-claims` reads only namespaced `KubeVirtClusterClaim` resources for
  the first OpenKubes management-plane adapter;
- `hosting-cluster` reads only Kubernetes `/version`, the bounded Node list and
  one explicitly named Console Deployment for the OK-170 Phase B1 path.

The hosting source projects its target as a read-only workload cluster with the
profile `Console hosting cluster`. It keeps `ok-mgmt` separate and `Unknown`,
because it observes neither the OpenKubes control plane nor Compositions. Node
names, addresses, labels, pod data and Deployment templates are discarded.

The current OpenKubes implementation provides cluster Claims and Crossplane
Conditions, but not a complete Fleet, Capability, workload-placement, findings,
or historical Evidence read model. Consequently the producer:

- maps only a Claim's `Ready` Condition to workload-cluster readiness;
- never treats Kubernetes API reachability as management-plane readiness;
- reports the management plane and unavailable lifecycle semantics as `Unknown`;
- returns empty Capability/workload/finding projections with `partial: true`;
- emits redaction-safe Evidence references derived from resource identity,
  resourceVersion and Condition status;
- ignores backend Condition messages and reasons; and
- performs no mutation and never returns Secrets, kubeconfigs, tokens, raw
  Kubernetes objects, or unrestricted Evidence payloads.

This deliberate partial result prevents the prototype UI from inventing
platform readiness. Later normative Contracts can extend or replace the source
projection without changing the Console BFF Presentation Contract.

## v2 ownership projection

The ownership-aware v2 projection assigns a tenant only from the per-object
ownership file. It does not accept a tenant environment override. The file is
loaded at process startup, is limited to 64 KiB, and each tenant value must be a
nonblank string of at most 256 characters. If the file is invalid at startup,
the service and v1 response remain available while v2 fails closed with a
generic `503`. The invalid map is retained for the lifetime of the process, so
restart the pod after correcting the ConfigMap to reload it. The v1 response
remains unchanged.

The ConfigMap `observed-state-producer-ownership` contains `ownership.json` and
is mounted read-only at `/var/run/config/openkubes/ownership`; the process reads
`/var/run/config/openkubes/ownership/ownership.json` from
`OK_OBSERVER_OWNERSHIP_FILE`. The committed manifest deliberately has no tenant
assignments. After the tenancy authority is decided, an operator may populate
the map in this shape:

```json
{
  "tenants": {
    "claim/openkubes-system/name": "tenant-a",
    "management/ok-mgmt": "tenant-a",
    "hosting/ok-shared": "tenant-b"
  }
}
```

These keys assign one tenant to one named object. This operator configuration
is provisional: the tenancy authority is pending the OK-173 tenancy decision
and is not settled platform policy.

Ownership joins use stable identity fields: Evidence references join
`clusterId` to the cluster `id`; a Capability belongs to an owner when it
contains that cluster identity; and a Placement uses canonical
`targetClusterId`. Placement display text does not establish ownership.
Neither current source mode emits Capabilities or Placements, so v2 does not
create coverage or infer available data for them. Per-owner metrics preserve
the same zero-valued inner counts as the original aggregate and keep
`metadata.partial: true`.

## Runtime

The service uses only the Python standard library. In-cluster configuration is
read from the standard ServiceAccount token and CA mounts. Important values:

The runtime image removes `pip`, packaging tools and all third-party
`site-packages`; dependencies must not be installed dynamically at startup.

| Variable | Default |
| --- | --- |
| `OK_OBSERVER_SOURCE_MODE` | `kubevirt-claims` |
| `OK_OBSERVER_NAMESPACE` | `openkubes-system` |
| `OK_OBSERVER_MANAGEMENT_NAME` | `ok-mgmt` |
| `OK_OBSERVER_ENVIRONMENT_ID` | `openkubes-management` |
| `OK_OBSERVER_ENVIRONMENT_NAME` | `OpenKubes management plane` |
| `OK_OBSERVER_HOSTING_NAME` | `ok-shared` |
| `OK_OBSERVER_HOSTING_NAMESPACE` | `openkubes-console` |
| `OK_OBSERVER_HOSTING_DEPLOYMENT` | `ok-console` |
| `OK_OBSERVER_HOSTING_REGION` | `unknown` |
| `OK_OBSERVER_HOSTING_ROLE` | `workload` |
| `OK_OBSERVER_API_TIMEOUT_SECONDS` | `5` |
| `OK_OBSERVER_PORT` | `8443` |
| `OK_OBSERVER_TLS_CERT_FILE` | required mounted server certificate chain |
| `OK_OBSERVER_TLS_KEY_FILE` | required mounted server private key |
| `OK_OBSERVER_TLS_CLIENT_CA_FILE` | required mounted CA for Console BFF identities |
| `OK_OBSERVER_TLS_CLIENT_IDENTITY` | required: an exact SPIFFE URI SAN for the Console BFF, or `dns:<name>.svc` for the local per-installation identity (below) |

`OK_OBSERVER_HOSTING_ROLE` designates the observed hosting cluster explicitly. With the
default `workload`, the snapshot carries a separate `OK_OBSERVER_MANAGEMENT_NAME` identity
that this source does not observe, and `metadata.partial` stays `true`. With `management`
(hosting-cluster mode only), the hosting cluster is the OpenKubes management plane: it is
reported once with role `Management plane` from its own Kubernetes observation, no separate
management identity or boundary evidence is emitted, and `metadata.partial` is `false`. The
designation adds no capability claims and works on any Kubernetes distribution, Kind included.
Lifecycle stages the source does not observe, such as OpenKubes Compositions, remain `Unknown`.

The remaining management-plane display fields may be supplied through the
`OK_OBSERVER_MANAGEMENT_*` environment variables. They are descriptive only and
do not change readiness.

The `hosting-cluster` deployment identity requires only `get/list` on Nodes,
`get` on the exact Console Deployment, and `get` on the `/version`
non-resource URL. It must not receive Secret, Pod, mutation, exec, log or broad
discovery permissions.

Build and test:

```bash
make -C platform/console/observed-state-producer verify
podman build -f platform/console/observed-state-producer/Containerfile \
  platform/console/observed-state-producer
```

GitHub Actions runs the same deterministic verification and builds the non-root
container without publishing it.

The separate OK-171 trusted-tag workflow publishes reviewed development
candidates to `ghcr.io/openkubes/observed-state-producer`. Its immutable image,
supply-chain, signing and verification contract is documented in
`OK-171-EVIDENCE.md`. Deployment manifests must use the recorded digest, never
only the discovery tag.

Before deployment, replace the image placeholder in `manifests.yaml` with a
reviewed immutable digest and provision `Secret/observed-state-producer-tls`
with `tls.crt`, `tls.key`, and `client-ca.crt`. Private keys are mounted read
only; they are never accepted through environment-variable values. The supplied
NetworkPolicy permits ingress only from pods labelled
`app.kubernetes.io/name=ok-console` in the same namespace.

The server accepts TLS 1.2 or newer. `/healthz` is an HTTPS-only, non-sensitive
probe and does not require client identity. The versioned observed-state query
requires a client certificate that chains to the explicit client CA and carries
the exact configured SPIFFE URI SAN. Missing or different identity returns a
bounded 403 and an untrusted certificate fails the TLS handshake. NetworkPolicy
is defense in depth and is not used as identity.

## Console BFF connection

Configure the BFF with:

```text
OK_CONSOLE_OBSERVED_STATE_MODE=openkubes
OK_CONSOLE_OBSERVED_STATE_URL=https://observed-state-producer.openkubes-console.svc:8443/api/console-observed-state/v0alpha1
```

The corresponding Console profile must trust the issuing server CA and present
its own narrowly issued client certificate. Certificate issuance, CA custody,
rotation overlap, revocation strategy, and recovery exercises remain deployment
responsibilities; this repository does not mint or embed production credentials.
Fixture rollback remains explicit on the Console side and must never occur
silently after an identity or TLS failure.

## Observation times

Envelope `metadata.observedAt` is the response-generation time. Claim Evidence
uses the time immediately before the claim-list API read, regardless of the
Ready Condition's `lastTransitionTime`. Management boundary Evidence uses that
same claim-list read start in claims mode and the hosting read start in hosting
mode. Hosting Evidence uses the read-start
time before the bounded Kubernetes snapshot; each selected workload Deployment
Evidence uses the time immediately before its own GET. A slow read therefore
retains its earlier observation time rather than renewing it during projection.

External bundle entries must carry `observedAt` in strict RFC 3339 form with a
`T` separator, seconds, an explicit `Z` or ±hh:mm offset and an optional
fraction of one to six digits. Only uppercase `T` and `Z` are accepted. Offsets
are limited to ±14:00 (inclusive); leap seconds are rejected. Calendar dates
must be valid. Parsing constructs the datetime from captured fields so acceptance
is identical on Python 3.10–3.13. Missing, null, non-string, invalid calendar/offset values and
times more than 60 seconds ahead of response generation cause that entry to be
omitted. Entries with non-string readiness are also omitted. Each dropped entry
emits one stdout line with a sanitized entry name of at most 63 characters
(`unknown` if unavailable) and a fixed reason code: `invalid-entry`,
`invalid-name`, `invalid-timestamp`, or `invalid-readiness`. For `invalid-name`
drops, the line carries the sanitized rejected name (at most 63 characters),
with characters outside `[a-zA-Z0-9_.-]` replaced by `?`; non-string names use
`unknown`. Diagnostic lines never contain rejected timestamp or readiness values.
An invalid management entry preserves the Unknown source boundary.
Accepted timestamps are passed through verbatim, including old timestamps,
fractional seconds and offsets. Freshness
verdicts belong to the consumer; the existing producer classifications, profiles
and API versions remain unchanged.

## Optional workload inventory

In hosting-cluster mode, set `OK_OBSERVER_WORKLOAD_INVENTORY` to an explicit
namespace-to-Deployment map such as `{"openkubes-console":["sample-ready","sample-failing"]}`.
The authenticated v0alpha2 endpoint includes `data.workloadInventory` only for
`X-OpenKubes-Workload-Inventory: v1` requests. Its versioned projection follows the
Deployment → ReplicaSet → Pod controller chain by name and UID. Events are scoped
to the projected object UID and retain that UID as involvedObjectUid. Raw messages, specs, annotations and Secrets are
excluded. Pagination and failed Deployment, ReplicaSet or Pod reads make the
inventory unavailable. Event queries select an exact resource UID and have a
separate count and time budget. A failed, incomplete or skipped Event query
produces `events: null` for that resource. An empty array records a successful
query with no matching Events.

Each Deployment includes its observed ReplicaSets, including those without Pods.
Each Pod references its parent ReplicaSet by name and UID. Consumers can verify
that relationship within the Deployment without selecting or joining raw Kubernetes
objects. The contract omits product-specific usage metrics and reporting.

Provide named Deployment GET permissions and namespace-scoped LIST permissions
for ReplicaSets, Pods and core Events. Use namespaces governed by the hosting
cluster's authorized tenant scope. The inventory scope is configured by the
operator and cannot be selected by the query client.

## Virtual Machine Inventory

An authenticated automation client can request `X-OpenKubes-Virtual-Machine-Inventory: v1` on the v0alpha2 query; a producer in Outbound mode includes the inventory in every published snapshot. Enable it on a producer deployed on the KubeVirt cluster in `hosting-cluster` mode. Set `OK_OBSERVER_VM_INVENTORY_NAMESPACES` (chart: `vmInventory.namespaces`) to a JSON list of up to sixteen explicit namespaces, for example `["vm-lab"]`. The inventory inherits the existing `hosting/<name>` tenant ownership. Enable only namespaces this tenant is authorized to see.

The chart renders these Roles for `vmInventory.namespaces`. Otherwise grant the producer's ServiceAccount `list` on `virtualmachines` and `virtualmachineinstances` (`kubevirt.io`), `openkubesvms` (`vm.openkubes.io`), and `persistentvolumeclaims` (core API) and `kubevirtmachines` (`infrastructure.cluster.x-k8s.io`) in those namespaces using Roles and RoleBindings. The OpenKubesVM API may be absent on infrastructure hosting only native VMs. The projected inventory excludes raw objects and credential material. Every KubeVirt VirtualMachine is one inventory row; `management` classifies it from verified relationships, never from names alone: `OpenKubes` when its controller reference is an OpenKubesVM whose status records this VM's UID; `CAPK` when the VM carries the cluster-api-provider-kubevirt labels naming a KubevirtMachine of the same name in its own namespace and that KubevirtMachine exists (with a matching `kubevirt://` provider ID when set; CAPK sets no owner reference); `Unverified` when a claimed owner cannot be verified; `KubeVirt` otherwise. The OpenKubesVM and Cluster API types may be absent. Native OS reporting depends on the guest-agent observation.

A complete read reports `observed` with an observation time and up to 100 VMs; a namespace without VMs contributes none, so an empty list is a valid observation. When more VMs exist, the first 100 in namespace and name order are reported with `truncated: true`. The complete serialized observation (the exact compact JSON body sent over Pull or Outbound) is also budgeted to 1 MiB, the Console's Outbound receiver limit: trailing VM rows are dropped deterministically until the snapshot fits, and the inventory is marked `truncated: true`. A cluster that serves no `kubevirt.io` VirtualMachine API (404) reports no inventory, exactly like an unconfigured producer. Permission errors, incomplete supporting lists (instances, OpenKubesVMs, claims) and deadline failures report `unavailable`. Existing queries retain their original payload.

For diagnostic consumers, the workload projection includes `readyReplicas` when the Deployment controller has observed the current generation. An omitted ready count in that generation means zero. An unobserved generation reports `null`. Containers expose a bounded `previousExitCode`, when present. A UID-matched kubelet Warning for a refused image registry connection carries `registryConnectionRefused: true`. The Producer keeps the Event message and registry address out of the projection. An absent marker does not establish that the registry was reachable.

Set `OK_OBSERVER_DIAGNOSTIC_SERVICES` (Helm `diagnosticServices`) to explicit Service names in already enabled workload inventory namespaces. Service reads are named GETs. EndpointSlice LIST is scoped to the enabled namespace and the Service label. The Producer accepts a complete set of slices with the expected controller UID and rechecks the Service before projecting the deduplicated ready endpoint address count. The projection lists only resource identities, timestamps and counts. Omitted, denied, incomplete or misbound observations report `unavailable`. A validated empty slice can report zero. Optional Service reads have a fixed one-second budget for the inventory request.

### Local synthetic log evidence

The disabled-by-default local Slice 2 fixture can set
`OK_OBSERVER_SYNTHETIC_LOG_TARGET` to a JSON object with `cluster_uid`,
`namespace`, `deployment`, `deployment_uid`, `pod`, `pod_uid`, and
`container`. Only the `wp14-log` Deployment in
`okai-diagnostics-synthetic` is eligible. Require cluster identity, workload
inventory for that Deployment, the reserved wp14-log Pod prefix and fixture
container, the numeric local Kind API loopback, and the authenticated v0alpha2 request header
`X-OpenKubes-Synthetic-Log-Uid` with its exact Deployment UID. Ordinary
inventory requests and the outbound publisher do not read logs.

The same Producer identity and Kubernetes API TLS trust are used for named
Deployment, ReplicaSet and Pod checks. A local fixture Role must explicitly
allow GET for the exact objects and GET pods/log for the exact synthetic Pod;
the chart and existing roles do not grant these permissions by default.
Verify ownership, Pod UID, and the current running container instance around
one log request, limited to 30 seconds, fewer than 20 returned lines, fewer
than 8 KiB and a two-second source budget. Only the exact synthetic marker
is recognized. Raw lines stay within the source process, never entering
the inventory, error body or audit stream. A limit-sized reply, malformed
timestamps, unavailable source or identity churn withholds the signal.

Kubernetes addresses Pod logs by name. Identity checks before and after the
read prevent publication across churn but cannot make the source request
atomic by UID. Keep this option confined to the reserved local synthetic
fixture. The design does not qualify historical or production log collection.

### Kind-only development memory evidence

The optional `OK_OBSERVER_SYNTHETIC_MEMORY_TARGET` is restricted to the
`wp14-metrics` fixture in `okai-wp06-a`. It defaults off. Configure the
enrolled cluster and Deployment UIDs, exact Pod name and UID, and the
loopback port of the isolated OK Observability Prometheus process.
The mTLS inventory request must supply the enrolled Deployment UID in
`X-OpenKubes-Synthetic-Memory-Uid`. The projection is a development
observation with unqualified Prometheus provenance. Other inventory
consumers receive no additional field.

## Default resource inventory (`openkubes.resource-inventory/v1`)

With `OK_OBSERVER_RESOURCE_INVENTORY=true` (chart default, hosting-cluster mode only) the producer lists exactly nineteen
kinds cluster-wide with its own ServiceAccount: `nodes, namespaces, pods, deployments, replicasets, statefulsets,
daemonsets, services, jobs, cronjobs, persistentvolumeclaims, events, ingresses, networkpolicies,
horizontalpodautoscalers, poddisruptionbudgets, serviceaccounts, persistentvolumes, storageclasses`. Outbound includes `data.resourceInventory` in
every published snapshot; a Pull client requests it with `X-OpenKubes-Resource-Inventory: v1` on v0alpha2 (released
Consoles keep their payload and their 2 MiB reader limit). `openkubes.workload-inventory/v1` is unchanged.

Every item is rebuilt from a closed field list (`resource_inventory.py`): common `name`, `namespace`, `uid`,
`createdAt`, `labels`, `ownerRefs`, plus the per-kind fields of the contract. Secrets and ConfigMaps are never read;
annotations, env/envFrom, command/args, volumes, probes, managedFields, event messages and Pod/host IPs are never
emitted. Pod and node `ready` is the `Ready` condition status (`True`, `False`, `Unknown`).

The seven low-sensitivity kinds added in chart 0.9.0 (additive within v1; an older Console drops unknown kinds) carry
`ownerRefs` and these fields only:

- `ingresses`: `className`, `hosts` (≤8 unique, from `rules[].host`), `services` (≤16 unique backend Service names),
  `tls` (boolean, whether `spec.tls` is declared), `external` (≤4 unique load-balancer IPs or hostnames). The TLS
  Secret name is never copied.
- `networkpolicies`: `podSelector` (match labels; `{}` selects every Pod in the namespace), `selectorExpressions`
  (count), `policyTypes` (`Ingress`, `Egress`), `ingressRules` and `egressRules` (rule counts or null). Peers and
  ports are not copied.
- `horizontalpodautoscalers` (`autoscaling/v2`): `target` (`{kind, name}`; an item without a valid target is
  skipped), `minReplicas`, `maxReplicas`, `currentReplicas`, `desiredReplicas`, `conditions` (`AbleToScale`,
  `ScalingActive`, `ScalingLimited` with their status). Metrics and condition messages are not copied.
- `poddisruptionbudgets` (`policy/v1`): `selector`, `selectorExpressions`, `minAvailable` and `maxUnavailable` (decimal
  or percent string), `currentHealthy`, `desiredHealthy`, `disruptionsAllowed`, `expectedPods`.
- `serviceaccounts`: `automountToken` only. `secrets[]`, `imagePullSecrets[]` and token data are never copied.
- `persistentvolumes` (cluster-scoped): `phase`, `capacity`, `accessModes`, `reclaimPolicy`, `storageClass`,
  `volumeMode`, `claim` (`{namespace, name}` without UID). Volume source details (CSI volume attributes,
  `nodePublishSecretRef`, `hostPath`, NFS server) are never copied.
- `storageclasses` (cluster-scoped): `provisioner` (an item with an invalid provisioner is skipped), `reclaimPolicy`,
  `volumeBindingMode`, `allowVolumeExpansion`, `isDefault` (from the `is-default-class` annotation, the only
  annotation read). `parameters` and `mountOptions` are never copied.

### Current usage (optional, additive within v1)

With `OK_OBSERVER_RESOURCE_USAGE=true` (chart `resourceInventory.usage`, default off) the collection also reads one
NodeMetrics and one PodMetrics list (`resource_usage.py`) and adds:

- `kinds.nodes.items[].usage`: `{cpuMillicores, memoryMiB}`, or null where metrics-server reports nothing valid for that
  node.
- `usage`: `status` (`observed`, `forbidden`, `unavailable`) and `source` (`metrics-server`). Only when observed also
  `observedAt` (the oldest sample), `window` (the longest sampling window), `truncated`, `coverageChecked`, `partial` and the
  columns `namespaces` (at most 500, in name order), `cpuMillicores` and `memoryMiB`. The columns have equal length and the
  same index is the same namespace.
- `usage.partial` marks the namespaces with an incomplete sum, one bit each in column order: lowercase hex, four namespaces
  per character, highest bit first, padded with zero bits. For six namespaces, `48` (`0100 1000`) marks the second and the
  fifth. It is empty when none is marked.

Values are integers, rounded up once from the exact sum: a positive value is at least 1 and only a measured zero is 0.
Rounding adds less than 1 millicore and 1 MiB to the reported sum, a large share of a very small value; what a missing Pod
used is not part of that. Pod usage is summed per namespace here; no Pod or container name or value is emitted. Nothing is
estimated and a missing value is never 0: a namespace with an unreadable or repeated Pod sample is left out, and so is a
node. Both lists must succeed, otherwise `usage` carries only the status and every node `usage` is null. Node usage
includes system processes, so it is not the sum of the namespaces.

A namespace sum covers the Pods metrics-server reports. A namespace is marked in `partial` when a Pod that the inventory
lists with a running container has no sample, for example because it just started. `coverageChecked` says only that this
comparison of Pod names was made, before any row was dropped for the transport budget; it does not check single containers.
It is false when the inventory's Pod list is truncated or not observed; `partial` is then empty, and the sums may be low. A
namespace that is not listed has no reported value, which never means zero: it has no usable sample, or `truncated` is true
and it comes after the last one listed.

`usage` takes at most 40,000 bytes as the compact JSON the producer sends; with longer values the last namespaces are
dropped and `truncated` is true. Measured for 500 namespaces with names of 63 characters (the longest Kubernetes allows):

| In every namespace | Every sum complete | Every sum partial |
| --- | --- | --- |
| 250 millicores, 1 GiB | 37.7 KB | 37.8 KB |
| 64 cores, 256 GiB | 39.7 KB | 39.8 KB |

`observedAt` is the time metrics-server reports, unchanged even when it is old: the Console decides what is stale. A sample
more than 60 s ahead of the producer's clock (the skew accepted for other observations) is unreadable.

The two requests run after all nineteen kinds, in one background thread. The inventory is released first, and each query
then waits for usage at most 1 s after the requests began and never longer than 3.5 s after that query itself started,
because the Console's Pull reader gives up after 5 s in total. Without an answer by then, usage is `unavailable` for that
query. So a missing, failing, slow or hanging metrics-server never removes an inventory kind, never makes one query wait for
another's usage, and delays a query by at most that wait. The thread checks its 1 s budget between steps and discards a late
result; a blocked socket can keep it longer, and until it ends no second read starts.

Usage is added only after the inventory was fitted to the transport budget and only takes the space that is left: without
room it is `unavailable` with null, or without, node `usage`, and absent when even the status does not fit. metrics-server
ignores `limit`: each response is bounded to 4 MiB instead, and a larger one makes usage `unavailable`.

Secrets and ConfigMaps remain excluded: the chart grants neither, and the chart test fails if any role does.
A cluster without `autoscaling/v2` or `policy/v1` reports that kind as `unavailable`; the other kinds are unaffected.

Bounds: at most 500 items per kind (nodes and events 200; events are Warnings first, then newest first, chosen from at
most 1000 read), labels 16 per object (key and value at most 63 characters), ownerRefs 4, containers 8, ports 16,
conditions 8, external addresses 4, Ingress hosts 8 and backend Services 16. Each kind carries `truncated: true` when anything was cut. A kind the producer
cannot list is `forbidden` (401/403) or `unavailable` (404, error, deadline) without `items`, never an empty list.
A collection makes at most 48 paged list requests within 3 s (paging every kind to its bound takes 43) and is reused for 10 s across requests. The whole
snapshot carrying the inventory is budgeted to 4 MiB by dropping trailing items of the largest kind (marked
truncated); the Outbound body cap is 4 MiB.

## Local per-installation identity (Console chart dependency)

The Console Helm chart can install this Producer as a dependency so that a standard installation observes its own
cluster. In that mode the client identity is `dns:<name>.svc`. It is accepted only from a certificate that:
- chains to the configured client CA;
- carries exactly that one DNS SAN;
- carries no URI SAN.

The Console chart generates a dedicated CA for each installation. That CA issues only this Producer's server
certificate and the Console's client certificate, and it is this Producer's only client CA. A certificate from
another installation fails the TLS handshake before the identity check. A SPIFFE workload certificate never satisfies
the local identity. Remote clusters and external PKI keep using the exact SPIFFE URI, matched as before.

Security implication: the Console chart discards the per-installation CA key after issuing the two certificates, so
no further certificate can be minted. The Console client key is stored in a Secret in the release namespace, next to
the other chart-generated keys. Anyone who can read Secrets there can act as that Console towards this Producer. This
is the same boundary as the Console's own generated credentials.
