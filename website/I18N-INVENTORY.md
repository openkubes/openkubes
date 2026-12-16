# WP01 public route and diagram inventory

This inventory is from the strict GitHub Pages candidate built at `68c701dc0ae746141f345e61a09927c1655e8e24`, the published baseline used for WP01. It enumerates 125 HTML output files using the directory URL for each `index.html`. The corresponding explicit `index.html` address resolves to the same file. [Baseline Pages candidate](https://github.com/openkubes/openkubes/actions/runs/49696651878/artifacts/16951883608)

## Sitemap routes · 84

There are 83 routes in the English root namespace, including the two bilingual legal pages, and one pre-existing German article. The four localized WP01 pages use German routes under `/de/`. The pre-existing German route stays reachable as a compatibility redirect.

```text
/
/agentic-operations-reference-architecture/
/ai/
/ai/agentic-operations-hands-on/
/ai/agentic-operations/
/ai/ai-glossary-newbies/
/ai/ai-roadmap/
/ai/chat-preview/
/ai/kagent-platform-diagnostics/
/ai/open-webui/
/ai/openclaw/
/architecture/
/architecture/autonomous-software-engineering/
/architecture/capi/
/architecture/capi/blueprint/
/architecture/capi/decisions/
/architecture/capi/decisions/ADR-CAPI-001-management-topologies/
/architecture/capi/decisions/ADR-CAPI-002-git-source-of-truth/
/architecture/capi/decisions/ADR-CAPI-003-ownership-fencing/
/architecture/capi/decisions/ADR-CAPI-004-disposable-bootstrap/
/architecture/capi/decisions/ADR-CAPI-005-git-velero-recovery/
/architecture/capi/decisions/ADR-CAPI-006-blue-green-handover/
/architecture/capi/decisions/ADR-CAPI-007-disaster-recovery/
/architecture/security-first/
/architecture/series/
/architecture/series/context-grounds/
/architecture/series/sovereign-kubernetes-stack/
/blog/
/blog/autonomie-wird-nicht-versprochen-sondern-verdient/
/blog/autonomy-is-earned-not-promised/
/bring-your-own-host-keep-your-own-host/
/community/
/community/how-to-update-docs/
/console/
/developer-workspace-blog-post/
/developer-workspace/
/developer-workspace/architecture/
/developer-workspace/coding-agents/
/developer-workspace/status/
/developer-workspace/tutorial/
/docs/byoh/advanced-guide/
/docs/byoh/advanced-guide/01-introduction/
/docs/byoh/advanced-guide/02-architecture/
/docs/byoh/advanced-guide/03-infrastructure-requirements/
/docs/byoh/advanced-guide/04-management-cluster/
/docs/byoh/advanced-guide/05-host-registration/
/docs/byoh/advanced-guide/06-cluster-provisioning/
/docs/byoh/advanced-guide/07-networking/
/docs/byoh/advanced-guide/08-cluster-operations/
/docs/byoh/advanced-guide/09-in-place-upgrade/
/docs/byoh/advanced-guide/10-safety-recovery/
/docs/byoh/advanced-guide/11-cluster-lifecycle/
/docs/byoh/advanced-guide/12-validation-limitations/
/features/
/getting-started/
/if-we-built-kubernetes-today/
/infrastructure/lifecycle-engine/
/knowledge-graph/
/kubeception-v2/
/learn-from-beam-build-on-openkubes/
/legal/imprint/
/legal/privacy/
/nvidia-confidential-containers-agent-authority/
/observability/
/observability/contract/
/observability/installation/
/observability/stack/
/open-universe/
/open-universe/family/
/openkubes-ai-immortal-mind-manifesto/
/openkubes-blog-post/
/openkubes-byoh-controller/
/openkubes-self-healing-blog-post/
/openshell-meets-openkubes/
/research/
/research/experiments/
/research/security/
/research/security/hitl-hotl-policy-bounded-autonomy/
/the-contract-is-the-guardrail-blog-post/
/tutorials/
/tutorials/capd-local-dev-environment/
/tutorials/hitl-hotl-agentic-recovery/
/tutorials/ok-cli-v1.0.1-getting-started/
/vault-secret-contract-blog-post/
```

## Additional public HTML · 41

This includes generated compatibility HTML, standalone presentations and tools, the graph viewer, the Docs redirect and the 404 page. Locale switch controls apply to the shared site and generated compatibility headers. The standalone presentation and graph viewer use their own interfaces. Legacy paths remain public, including entries without a corresponding modern sitemap route.

```text
/404.html
/Cheat-Sheet.html
/OpenKubes-Presentation.html
/README.html
/agentic-ai-poc-evidence-protocol.html
/agentic-ai-poc-guideline.html
/agentic-operations-reference-architecture.html
/ai/agentic-operations-hands-on.html
/aia-at-the-gate-blog-post.html
/aia-at-the-gate-medium-ready.html
/bring-your-own-host-keep-your-own-host.html
/context-harness-loop-cheatsheet.en.html
/context-harness-loop-cheatsheet.html
/developer-workspace-blog-post.html
/docs/
/getting-started/README.html
/if-we-built-kubernetes-today.html
/ingress-on-kubevirt-workload-clusters.html
/knowledge-graph-template.html
/knowledge-graph/viewer.html
/kubeception-v2.html
/learn-from-beam-build-on-openkubes.html
/nvidia-confidential-containers-agent-authority.html
/ok-14-openclaw-open-webui-evidence-2026-07-29.html
/ok-mgmt-oidc-rollout.html
/ok-shared-onboarding-guideline.html
/ok81-keycloak-deployment.html
/openkubes-ai-immortal-mind-manifesto.html
/openkubes-assets.html
/openkubes-blog-post.html
/openkubes-byoh-controller.html
/openkubes-family.html
/openkubes-self-healing-blog-post.html
/openkubes_knowledge_graph_force_layout.html
/openshell-meets-openkubes.html
/pizza-capability-contracts-explained.html
/platform-engineering-method.html
/problem-statement-platform-diagnostics-contract.html
/the-contract-is-the-guardrail-blog-post.html
/vault-secret-contract-blog-post.html
/vendor/README.html
```

## Diagram assets

The HTML scan resolves each referenced local diagram to a distinct public asset URL. The baseline has 65 linked SVGs, including 61 with SVG text and three W-JAX SVGs that use HTML labels inside the SVG. The generated graph illustration accounts for the remaining SVG. Three additional Developer Workspace assets contain rasterized diagram text. The SVG text counts are structural counts, and names, version identifiers and command fragments inside text elements will often remain as authored.

The baseline separately ships `/openkubes_capi_crossplane_architektur.svg` (38 SVG text elements) as a direct asset without an HTML reference. Branding, gallery screenshots, video and the established autonomy social PNGs use the asset-specific handling in the rollout plan.

| Public asset | Localization surface |
| --- | --- |
| `/agentic-operations-reference-architecture.svg` | 31 SVG text elements |
| `/ai/ai-four-agents-security-architecture.svg` | 41 SVG text elements |
| `/ai/assets/wjax-2026/01-architecture.svg` | HTML labels in SVG |
| `/ai/assets/wjax-2026/02-recovery-flow.svg` | HTML labels in SVG |
| `/ai/assets/wjax-2026/03-evidence-chain.svg` | HTML labels in SVG |
| `/architecture/capi/diagrams/blue-green-handover.svg` | 32 SVG text elements |
| `/architecture/capi/diagrams/bootstrap-pivot.svg` | 22 SVG text elements |
| `/architecture/capi/diagrams/disaster-recovery.svg` | 27 SVG text elements |
| `/architecture/capi/diagrams/management-topologies.svg` | 30 SVG text elements |
| `/architecture/kubernetes-models-simple.svg` | 22 SVG text elements |
| `/architecture/openkubes-ase-architecture.svg` | 35 SVG text elements |
| `/architecture/security-first.svg` | 12 SVG text elements |
| `/architecture/series/context-grounds.svg` | 18 SVG text elements |
| `/architecture/series/sovereign-stack.svg` | 18 SVG text elements |
| `/blog/kubernautic-autonomy-model-de.svg` | Approved EN/DE pair |
| `/blog/kubernautic-autonomy-model-en.svg` | Approved EN/DE pair |
| `/bring-your-own-host-keep-your-own-host-architecture.svg` | 41 SVG text elements |
| `/bring-your-own-host-keep-your-own-host-capi.svg` | 17 SVG text elements |
| `/bring-your-own-host-keep-your-own-host-evidence.svg` | 17 SVG text elements |
| `/bring-your-own-host-keep-your-own-host-execution.svg` | 19 SVG text elements |
| `/bring-your-own-host-keep-your-own-host-guard.svg` | 15 SVG text elements |
| `/bring-your-own-host-keep-your-own-host-lifecycle.svg` | 15 SVG text elements |
| `/bring-your-own-host-keep-your-own-host-replacement.svg` | 17 SVG text elements |
| `/docs/byoh/advanced-guide/images/artifact-provenance.svg` | 12 SVG text elements |
| `/docs/byoh/advanced-guide/images/byoh-architecture-overview.svg` | 27 SVG text elements |
| `/docs/byoh/advanced-guide/images/byoh-host-lifecycle.svg` | 26 SVG text elements |
| `/docs/byoh/advanced-guide/images/byoh-host-registration.svg` | 28 SVG text elements |
| `/docs/byoh/advanced-guide/images/byoh-lifecycle-safety.svg` | 30 SVG text elements |
| `/docs/byoh/advanced-guide/images/byoh-resource-model.svg` | 25 SVG text elements |
| `/docs/byoh/advanced-guide/images/host-reuse.svg` | 9 SVG text elements |
| `/docs/byoh/advanced-guide/images/infrastructure-independence.svg` | 20 SVG text elements |
| `/docs/byoh/advanced-guide/images/infrastructure-readiness.svg` | 20 SVG text elements |
| `/docs/byoh/advanced-guide/images/management-bootstrap.svg` | 12 SVG text elements |
| `/docs/byoh/advanced-guide/images/networking.svg` | 9 SVG text elements |
| `/docs/byoh/advanced-guide/images/recovery.svg` | 9 SVG text elements |
| `/docs/byoh/advanced-guide/images/upgrade.svg` | 9 SVG text elements |
| `/features/platform-capabilities.svg` | German variant in WP01 |
| `/getting-started/learning-journey.svg` | 18 SVG text elements |
| `/infrastructure/lifecycle-engine/01-architecture-overview.svg` | 20 SVG text elements |
| `/infrastructure/lifecycle-engine/02-lifecycle-flow.svg` | 22 SVG text elements |
| `/infrastructure/lifecycle-engine/03-state-identity-isolation.svg` | 26 SVG text elements |
| `/infrastructure/lifecycle-engine/04-infrastructure-independence.svg` | 17 SVG text elements |
| `/knowledge-graph/brain-preview.svg` | Generated graphic |
| `/kubeception-v2-architecture.svg` | 48 SVG text elements |
| `/media/developer-workspace/d1-contract-profile-runtime.png` | Raster diagram |
| `/media/developer-workspace/d2-authority.v2.png` | Raster diagram |
| `/media/developer-workspace/d3-storage-capacity-gate.v2.png` | Raster diagram |
| `/media/human-governance-cmcp-mcp-architecture.svg` | 43 SVG text elements |
| `/nvidia-confidential-containers-agent-authority.svg` | 44 SVG text elements |
| `/open-universe/open-universe-family.svg` | 45 SVG text elements |
| `/open-universe/open-universe-radar.svg` | 57 SVG text elements |
| `/openkubes-byoh-controller-overview.svg` | 13 SVG text elements |
| `/openkubes-family.svg` | 44 SVG text elements |
| `/openkubes_platform_architecture.svg` | 49 SVG text elements |
| `/openshell-kyverno-openkubes-defense-in-depth.svg` | 30 SVG text elements |
| `/openshell-openkubes-agentic-operations.svg` | 15 SVG text elements |
| `/pizza-capability-contracts.svg` | 43 SVG text elements |
| `/research/security/policy-bounded-autonomy.svg` | 51 SVG text elements |
| `/the-contract-is-the-guardrail-loop.svg` | 12 SVG text elements |
| `/tutorials/capd-local-network.svg` | 33 SVG text elements |
| `/tutorials/capd-vs-byoh-infrastructure.svg` | 30 SVG text elements |
| `/tutorials/capi-controller-hierarchy.svg` | 34 SVG text elements |
| `/tutorials/ok-cli-v1.0.1-management-workflow.svg` | 45 SVG text elements |
| `/vault-vso-crossplane.svg` | 19 SVG text elements |
| `/vault-vso-day1.svg` | 10 SVG text elements |
| `/vault-vso-day2.svg` | 14 SVG text elements |
| `/vault-vso-topology.svg` | 28 SVG text elements |
| `/vault-vso-vso-sync.svg` | 10 SVG text elements |
