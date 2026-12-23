# OpenKubes

**Learn. Provision. Observe. Operate.**

OpenKubes is an open-source framework for building sovereign Kubernetes
platform distributions. Use the OK CLI to provision and operate clusters on
infrastructure you control.

<!-- README animation adapted from docs/media/openkubes-hero-light.mp4. -->
<p align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="./docs/media/openkubes-hero-light-poster.webp">
    <img src="./docs/media/openkubes-cluster-hero.gif" width="760" alt="OpenKubes animation showing infrastructure, management, shared services and AI clusters">
  </picture>
</p>

[Install the OK CLI](#install-the-ok-cli) ·
[Quick Start](#quick-start) ·
[Explore the ecosystem](#the-openkubes-ecosystem) ·
[Project website](https://openkubes.org/)

## Install the OK CLI

The stable `ok` CLI is available for macOS and Linux on arm64 and amd64.
With Homebrew, run the following commands. The trust step applies to Homebrew 7
and later. [Homebrew tap](https://github.com/openkubes/homebrew-tap#readme)

```bash
brew tap openkubes/tap
brew update
brew trust openkubes/tap  # Homebrew 7 and later
brew install openkubes/tap/ok
ok version
```

For direct installation, use the bundle, installer, and checksums from the
[latest stable OK CLI release](https://github.com/openkubes/ok-cluster/releases/latest).
See the [installation guide](https://github.com/openkubes/ok-cluster/blob/main/docs/byoh-installation.md)
for activation, upgrades, and operator requirements.

## Quick Start

The Bring Your Own Host (BYOH) quickstart uses three Ubuntu AMD64 hosts for
management, control plane, and worker roles. Prepare root SSH access, verified
host fingerprints, and an audit collector. The signed runtime runs on macOS
arm64 and Linux arm64 or amd64. [BYOH quickstart and prerequisites](https://github.com/openkubes/ok-cluster/blob/main/docs/byoh-quickstart.md)

```bash
ok init
ok up
ok status
```

`ok init` verifies the signed runtime and saves the installation context.
Review the plan presented by `ok up` and confirm it to provision the cluster.
Use `ok status` to check the result. To explore Kubernetes on your workstation,
start with the [OK Local tutorials](https://github.com/openkubes/ok-local#tutorials).

## The OpenKubes ecosystem

### Released tools and public learning resources

| Component | Purpose | Start here |
| --- | --- | --- |
| [OpenKubes Academy](https://github.com/openkubes/ok-academy) | Guided lessons and practice in English and German | [Operator Trainer](https://trainer.openkubes.org/) |
| [OK Local](https://github.com/openkubes/ok-local) · [Oki](https://github.com/openkubes/oki) | Local Kubernetes tutorials and an illustrated guide | [Local tutorials](https://github.com/openkubes/ok-local#tutorials) · [Oki guide](https://oki.openkubes.org/) |
| [OK Cluster](https://github.com/openkubes/ok-cluster) | The `ok` CLI for provisioning, upgrading, and retiring BYOH clusters | [CLI releases](https://github.com/openkubes/ok-cluster/releases/latest) · [BYOH quickstart](https://github.com/openkubes/ok-cluster/blob/main/docs/byoh-quickstart.md) |
| [OK Fleet](https://github.com/openkubes/ok-fleet) | The `ok2` terminal UI for viewing Kubernetes fleets | [Fleet documentation](https://github.com/openkubes/ok-fleet#readme) · [Fleet releases](https://github.com/openkubes/ok-fleet/releases/latest) |
| [OK Linux](https://github.com/openkubes/ok-linux) · [OK Storage](https://github.com/openkubes/ok-storage) · [OK Observability](https://github.com/openkubes/ok-observability) | Host OS profiles, storage contracts, and observability | [OS profiles](https://github.com/openkubes/ok-linux#profiles) · [Storage guide](https://github.com/openkubes/ok-storage#readme) · [Observability docs](https://openkubes.org/observability/) |

### Reference implementations and work in progress

- **[OKLab](https://github.com/openkubes/ok-lab)** and **[OpenKubes BYOH](https://github.com/openkubes/ok-baremetal-byoh)** document the lifecycle runtime and Cluster API provider for existing Linux hosts. [OKLab Day-0 guide](https://github.com/openkubes/ok-lab/blob/main/docs/day0-deployment.md) · [BYOH Advanced Guide](https://openkubes.org/docs/byoh/advanced-guide/)
- **[OK Console](https://github.com/openkubes/ok-console)** offers a local preview of fleet visibility, workload evidence, and access workflows using recorded fixtures. [Console evaluation guide](https://openkubes.org/console/)
- **[OK VM](https://github.com/openkubes/ok-vm)** is developing Kubernetes-native VM lifecycle management with KubeVirt. [VM architecture](https://github.com/openkubes/ok-vm/blob/main/docs/architecture.md)
- **[OK AI](https://openkubes.org/ai/)** documents self-hosted AI services and previews agent integrations. [AI architecture and examples](./platform/ai/README.md)

### Roadmap

The architecture backlog includes a proposed GitOps capability contract and
proposed virtual-cluster models. Follow the decisions for their status and scope.
[GitOps ADR](./architecture/decisions/ADR-Platform-011-gitops.md) ·
[Virtual-cluster models ADR](./architecture/decisions/ADR-Platform-050-virtual-cluster-models.md)

## Architecture

OpenKubes defines versioned contracts for platform capabilities. Each capability
can use implementation profiles suited to its environment and conformance tests
for its guarantees. **OpenKubes Platform (OKP)** is the reference distribution.
[Naming and terminology](./NAMING.md) ·
[Platform engineering method](./docs/platform-engineering-method.md)

[![OpenKubes platform architecture](./docs/openkubes_platform_architecture.svg)](https://openkubes.org/architecture/)

[OpenKubes project family](./docs/openkubes-family.md) ·
[Architecture documentation](https://openkubes.org/architecture/) ·
[ADR index](./architecture/decisions/) ·
[Knowledge Graph data](./docs/knowledge-graph.json)

See how the contracts apply to storage, ingress, observability, and cluster
registration in the [Open-RMF integration ADR](./architecture/decisions/ADR-Platform-019-robotics-fleet-orchestration.md).

<details>
<summary>Selected platform architecture decisions</summary>

See each ADR for its current status and scope.

| ADR | Decision |
| --- | --- |
| [ADR-Platform-001](./architecture/decisions/ADR-Platform-001-contracts-not-components.md) | Framework ownership of capability contracts |
| [ADR-Platform-002](./architecture/decisions/ADR-Platform-002-distribution-layer.md) | openkubes/openkubes is the Distribution and Integration Layer |
| [ADR-Platform-003](./architecture/decisions/ADR-Platform-003-capi-platform-v4.2-prototype.md) | capi-platform-v4.2 is the historical Platform Orchestrator prototype |
| [ADR-Platform-004](./architecture/decisions/ADR-Platform-004-runner-is-implementation-detail.md) | Runner is an implementation detail — ok-cluster as shared backend |
| [ADR-Platform-005](./architecture/decisions/ADR-Platform-005-shared-ai-services.md) | Shared AI Services Layer |
| [ADR-Platform-006](./architecture/decisions/ADR-Platform-006-mgmt-cluster.md) | ok-mgmt as the OpenKubes Management Cluster |
| [ADR-Platform-007](./architecture/decisions/ADR-Platform-007-capi-responsibility-split.md) | Cluster API responsibility split between infrastructure bootstrap and cluster operations |
| [ADR-Platform-008](./architecture/decisions/ADR-Platform-008-mgmt-cluster-type.md) | Management-cluster type for Talos |
| [ADR-Platform-009](./architecture/decisions/ADR-Platform-009-storage-contract.md) | Storage contract — Longhorn as v1 implementation, three storage classes |
| [ADR-Platform-010](./architecture/decisions/ADR-Platform-010-ingress-contract.md) | Ingress capability contract and the reference ingress class |
| [ADR-Platform-011](./architecture/decisions/ADR-Platform-011-gitops.md) | GitOps platform capability |
| [ADR-Platform-012](./architecture/decisions/ADR-Platform-012-air-gapped-image-mirroring.md) | Air-gapped image mirroring — ok-linux golden images, no runtime Factory dependency |
| [ADR-Platform-013](./architecture/decisions/ADR-Platform-013-workload-cluster-registration.md) | Workload cluster registration contract and credential ownership |
| [ADR-Platform-014](./architecture/decisions/ADR-Platform-014-constrained-edge-profile.md) | Constrained edge implementation profile — Constraint Envelope concept |
| [ADR-Platform-015](./architecture/decisions/ADR-Platform-015-agentic-ai.md) | Agentic AI capability — Agent Interface Contract, read-only boundary |
| [ADR-Platform-016](./architecture/decisions/ADR-Platform-016-os-capability-contract.md) | OS Capability Contract |
| [ADR-Platform-017](./architecture/decisions/ADR-Platform-017-constraint-envelopes.md) | Constraint Envelopes — envelope-scoped guarantees |
| [ADR-Platform-018](./architecture/decisions/ADR-Platform-018-observability-capability.md) | Observability capability — per-cluster stack with provisioning readiness gate |
| [ADR-Platform-019](./architecture/decisions/ADR-Platform-019-robotics-fleet-orchestration.md) | Robotics Fleet Orchestration — Open-RMF profile on OpenKubes contracts |
| [ADR-Platform-020](./architecture/decisions/ADR-Platform-020-shared-platform-services.md) | Shared platform services capability |
| [ADR-Platform-021](./architecture/decisions/ADR-Platform-021-read-only-platform-diagnostics-contract.md) | Read-Only Platform Diagnostics Contract |
| [ADR-Platform-022](./architecture/decisions/ADR-Platform-022-distribution-framework-not-a-distribution.md) | OpenKubes framework and platform distributions |
| [ADR-Platform-023](./architecture/decisions/ADR-Platform-023-capi-infrastructure-providers-as-implementation-profiles.md) | CAPI infrastructure providers as Implementation Profiles |
| [ADR-Platform-024](./architecture/decisions/ADR-Platform-024-observability-install-as-opt-in-gated-command.md) | Observability install and readiness gate as an opt-in ok-cluster command |
| [ADR-Platform-025](./architecture/decisions/ADR-Platform-025-datacenter-secret-sync-profile.md) | Datacenter secret-sync profile using Vault and Vault Secrets Operator |
| [ADR-Platform-026](./architecture/decisions/ADR-Platform-026-vertical-layer.md) | Vertical Layer — ok-robotics / ok-ai / ok-iot as forcing consumers |
| [ADR-Platform-027](./architecture/decisions/ADR-Platform-027-observability-gate-assurance-scope.md) | Assurance scope of the observability contract gate — control-plane-mediated reachability only |
| [ADR-Platform-028](./architecture/decisions/ADR-Platform-028-artifact-registry-capability.md) | Artifact Registry Capability — zot as v1 implementation |
| [ADR-Platform-029](./architecture/decisions/ADR-Platform-029-ok-messaging-capability.md) | ok-messaging capability — broker-agnostic pub/sub &amp; streaming contract |
| [ADR-Platform-030](./architecture/decisions/ADR-Platform-030-control-plane-execution-model.md) | Cluster Lifecycle Control-Plane Execution Model |
| [ADR-Platform-031](./architecture/decisions/ADR-Platform-031-ok-mgmt-disaster-recovery.md) | ok-mgmt protection and disaster recovery |
| [ADR-Platform-032](./architecture/decisions/ADR-Platform-032-openkubes-dbaas.md) | OpenKubes DBaaS — Database Platform Contracts (PostgreSQL reference) |
| [ADR-Platform-033](./architecture/decisions/ADR-Platform-033-openkubes-okp-single.md) | OpenKubes OKP Single — Capability Placement and Autonomy |
| [ADR-Platform-034](./architecture/decisions/ADR-Platform-034-ok-up.md) | `ok up` Convergence UX and Authorized Desired-State Transitions |
| [ADR-Platform-035](./architecture/decisions/ADR-Platform-035-hybrid-intent-and-control-plane-execution.md) | Hybrid Intent and Control-Plane Execution Architecture for cluster lifecycle management |
| [ADR-Platform-036](./architecture/decisions/ADR-Platform-036-openkubes-console-architecture.md) | Native OpenKubes Console — curated first delivery and evolution toward contract-adaptive UI |
| [ADR-Platform-037](./architecture/decisions/ADR-Platform-037-console-authentication-and-identity-federation.md) | Console authentication, identity federation, and break-glass access |
| [ADR-Platform-038](./architecture/decisions/ADR-Platform-038-console-session-store.md) | Console Session Store Contract and PostgreSQL reference profile |
| [ADR-Platform-040](./architecture/decisions/ADR-Platform-040-openstack-iaas-composition.md) | OpenStack as an optional OpenKubes IaaS composition |

</details>

## KISS Engineering Manifesto

We build OpenKubes step by step. These principles apply to everyone who
contributes, people and AI assistants alike.

- Start small. Solve one real problem at a time, with working software over speculative architecture.
- Add abstractions, dependencies, documents and processes only when a real need justifies them.
- Keep security, correctness and evidence non-negotiable.
- Keep issues and pull requests small and clear: one objective, with Goal, Scope and Acceptance Criteria in about 15 lines. Link specifications, ADRs and evidence instead of repeating them.
- Review for simplicity as well as correctness. Ask: can it be shorter, can it be clearer, do we need it now?
- Challenge unnecessary complexity, including complexity introduced by AI assistants.

We do not need to be perfect from day one. We need to be useful, trustworthy
and capable of evolving.

**Think big. Start small. Learn fast. Build step by step.**

## Community

Ask questions, report reproducible issues, or contribute to the repository
that owns the capability. [Community](https://openkubes.org/community/) ·
[Contributing](./CONTRIBUTING.md) · [Framework issues](https://github.com/openkubes/openkubes/issues)

## License

[Apache 2.0](./LICENSE)
