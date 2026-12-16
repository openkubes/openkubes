---
title: "Autonomy Is Earned, Not Promised."
author: "Arash Kaffamanesh"
date: 2026-12-16   # set the publication date before go-live
lang: en
slug: autonomy-is-earned-not-promised
translationKey: autonomy-earned-not-promised
description: "Why autonomy in infrastructure operations has to be earned – and the foundations OpenKubes and Kubernautic have already built for it."
image: ./kubernautic-autonomy-model-en.svg
draft: true
---

The next big vision in our industry is infrastructure that runs itself with the help of AI. I share that vision. But I am convinced that autonomy cannot be a promise. It has to be earned, through traceable decisions, controlled execution and verifiable results.

With OpenKubes, we have built the essential technological foundations for this. With Kubernautic, we are bringing them together in an enterprise platform that works with your Kubernetes: with OpenKubes as well as with managed Kubernetes or your existing clusters.

## Self-Healing: A Promise with Fine Print

Kubernetes restores a declared state. If a container crashes, the kubelet restarts it according to its restart policy. If a node fails, workloads can be rescheduled onto other nodes, as long as capacity, storage bindings and scheduling rules allow it. That is valuable, but it does not heal the underlying cause.

Kubernetes does not ask *why* something goes wrong. A container in CrashLoopBackOff is restarted again and again, with growing pauses. A faulty configuration is reliably restored, over and over. And even serious failures can go unnoticed: the system reports "healthy" while users have long noticed that something is wrong.

Every operations team knows this gap. It gets closed at three in the morning by people, with experience, logs and a great deal of context. We want to close it.

## Autonomy Is a Matter of Trust

Building an AI agent that restarts pods or rolls back a deployment is comparatively quick today. The real question is a different one: would you let it act in your production environment at night?

The answer does not depend only on how smart the model is. It depends on whether you can trace what it did, why, with what authority and with what result. A black box that decides on its own and expands its own permissions is not an option for organizations responsible for critical systems.

Trust is not a property of a model. Trust comes from proof.

## Evidence Proves: Our Architectural Principle

OpenKubes and Kubernautic follow a shared principle: **AI Thinks. Infrastructure Executes. Evidence Proves.**

- **AI Thinks:** The AI analyzes, forms hypotheses and proposes actions.
- **Infrastructure Executes:** Execution is controlled, through defined, versioned and approved runbooks. The AI does not improvise commands in your production environment.
- **Evidence Proves:** Statements and results are checked against the available evidence. Missing or contradictory evidence is made visible.

Behind this is a simple separation: thinking, authorizing, executing and verifying are separate responsibilities, with separate identities. That is exactly the difference between an AI agent with infrastructure access and an architecture for trustworthy autonomous operations.

## The Kubernautic Autonomy Model

For us, autonomy is not a property of a platform but a qualified capability: for a specific action in a specific context. A pod restart in a development environment is something different from the same intervention in a stateful production application.

[![Kubernautic Autonomy Model: five levels from L0 Observe to L4 Tune parameters, qualified per failure class, action and execution context](./kubernautic-autonomy-model-en.svg)](./kubernautic-autonomy-model-en.svg)

The five levels are not a roadmap but a lasting model. Every action moves through it individually, and different tasks within the same infrastructure sit at different levels at the same time.

An action moves up a level only with proof: demonstrated diagnosis and recommendation quality on an independent set of cases, a defined blast radius, controlled tests including failure scenarios, verification of service objectives after execution, a safe rollback and an auditable approval of the exact rule version. An approval never automatically expands Kubernetes RBAC permissions. If a verification fails, the execution authority is suspended until the cause is understood and the rule has been requalified.

From L3 onward, the human works **on the loop** rather than in the loop: they set policies, scopes, budgets and limits, oversee and can intervene at any time. At L4, the system may adjust qualified parameters within those limits. It never expands the limits themselves.

## What We Have Already Built

For us, this is not theory. In OpenKubes engineering, we have implemented the mechanisms of this model and demonstrated them in bounded scenarios. Selected implementations and evidence are publicly available:

