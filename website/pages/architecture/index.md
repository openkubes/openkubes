# OpenKubes Architecture

**Contracts over components. Evidence over claims.**

OpenKubes is a framework for building Kubernetes platform distributions. The platform defines stable capability boundaries while underlying tools and providers remain replaceable.

## Security First — our foundation

**Security is where OpenKubes architecture begins.** [Read the short Security First introduction](security-first.md) to see how our platform models share the same security principles, even as their implementations differ.

![BYOH, vCluster, VNC and HCP standing on the Security First foundation.](security-first.svg)

## Architecture principles

### Contracts over components

The framework specifies what a capability must provide, independently of how it is implemented. Different infrastructure, cluster-management and platform-service profiles can satisfy the same published contracts.

### Clear authority boundaries

Desired state, transition decisions and runtime reconciliation are separate responsibilities. Tooling and intelligent assistants can propose operations, but authoritative changes require trusted control paths.

### Evidence-based operations

Platform acceptance relies on inspectable evidence and clearly defined outcomes rather than informal success signals.

## OpenKubes Architecture Series

[From Infrastructure to Intelligence](series/index.md) — a curated journey through sovereignty, infrastructure, knowledge, contracts and trustworthy agentic operations. Start with [The Sovereign Kubernetes Stack](series/sovereign-kubernetes-stack.md).

## Autonomous Software Engineering

[Dogfooding: Autonomous Software Engineering](autonomous-software-engineering.md) explores governed engineering agents, independent verification and evidence-driven autonomy as a proposed extension of the Developer Workspace. Experimental validation is planned.

## Cluster lifecycle and CAPI architecture

[OpenKubes Lifecycle Engine](../infrastructure/lifecycle-engine/index.md) — the provider-neutral target architecture for canonical lifecycle coordination, native reconciliation, explicit authority and verified evidence.

The [OpenKubes CAPI Architecture Blueprint](capi/blueprint.md) describes the independent self-managed and centralized management topologies, BYOH shadow management, explicit ownership and fencing, Git-first configuration, planned Blue/Green management handover, and cold disaster recovery.

The [seven standalone CAPI architecture decisions](capi/decisions/index.md) are maintained in the `ok-cluster` repository and imported here from a pinned revision. They are **accepted architecture decisions**, not blanket claims of completed implementation or production-grade E2E validation.

## Further reading

- [Agentic Operations Reference Architecture](/agentic-operations-reference-architecture/)
- [The Contract Is the Guardrail](/the-contract-is-the-guardrail-blog-post/)
- [Vault Secret Contract](/vault-secret-contract-blog-post/)
- [Source architecture decisions](https://github.com/openkubes/openkubes/tree/main/architecture/decisions)
- [BYOH Advanced Guide](../docs/byoh/advanced-guide/index.md)

*This is an introduction; normative architecture decisions remain in the Git repository.*

## From capability to evidence

**Capability → Contract → Implementation Profile → Provider Values → Contract Tests.** A contract captures required behavior independently of its implementation. The observability contract, for example, requires applicable capability guarantees to pass their gate; see [OK Observability](/observability/contract/).

Avoid speculative abstractions: formalize a structure when real consumers require it. Architecture decisions and their reasoning are maintained in the source repositories; the [Living Knowledge Graph](../knowledge-graph/index.md) provide further context.
