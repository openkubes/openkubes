# OpenKubes Contracts Inventory

> Derived projection of the ADR series and README — the ADRs remain the source of truth.
> Per ADR-Platform-022, capability contracts are framework artifacts and live in `openkubes/openkubes`; the `ok-*` repositories are v1 reference implementations.
> Last checked against the ADRs, code and releases: 2026-12-24.

Status describes the contract and its v1 implementation in this project. It is not a production certification for a specific environment.

- ✅ accepted contract with a working v1 implementation; the version is the latest release of the implementing repository
- 🚧 implementation exists, acceptance evidence or gates still open
- 📋 no implementation yet

Chain: **Capability → Contract → Implementation Profile → Provider Values → Contract Tests**

## Core Capability Contracts

| Contract | Defined in | Repo / v1 Reference Implementation | Status |
|---|---|---|---|
| Cluster Lifecycle Contract | ADR-Platform-004, ADR-Platform-008, ADR-Platform-030 | `ok-cluster` | ✅ v1.2.0. Control-plane execution model (ADR-Platform-030) still Proposed |
| Workload Cluster Registration Contract | ADR-Platform-013 | `make register-cluster` in `ok-cluster` (replaceable — the naming contract, not the tooling, is normative) | ✅ |
| OS Capability Contract | ADR-Platform-016 | `ok-linux` (Talos default; Flatcar as a constrained amd64/KubeVirt profile) | ✅ v0.3.0 |
| Persistent Storage Contract | ADR-Platform-009 | `ok-storage` (Longhorn, three storage classes) | ✅ v0.2.0 |
| Ingress Contract | ADR-Platform-010 | Traefik, ingress class `ok-ingress` (`make install-ingress` in `ok-cluster`); Cilium Gateway API deferred to v2 | ✅ |
| Observability Capability Contract | ADR-Platform-018, ADR-Platform-024, ADR-Platform-027 | `ok-observability` (Prometheus, Grafana, OpenSearch) | ✅ v0.14.0. Contract test passed on `ok-shared` and `ok-robotics` |
| GitOps Contract | ADR-Platform-011 | `ok-gitops` (ArgoCD); no public repository yet | 📋 planned (ADR Proposed) |
| Secret Contract | ADR-Platform-011, ADR-Platform-025 | `platform/secrets/vault` — Vault + Vault Secrets Operator as the datacenter profile (the contract, not the product, is the capability) | 🚧 Contract Accepted (ADR-Platform-011 amendment). Vault profile in use, ADR-Platform-025 still Draft: Vault-outage evidence pending |
| Shared Platform Services Contract | ADR-Platform-020 | `ok-shared` cluster: central Keycloak (`platform/identity/keycloak`), Vault, zot registry | 🚧 ADR Accepted. First services running; federated observability not implemented |
| Read-Only Platform Diagnostics Contract | ADR-Platform-021 | `platform/ai/platform-diagnostics` — HTTP + OpenAPI 1.1.0 (normative), MCP as optional adapter; kagent and stub provider profiles; facade release in `ok-ai` | 🚧 Phase 1 (read-only). Contract Accepted 2026-12-23; live use needs separate activation |
| Artifact Registry Capability Contract | ADR-Platform-028 | `platform/registry/zot` (`registry-default` profile); Harbor and Quay as anticipated alternatives | 🚧 zot deployed on `ok-shared`. ADR still Draft pending acceptance evidence |
| Messaging Capability Contract | ADR-Platform-029 | `ok-messaging-hivemq` (MQTT) as v1 profile; Kafka as candidate | 📋 planned (ADR Accepted) |
| DBaaS Capability Contract | ADR-Platform-032 | `platform/database/postgresql` (CloudNativePG) as reference profile | 🚧 ADR Accepted as architecture. PostgreSQL profile implemented and proven on `ok-robotics` |
| Robotics Fleet Orchestration Contract | ADR-Platform-019 | `platform/robotics/open-rmf` (Open-RMF), deployed on `ok-robotics` | 🚧 ADR Accepted. Production acceptance gates open |
| Developer Workspace Contract | ADR-Platform-039 | `platform/workspace/developer-workspace` (Kubernetes Namespace as first profile) | 🚧 Contract Accepted. All nine readiness gates open |
| Console Session Store Contract | ADR-Platform-038 | `ok-console` (PostgreSQL reference profile) | 🚧 ADR Proposed |
| Application Contract | — (no ADR yet) | `ok-apps`; no public repository yet | 📋 planned |

## Published Interface Schemas

Versioned schemas in `contracts/`. All are alpha.

| Contract | Location | Role |
|---|---|---|
| Agent Contract v1alpha1 | `contracts/agents/v1alpha1` | Read-only catalog and deployment evidence for the Console |
| ClusterConnection v0alpha1 | `contracts/cluster-connection/v0alpha1` | Metadata and activation rules for a read-only cluster connection |

## Agentic AI Contracts (ADR-Platform-015, Proposed)

| Contract | Role |
|---|---|
| Agent Interface Contract v1 | Versioned API between frontend (Open WebUI) and a replaceable agent backend. ADR-Platform-015 names OpenClaw as an optional general assistant; ADR-Platform-021 retires it from the target architecture |
| Cluster Inspection Contract | Skill Contract (read-only) — kubectl (read-only), kagent tool, MCP server. Diagnosis goes through the Read-Only Platform Diagnostics Contract, with kagent as first provider |
| Log Query Contract | Skill Contract (read-only) — OpenSearch client, MCP server |
| Knowledge Graph Contract | Skill Contract (read-only) — okgraph query interface |
| Documentation Contract | Skill Contract (read-only) — RAG over ADRs/guides |

## Announced, no ADR yet

- **Workload Cluster Lifecycle Contract** — named as a future ADR in ADR-Platform-013. ADR-Platform-030 (Proposed) covers cluster lifecycle execution, not this contract.
- **Agent Backend Registration Contract** — gap identified in the ADR-Platform-015 multi-cluster addendum.
- **Edge Node Profile Contract** — constrained profile interfaces introduced in ADR-Platform-014 (Draft, spike required).