**OK AI – the AI that checks before it recommends.** OK AI traces technical statements deterministically back to evidence, handles contradictory evidence and can deliberately decide to recommend no action at all. It started as a functional integration in the OK Console, available through "Ask OKAI", so far within a synthetic scope. ([Synthetic Ask OKAI demo](https://github.com/openkubes/ok-console/blob/4ef57a4d23075ee5ade5ebe863129a674aef6e35/docs/development/OKAI-QUICKSTART.md#set-up-the-public-mock)) We have since extracted the reasoning core into a standalone package and examined it with synthetic test series and benchmarks; its re-integration will be qualified separately.

**Human in the loop – a human approves every action.** In a Kubernetes lab, a deployment drifts from its desired state. The AI diagnoses the problem and proposes a repair, a deterministic policy checks the proposal, and a human approves exactly that one proposal. Execution runs under its own, narrowly scoped identity, and verification afterwards is read-only. ([Tutorial](https://github.com/openkubes/ok-console/blob/main/demos/wjax-2026/TUTORIAL.md))

**Human on the loop – the Operational Authority Control Plane.** Here the human decides in advance, no longer for every single action. Our Go-based research prototype grants narrowly scoped, pre-approved authority (standing mandates) and checks every action against deterministic policies. Reading, writing and witnessing run under separate identities. Every authorization is recorded like an entry in a ledger, and an independent third identity witnesses and signs what actually happened. Unclear outcomes are reconciled rather than simply assumed to be successful. We have tested this in controlled Kubernetes tests and recovery scenarios. ([Control Plane](https://github.com/openkubes/openkubes/blob/4dda5d1721bfe8af3be64c72b45b162e38ff5fcc/research/ok-control-plane/README.md))

With this, we have implemented the technical mechanisms of levels L1 to L3 and demonstrated them in bounded scenarios. What comes next is their qualification according to our own model: an independent set of cases, negative tests, approval of the exact rule version, for specific customer environments.

**We are not just starting to build the foundations for autonomy. We have built them, and we are bringing them together in Kubernautic.**

## Learning from Failure: Where Knowledge Gets Lost Today

Anyone who wants to learn from incidents runs into an uncomfortable problem: many incidents are barely documented. During a P1 incident, the phone rings, everyone works on the problem, and documentation falls by the wayside. If a ticket is written afterwards, it may say little more than "Restarted the pod, it's running again." What really happened, which hypotheses were ruled out and what actually helped stays in people's heads and in chat threads.

A system that learns only from tickets like these learns little. Our approach is therefore to connect documentation directly to the observation of the infrastructure. When a disruption is detected, Kubernautic is designed to secure the available evidence, capture relevant changes in the cluster and turn them into a draft incident record. The team reviews and corrects it instead of starting from scratch.

We know the principle behind this from our [OpenKubes Knowledge Graph](https://openkubes.org/knowledge-graph/): memory lives in Git, knowledge emerges from relationships. Today, it shows how our architecture came about and why. In the future, the same principle is meant to connect incidents, causes, actions and outcomes as well, in a learning loop:

1. **Capture:** secure the available evidence, record changes
2. **Draft:** create an incident draft with findings and hypotheses about the cause
3. **Confirm:** people review and confirm the cause and the action, or record that the cause remains unknown
4. **Connect:** add validated cases to the operational knowledge model
5. **Propose:** derive versioned rules and runbooks for recurring patterns
6. **Shadow:** evaluate rules in shadow mode, without intervening
7. **Approve:** authorize the exact rule version for a defined context
8. **Verify:** check the results and feed them back as new evidence

**Knowledge can grow without operational authority growing automatically.** For us, learning does not mean that a model changes itself, uncontrolled, in production. Learning means building validated operational knowledge and deriving verifiable rules from it, each of which is qualified individually.

## Shadow Mode: Trust Before Execution

In shadow mode, a rule observes real situations and records what it would have recommended, without being allowed to intervene. This makes it possible to prove two things before anything happens: whether it recognizes situations and their causes correctly, and whether its recommendations would be permissible and sensible. Whether an action actually works is shown only by controlled tests and approved executions.

A single hit rate is not enough for this. The assessment also includes false alarms, missed cases and situations in which the system must deliberately not act. The recommendation itself is based only on what was known at the time of the decision; later knowledge serves solely to assess it independently. And the cases a rule was developed on do not also count as its proof.

The foundation for this is in place: OK AI can already check statements against evidence and decide, with reasons, to recommend nothing.

## OpenKubes and Kubernautic

OpenKubes is the open foundation: architecture contracts, lifecycle components and the mechanisms described above. Kubernautic turns them into an integrated enterprise experience for platform engineering, SRE and intelligent infrastructure operations, regardless of which Kubernetes you run.

Our target architecture provides for dedicated customer installations, with separate trust and authorization domains, separate evidence storage and explicitly governed data flows. We are starting with Kubernautic Managed Dedicated; Customer-hosted will follow for customers with particular requirements for control and digital sovereignty.

Through Early Access, we are making the first capabilities available. The starting point is controlled, read-only observation of real Kubernetes infrastructure. Further capabilities will be added as soon as they are qualified.

## Autonomy with Proof

Our goal is not maximum autonomy. Our goal is demonstrably responsible autonomy.

Every operational action is meant to leave a verifiable audit trail: initial state, evidence, hypothesis, authorization, rule version, execution and result. Success does not just mean "resolved" but safely resolved: within approved limits, with a verified result and without any detected impermissible side effects.

I believe in infrastructure that learns from validated experience, handles recurring problems increasingly on its own and respects its own limits while doing so. New, unknown failures will always need human judgment. But every confirmed case takes us a step further.

It is not the AI that earns trust. Every specific action earns its own authority to execute.

**AI Thinks. Infrastructure Executes. Evidence Proves.**

---

We invite customers, partners and the open source community to take this path with us.

- **Discover OpenKubes:** [openkubes.org](https://openkubes.org)
- **Discover Kubernautic:** [kubernautic.com](https://kubernautic.com)
- **Apply for Early Access:** [kubernautic.com/early-access](https://kubernautic.com/early-access/)

*AI for Infrastructure. Infrastructure for AI.*
