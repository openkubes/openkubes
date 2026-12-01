---
title: "Bring Your Own Host. Keep Your Own Host."
description: "From Cluster API to sovereign Kubernetes lifecycle management: native in-place hooks, the OpenKubes No-Replacement Guard, and a five-host E2E experiment."
---

# Bring Your Own Host. Keep Your Own Host.

*From Cluster API to Sovereign Kubernetes Lifecycle Management with OpenKubes*

Kubernetes made applications portable. Cluster API made Kubernetes clusters declarative. But what happens when the infrastructure itself is not disposable?

In an elastic cloud, replacing a virtual machine during a Kubernetes upgrade can be a sensible strategy. An industrial edge site with exactly five servers, a sovereign data center with strict operational boundaries, or an AI platform with scarce GPU hosts may have different requirements.

Upgrade Kubernetes. Keep the infrastructure. Preserve the identities. Never implicitly authorize a destructive operation.

This article follows [Why We Built the OpenKubes BYOH Controller](/openkubes-byoh-controller/) with a concrete engineering result: on November 24, 2026, we upgraded a five-host cluster using native CAPI hooks and our additional safety and execution components. This is a historical lab result, not a GA announcement.

## 1. What is Cluster API?

[Cluster API](https://cluster-api.sigs.k8s.io/) (CAPI) applies Kubernetes-style declarative APIs and controller reconciliation to Kubernetes cluster lifecycle itself. Operators describe desired topology, Kubernetes versions and infrastructure configuration; controllers work toward that state.

A management cluster runs the controllers and stores the desired state. A workload cluster runs applications. Infrastructure providers implement infrastructure-specific operations; bootstrap providers supply the configuration needed to initialize or join nodes.

| Resource | Responsibility |
| --- | --- |
| Cluster | Represents a managed cluster |
| KubeadmControlPlane | Manages a kubeadm-based control plane |
| MachineDeployment | Manages worker Machines and rollouts through MachineSets |
| MachineSet | Maintains Machines for a template revision |
| Machine | Represents an individual Kubernetes machine lifecycle |
| Infrastructure Machine | Provider-specific infrastructure representation |
| Bootstrap configuration | Supplies node initialization or join configuration |

[![Management cluster, CAPI controllers, infrastructure and bootstrap providers, and workload cluster](bring-your-own-host-keep-your-own-host-capi.svg)](bring-your-own-host-keep-your-own-host-capi.svg)

[Open diagram in full size](bring-your-own-host-keep-your-own-host-capi.svg)


Providers include CAPD for Docker-based development, CAPA for AWS, CAPZ for Azure, CAPV for vSphere, CAPK for KubeVirt, and CAPM3 for Metal3. BYOH connects existing Linux hosts. See our [CAPD tutorial](/tutorials/capd-local-dev-environment/) and [Kubernetes Anywhere](/openkubes-blog-post/) for related introductions.

## 2. Immutable infrastructure meets fixed infrastructure

Traditional CAPI rollouts may replace outdated Machines with new ones. This is useful for refreshing infrastructure and reducing configuration drift. It is not necessarily suitable for a finite pool of already-provisioned hosts.

A new Machine does not magically create a new physical server. Even with spare hosts, replacement may trigger reset and reprovisioning rather than an update of the existing Kubernetes installation.

[![Machine replacement changes the Machine UID; in-place update preserves the original Machine UID](bring-your-own-host-keep-your-own-host-replacement.svg)](bring-your-own-host-keep-your-own-host-replacement.svg)

[Open diagram in full size](bring-your-own-host-keep-your-own-host-replacement.svg)


The question is not whether immutable infrastructure is good or bad. It is whether replacement is appropriate and authorized for the environment.

## 3. BYOH: decoupling infrastructure from Kubernetes

The [OpenKubes BYOH provider](https://github.com/openkubes/ok-baremetal-byoh) is a maintained downstream fork of the superbrothers BYOH project, itself derived from VMware Tanzu BYOH. We preserve upstream history, attribution and licensing.

Hosts are provisioned independently of Cluster API. A host agent registers a Linux host as a ByoHost resource in the management cluster. A ByoMachine associates an available host with the CAPI Machine, and the agent installs the Kubernetes components and bootstraps the node.

The underlying infrastructure already exists, whether physical or virtual. Kubernetes provisioning and infrastructure provisioning are separate operations. The provider does not depend on the infrastructure service used to create the hosts.

## 4. Native in-place updates and rollout budgets

CAPI introduced native in-place update extension points in v1.12. Our recorded experiment used CAPI v1.14.4 with the Runtime SDK and InPlaceUpdates feature gates enabled as applicable.

| Native hook | Purpose |
| --- | --- |
| CanUpdateMachine | Evaluate Machine in-place eligibility |
| CanUpdateMachineSet | Evaluate eligibility for MachineSet-managed updates |
| UpdateMachine | Coordinate the extension's update and completion |

CAPI coordinates reconciliation and rollout decisions. These extension points do not themselves implement host package upgrades, host-specific authorization or a no-replacement admission boundary.

MachineDeployment rolling updates expose maxSurge (extra Machine capacity) and maxUnavailable (permitted unavailability relative to desired replicas). KubeadmControlPlane has its own rolling-update strategy with maxSurge and control-plane-specific checks; it does not expose the same maxUnavailable setting.

A conceptual fixed-capacity worker rollout fragment is:

```yaml
rollingUpdate:
  maxSurge: 0
  maxUnavailable: 1
```

This is an illustrative fragment, not a claim about the exact MachineDeployment manifest in the experiment. The documented control-plane configuration did set maxSurge to zero. Whether a rollout can proceed depends on eligibility, availability accounting and health conditions.

**Zero surge does not mean zero replacement.** A controller can still attempt deletion and subsequent creation. Nor does a Machine availability budget guarantee workload availability: replicas, PodDisruptionBudgets, resources, storage and network dependencies matter.

See the [upstream in-place update documentation](https://cluster-api.sigs.k8s.io/tasks/experimental-features/runtime-sdk/implement-in-place-update-hooks.html).

## 5. Reconciliation is not authorization

When an extension declines an in-place transition, a replacement fallback may be a valid choice for a general-purpose reconciler. In a protected fixed-host environment it can violate the operator's intent.

An authorization to upgrade Kubernetes must not silently authorize Machine deletion, host reset, reassignment, topology change or replacement.

Our proposed [BYOH No-Replacement Safety Contract](https://github.com/openkubes/ok-baremetal-byoh/blob/main/docs/adr/ADR-001-byoh-no-replacement-safety.md) makes these boundaries explicit. It requires the original Machine, infrastructure Machine, host identity and expected topology to be preserved, or the operation to stop.

## 6. What OpenKubes added

These are engineering components, not merely CAPI configuration.

[![The OpenKubes BYOH Lifecycle Architecture: upstream CAPI, independent admission safety, OpenKubes extensions, existing hosts and evidence](bring-your-own-host-keep-your-own-host-architecture.svg)](bring-your-own-host-keep-your-own-host-architecture.svg)

[Open diagram in full size](bring-your-own-host-keep-your-own-host-architecture.svg)

*Conceptual overview: the Guard enforces protected API mutations independently of the Runtime Extension, not as a sequential execution step. Blue identifies upstream CAPI, green identifies OpenKubes engineering and amber identifies the independent safety boundary.*

| Upstream foundation | Additional OpenKubes implementation |
| --- | --- |
| CAPI reconciliation | Explicit lifecycle safety contract |
| Runtime SDK hooks | BYOH-specific Runtime Extension |
| Kubernetes admission | Independent No-Replacement Guard |
| Kubernetes RBAC | Scoped, time-bounded upgrade grants and distinct service identities |
| Rollout coordination | Per-host approval and health gates |
| BYOH agent | Checkpoint-based host upgrade executor |
| Package infrastructure | Pinned package locks and checksum verification |
| Reconciliation and retries | Controlled forward recovery and persistent operation state |
| Kubernetes status | Independent host, Node, identity and connectivity verification |
| Logs and events | Structured evidence and artifact provenance tooling |

### Independent admission enforcement

The [No-Replacement Guard](https://github.com/openkubes/ok-baremetal-byoh/tree/main/internal/safety/noreplacement) evaluates protected API mutations independently of the Runtime Extension. The protected scope uses namespace protection and a trusted registry bound to cluster identity. Its matching webhooks use fail-closed admission.

It rejects unauthorized Machine creation and deletion, relevant identity-changing transitions and unauthorized controller intent changes. It also checks relevant BYOH transitions. A version upgrade is not permission to scale or replace a protected Machine.

[![Independent Kubernetes API admission boundary rejecting replacement while allowing authorized transitions](bring-your-own-host-keep-your-own-host-guard.svg)](bring-your-own-host-keep-your-own-host-guard.svg)

[Open diagram in full size](bring-your-own-host-keep-your-own-host-guard.svg)


The guard is not a universal host security mechanism. Privileged administrative bypass, direct host access and external infrastructure control planes require separate protections.

### Explicit upgrade grants

Our grant model binds a change to the KubeadmControlPlane or MachineDeployment UID, the exact source and target versions, and a limited authorization window. The historical workflow used separate approver and initiator ServiceAccounts and explicit per-host approval. The same human operated both service identities in the lab; this is not evidence of two-person approval.

### BYOH Runtime Extension

Our [Runtime Extension](https://github.com/openkubes/ok-baremetal-byoh/tree/main/internal/inplace/extension) handles supported forward, version-only transitions with a pinned package target. It resolves live Machine, ByoMachine and ByoHost relationships, checks whether another host is upgrading, waits for host approval, and defers workers until the control plane reaches the target.

The extension drains nodes using Kubernetes eviction mechanisms, respecting PodDisruptionBudgets, then requests the host operation through ByoHost. It independently checks the Node's observed version before reporting success.

The original concurrency check was not an atomic lock. Explicit one-at-a-time operator approval was the binding progression gate in the experiment.

### Checkpoint-based host executor

The [Host Upgrade Executor](https://github.com/openkubes/ok-baremetal-byoh/tree/main/agent/inplaceupgrade) receives a request through ByoHost.spec.inPlaceUpgrade and reports through ByoHost.status.inPlaceUpgrade.

It verifies prerequisites and repository key material, downloads pinned packages and checks SHA-256 values, upgrades kubeadm, runs the appropriate kubeadm upgrade operation, updates kubelet and kubectl, and verifies the host and Node. The first control plane uses kubeadm upgrade apply; subsequent control planes and workers use kubeadm upgrade node. The executor does not invoke kubeadm reset during the upgrade.

[![Native hooks, OpenKubes grant and approval gates, runtime extension, ByoHost request, host executor and verification](bring-your-own-host-keep-your-own-host-execution.svg)](bring-your-own-host-keep-your-own-host-execution.svg)

[Open diagram in full size](bring-your-own-host-keep-your-own-host-execution.svg)


### Controlled forward recovery

Persistent checkpoints bind completed steps to the Machine identity, version and role. Critical package and kubeadm operations run in transient systemd units designed to survive agent restarts. A waiting timeout does not imply the underlying host process stopped.

Failed operations are diagnosed and recovered forward, with separately authorized attempts where needed. We do not promise an in-place Kubernetes downgrade. Disaster recovery from an etcd snapshot is a separate operation.

## 7. Five hosts. Zero replacements.

On November 24, 2026, our isolated Scaleway E2E cluster ran a CAPI-driven Kubernetes upgrade from v1.36.6 to v1.37.2. The cluster comprised three stacked-etcd control planes and two workers on existing hosts. <!-- provider-neutrality: allow (historical E2E lab evidence) -->

The actual sequence was control plane 1, control plane 3, control plane 2, worker 1, worker 2. Each host was approved and verified before the next.

| Observed metric | Result |
| --- | --- |
| Hosts upgraded | 5 / 5 |
| Additional hosts | 0 |
| Machine, ByoMachine, ByoHost, Node replacements | 0 |
| Original resource UIDs | 20 / 20 preserved |
| etcd member identities | 3 / 3 preserved |
| Connectivity and NetworkPolicy checks | 70 / 70 |
| Final Kubernetes version | v1.37.2 |

The [public E2E protocol](https://github.com/openkubes/ok-baremetal-byoh/blob/main/docs/scaleway-kubeadm-e2e/inplace-upgrade-testprotocol.md) records component revisions, evidence, deviations and limitations. <!-- provider-neutrality: allow (historical E2E lab evidence) -->

## 8. The 54-minute safety test we did not plan

During the worker rollout, an extension defect caused CanUpdateMachineSet to decline the transition. CAPI attempted to replace an existing worker Machine. From 17:08:51 UTC to 18:02:26 UTC, the guard rejected the recorded DELETE attempts.

[![Observed 54-minute replacement-denial window and final identity preservation results](bring-your-own-host-keep-your-own-host-evidence.svg)](bring-your-own-host-keep-your-own-host-evidence.svg)

[Open diagram in full size](bring-your-own-host-keep-your-own-host-evidence.svg)


The independent safety boundary held even though the extension made an incorrect eligibility decision. We corrected the extension, addressed a guard defect affecting legitimate MachineSet-related metadata changes, and completed the authorized operation.

This incident demonstrates why the guard is independent of the update mechanism. A blocked replacement is successful safety evidence, not by itself a successful upgrade.

**Reconciliation is not authorization.**

## 9. Verification: Ready is not enough

A replacement rollout can also produce a healthy cluster. Ready does not prove that the original infrastructure and identities survived.

Our verification tooling records before-and-after Machine, ByoMachine, ByoHost and Node UIDs; observed versions; etcd health and member IDs; readiness probes; connectivity and NetworkPolicy results; admission denials; logs; package checksums and artifact provenance.

The experiment recorded independently rebuilt artifacts compared byte for byte with their published counterparts, but the artifacts were not signed. The protocol also identifies gaps in per-command provenance. Evidence must distinguish what was observed from what was inferred.

## 10. Beyond upgrades: a sovereign host lifecycle

[![Registration, provisioning, operation, authorized upgrade, separate reset and cleanup, and host reuse](bring-your-own-host-keep-your-own-host-lifecycle.svg)](bring-your-own-host-keep-your-own-host-lifecycle.svg)

[Open diagram in full size](bring-your-own-host-keep-your-own-host-lifecycle.svg)


Our broader engineering covers container runtime upgrades, native BYOH reset, network and runtime cleanup, host reuse, reprovisioning, decommissioning and reproducible artifact delivery. Each operation has its own qualification scope.

In-place upgrade preserves Kubernetes identities. Explicit reset and reprovisioning may legitimately change those identities while retaining the infrastructure host. An upgrade grant does not implicitly grant decommissioning authority.

## 11. What we have proven — and what we have not

The historical experiment demonstrates a successful five-host upgrade with all twenty resource UIDs preserved and observed replacement attempts denied. Four product defects were corrected during the run, so the result applies to the documented component revisions, not simply the starting deployment.

The protocol records 13 failed API readiness probes, 11 during control-plane upgrades. We do not claim zero downtime. The original security review was NO-GO for production, including deferred atomic serialization, authorization replay and admission hardening. The lab used an explicitly approved Cilium pre-release. A restore into the running cluster and the guard outage drill were not exercised in that run.

The broader GA qualification is separate. This article does not claim that later release candidates have passed their acceptance gates.

## 12. Sovereignty through contracts

Cluster API supplies declarative reconciliation. BYOH separates Kubernetes provisioning from infrastructure provisioning. OpenKubes adds explicit authorization, independent admission protection, controlled host execution, recovery and evidence.

We did not reinvent Cluster API. We extended it where the requirements of existing, finite, independently managed infrastructure demanded additional capabilities.

**Bring Your Own Host. Keep Your Own Host. Upgrade Your Own Host.**

Your infrastructure. Your lifecycle. Your rules.

## Explore the implementation

- [OpenKubes BYOH source](https://github.com/openkubes/ok-baremetal-byoh)
- [In-place upgrade runbook](https://github.com/openkubes/ok-baremetal-byoh/blob/main/docs/inplace-upgrade.md)
- [Executed rollout plan](https://github.com/openkubes/ok-baremetal-byoh/blob/main/docs/scaleway-kubeadm-e2e/inplace-upgrade-ha1-rollout.md) <!-- provider-neutrality: allow (historical E2E lab evidence) -->
- [E2E test protocol](https://github.com/openkubes/ok-baremetal-byoh/blob/main/docs/scaleway-kubeadm-e2e/inplace-upgrade-testprotocol.md) <!-- provider-neutrality: allow (historical E2E lab evidence) -->
- [BYOH Advanced Guide](/docs/byoh/advanced-guide/)
- [The Contract Is the Guardrail](/the-contract-is-the-guardrail-blog-post/)
- [The Sovereign Kubernetes Stack](/architecture/series/sovereign-kubernetes-stack/)
