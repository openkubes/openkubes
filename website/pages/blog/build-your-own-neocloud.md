---
title: "Build Your Own Neocloud. Who can replace a GPU host?"
description: "A proposed operating model for provider-owned Kubernetes and AI services, from host identity to upgrade evidence."
author: "Arash Kaffamanesh"
date: 2026-12-30
lang: en
template: bilingual-article.html
translation:
  lang: de
  url: de/blog/build-your-own-neocloud/
social_image: blog/byon-en.png
social_image_alt: "The provider selects OpenKubes or evaluates NVKE. Only approved observations flow from provider infrastructure to the read-only portal."
---
A customer books a particular GPU server for an inference workload. During a Kubernetes upgrade the node stops responding. A replacement could restore the node count and still break the agreement. Does the new host have the right GPU, access to the model weights and permission to process that customer’s data?

This is the kind of decision we want to explore with providers through **Build Your Own Neocloud (BYON)**. We are inviting design partners to help define a sovereign Kubernetes, GPU, or AI service on infrastructure they control. This is our vision for a provider’s service.

*Your Hardware. Your Distribution. Your Portal. Your Cloud.*

![The provider selects OpenKubes or evaluates NVKE. Only approved observations flow from provider infrastructure to the read-only portal.](./byon-en.svg)

## Start with the service contract

OpenKubes is an open-source framework for building Kubernetes distributions. Its reference distribution, OpenKubes Platform (OKP), is a starting point. For a provider, the interesting part is deciding which promises survive a change of infrastructure.

Consider a service tied to a specific host. Before an upgrade, the operator records the host identity, distribution version, storage dependencies, and permitted maintenance window. The customer allows a restart but requires approval for replacement. That distinction changes the failure procedure.

1. **Check the plan.** Match the requested host to inventory. Check whether workloads can move and whether the recovery procedure has been tested. If the service requires uninterrupted inference and there is no spare capacity, stop here.
2. **Keep one lifecycle owner.** The provider approves the plan outside the portal. Only the chosen engine manages the cluster. If the host disappears, pause and escalate the replacement decision.
3. **Verify the service.** Compare host identity and storage bindings with the original record. Run an agreed inference request using test data and record the interruption. A Ready node alone cannot answer whether the customer’s service recovered.

This example describes a proposed acceptance test. A dedicated Kubernetes cluster without GPUs could be a simpler first pilot if it answers the partner’s main question.

## Choose one lifecycle engine per cluster

For existing hosts, the OpenKubes path uses the OK CLI, Cluster API, and Bring Your Own Hosts (BYOH). For a GPU provider, we would also assess [NVIDIA Kubernetes Engine (NVKE)](https://docs.nvidia.com/nvke/documentation/overview/what-is-nvke) as an alternative. [NVKR](https://docs.nvidia.com/nvke/nvkr/overview/what-is-nvkr) builds release artifacts for NVKE.

NVIDIA has made NVKE available in [public preview](https://blogs.nvidia.com/blog/open-source-openshell-infrastructure/) and [advises against production use](https://docs.nvidia.com/nvke/documentation/install-nvke/plan-your-installation). We would evaluate whether NVKE can use the provider’s inventory, enforce its replacement policy, and recover from an interrupted change. BYON has no qualified NVKE integration.

## What the public evidence covers

**Published release.** [OpenKubes BYOH v1.2.4](https://github.com/openkubes/ok-cluster/releases/tag/v1.2.4) packages the CLI, signed installer runtime, and host preparation tools. Its release notes say that continuous API availability was not qualified. They list a repeat of the full lifecycle on the final distribution as a planned post-release acceptance test.

**Lab result.** A separate [five-host upgrade on November 24](https://openkubes.org/bring-your-own-host-keep-your-own-host/) preserved all 20 tracked resource identifiers. That finding applies to the tested configuration. It does not establish that the final v1.2.4 package passed a full lifecycle test.

**Production approval.** Neither publication nor that lab result grants production approval. A provider would need to verify recovery, downtime, and workload behavior on its own infrastructure before making a service commitment.

## What the portal can see

The OpenKubes Console lets operators review cluster readiness and evidence. We’re developing Kubernautic with design partners as a commercial cloud enablement framework. Today we offer scoped engineering, such as assessing a proposed service against the provider’s infrastructure.

The Kubernautic Portal is one component. Its current scope is read-only access for one organization in a customer-hosted environment. Only approved observations may reach the portal. Provisioning credentials stay with the operator. A provider-branded ordering portal is part of the vision.

## Which constraint would you test first?

Bring one service request and the maintenance rule that makes it hard to deliver. [Discuss the architecture with the OpenKubes community](https://openkubes.org/community/) or [talk to us about a design partnership](https://kubernautic.com/contact/#partners).

**Powered by OpenKubes. Enabled by Kubernautic.**
