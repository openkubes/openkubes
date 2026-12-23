---
description: Explore the provider-neutral OpenKubes Kubernetes lifecycle architecture, native Cluster API reconciliation, BYOH, explicit authority and evidence.
---

# OpenKubes Lifecycle Engine

<div class="ok-features-hero">
<p class="ok-features-kicker">CONTRACTS FIRST · EVIDENCE DRIVEN · HUMAN CONTROLLED</p>
<h2>One Engine. Multiple Interfaces. Any Infrastructure.</h2>
<p>Build, operate and evolve Kubernetes clusters across compatible infrastructure — with declarative contracts, explicit authority and verifiable lifecycle operations.</p>
<p><strong>Your infrastructure. Your control. One lifecycle engine.</strong></p>
<div class="ok-features-actions"><a class="ok-features-primary" href="#one-engine-clear-responsibilities">Explore the Architecture ↓</a><a href="https://github.com/openkubes/ok-lab">View on GitHub ↗</a></div>
</div>

!!! note "Architecture preview"
    This page describes the target consolidated lifecycle architecture, not a release qualification or general availability statement. The native Make-based multi-cluster workflow provides its functional foundation. The consolidated CLI and signed runtime require their own release acceptance. Availability depends on the qualified release and its documented operating conditions.

## Kubernetes Lifecycle. Reimagined.

Operating Kubernetes across different infrastructure environments should not require a separate lifecycle engine for every provider. OpenKubes separates infrastructure provisioning from Kubernetes lifecycle management, combining established open-source components behind consistent, verifiable contracts.

**One command. One plan. One confirmation** is the target experience for an authorized lifecycle operation, without bypassing administrative grants or security boundaries.

## One Engine. Clear Responsibilities.

[![Target architecture: OK CLI dispatches to OKLab; native CAPI and BYOH reconcile cluster resources and hosts; Guard and RBAC enforce protection; independent audit collection retains API evidence. Future interfaces are separate qualification targets.](01-architecture-overview.svg)](01-architecture-overview.svg)

*Target architecture. Select the diagram for the full-size SVG.*

| Component | Responsibility |
| --- | --- |
| OK CLI | Operator interface, dispatch, status and logs; no competing lifecycle state machine. |
| OKLab | Canonical lifecycle coordination, validation, plans, workspace bindings, execution and evidence. |
| Cluster API (CAPI) | Native continuous reconciliation of cluster resources. |
| BYOH | Integration of existing compatible Linux hosts. |
| No-Replacement Guard | Enforcement of protected lifecycle rules, including prevention of unauthorized replacement. |
| Audit observer / collector | Independent off-host API audit retention, required by the current signed release contract; not the primary enforcement mechanism. |
| Infrastructure provisioner | Optional provider-specific machine, network and infrastructure state management outside OKLab. |

## From Intent to Verified Operation

The target consolidated workload operation validates declarative intent, verified host inventory, pinned management identity and explicit authority before requesting personal operator approval of a bound plan.

[![Nine lifecycle stages: read intent, validate, approve bound plan, bootstrap scoped permissions, reserve hosts, enroll through BYOH, apply native CAPI resources, register Guard, verify and retain evidence.](02-lifecycle-flow.svg)](02-lifecycle-flow.svg)

*An authorized operation follows a reviewed plan. A prior administrator grant remains necessary where required.*

Verified no-op operations require no additional confirmation. Discrepancies stop the workflow rather than silently repeating completed operations.

## Security Without Shortcuts

Management authority and workload operations use separate private workspaces. Management holds the management identity, host inventory and reservation authority. Each workload holds its own intent, inventory, authorization binding and lifecycle receipts.

[![Separate management and workload A and B workspaces feed explicit authorization and live-state verification; each workload has its own identity and evidence.](03-state-identity-isolation.svg)](03-state-identity-isolation.svg)

**Verified identity:** ownership is checked against live state and recorded evidence, not inferred solely from names or local files. A new generation under the same workload name requires a new cluster identity and preserves historical evidence.

**Protected lifecycle:** Guard, scoped Kubernetes RBAC and lifecycle checks enforce protection. Independent audit collection supplies evidence rather than replacing enforcement.

## Your Infrastructure. Your Choice.

Cloud, virtualized infrastructure and bare metal can supply compatible existing Linux hosts. The lifecycle engine consumes the host contract, not the underlying provider implementation.

[![Cloud, virtualization and bare metal supply compatible hosts through a reviewed inventory and verified identities, connectivity and HTTPS endpoints. Infrastructure credentials and provisioning state remain outside the lifecycle engine.](04-infrastructure-independence.svg)](04-infrastructure-independence.svg)

Infrastructure preparation may use existing automation or provider-specific tooling. Infrastructure credentials, provisioning state and infrastructure teardown remain with the infrastructure operator.

**Portability objective:** the same CLI, engine and signed runtime across compatible environments, subject to qualification on each applicable infrastructure profile.

## A Lifecycle Designed to Evolve

The target distribution combines the OKLab engine, pinned dependencies and Go CLI into a verified signed runtime delivered through the Universal Installer. Source-based Make workflows remain useful for development and qualification.

The target capability model includes management and workload installation, multi-cluster operation, protected operation, verified idempotency, supported interruption and re-entry, independent cluster teardown and host reuse. Scaling, HA, protected in-place upgrades and controlled release transitions require their respective qualification evidence.

Qualification is based on native regression tests, verified signed artifacts and end-to-end execution on real infrastructure. Each acceptance run uses one immutable release digest and a verified clean baseline. Multi-cluster acceptance demonstrates isolation, protection, repeatability and a clean final state within its tested scope. Dedicated qualification covers HA, upgrades and release transitions; portability must be demonstrated across infrastructure types.

## One Engine. Multiple Interfaces.

The OK CLI is the operator-facing interface in the target consolidated architecture. The long-term interface strategy extends the same lifecycle contracts to OpenKubes Console, Kubernautic and authorized AI agents. These are future integration targets, not claims of currently implemented lifecycle access.

## Built for Platform Teams

<div class="ok-features-grid">
<article class="ok-feature-card"><h3>Platform engineers</h3><p>A consistent lifecycle model across compatible infrastructure, with less provider-specific lifecycle complexity.</p></article>
<article class="ok-feature-card"><h3>Operators &amp; SREs</h3><p>Explicit execution plans, verified state, controlled operations and traceable evidence.</p></article>
<article class="ok-feature-card"><h3>Infrastructure providers</h3><p>Clear separation between infrastructure provisioning and Kubernetes lifecycle management.</p></article>
<article class="ok-feature-card"><h3>Enterprises</h3><p>Infrastructure ownership and portability, with explicit security boundaries and traceable operational decisions.</p></article>
</div>

## Open Source. Open Architecture. Open Infrastructure.

**Own the contracts, not the components.**

**Less Code. Same Security. Better Product.**

[Explore the architecture](../../architecture/index.md) · [Read the BYOH Advanced Guide](../../docs/byoh/advanced-guide/index.md) · [Explore OKLab on GitHub](https://github.com/openkubes/ok-lab) · [Join the Community](../../community/index.md)

**KISS. WE DO.**
