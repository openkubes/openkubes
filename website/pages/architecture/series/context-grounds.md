# Context Grounds

*From Context Engineering to Trustworthy Agentic Operations*

[OpenKubes Architecture Series](index.md) · Chapter 08 · Architecture perspective

Imagine an AI agent looking at a Kubernetes application. It sees that a Deployment has zero running replicas.

Should it restore two replicas?

Perhaps. But what if an operator deliberately stopped the application for maintenance? What if it belongs to a test environment? What if another system is responsible for managing its desired state?

The agent needs more than a metric. It needs context.

## What is Context Engineering?

Context Engineering is the practice of giving AI the relevant, reliable information it needs to understand a situation. It is not about putting every log, document and metric into a prompt. It is about finding the right information, understanding its meaning and knowing its limitations.

A good prompt asks a question. Good context helps the agent answer it.

In OpenKubes, we distinguish three kinds of context.

| Context | What it tells us | Example |
| --- | --- | --- |
| Technical | What is happening? | Kubernetes reports zero ready replicas. |
| Semantic | What does it mean? | This application serves a critical business process, or is intentionally stopped for maintenance. |
| Governance | What rules apply? | Recovery requires a permitted target, an authorized transition and appropriate evidence. |

Technical facts come from systems such as Kubernetes, observability and Git. AI can help discover relationships between them. People responsible for the system validate important business meanings. Policies and contracts define the boundaries for action.

**Systems provide facts. AI discovers relationships. Humans validate meaning. Contracts enforce boundaries through trusted mechanisms.**

## Knowing is not permission

![Context grounds analysis, while an independent authorization boundary governs execution.](context-grounds.svg)

Suppose the agent discovers that the desired replica count is two and that the application is not under maintenance. It can propose restoring the replicas and cite the evidence supporting its recommendation.

But even a correct recommendation does not authorize a change.

A trusted policy and execution path must still check the target, permissions and current state. If the proposal is authorized, the executor submits the change, Kubernetes reconciles it, and an appropriate verification mechanism checks the result.

If relevant context is missing, stale or contradictory, the agent should report that uncertainty rather than invent a conclusion. If authorization cannot be established, no action should follow.

This is the separation we want to preserve:

**Context is knowledge. Contracts define boundaries. Authorization grants permission.**

## Context as Code

Imagine that the business meaning of an application exists only in the memory of one engineer. When that person leaves, the Kubernetes resources may survive while the knowledge needed to operate them disappears.

Context as Code is our proposed way to preserve important contextual definitions in a declarative, reviewable and versioned form. Think of application ownership, dependencies, criticality or operating requirements, with references to their sources.

The proposed lifecycle is:

**Discover → Propose → Validate → Approve → Consume → Evolve**

A tool or agent can discover a possible dependency. It can propose a definition in Git. Relevant owners validate the meaning and approve it through the appropriate review process. Agents then consume the approved definition, and later changes follow the same discipline.

Live observations remain dynamic: replica counts, metrics and events belong in their authoritative systems, not in a Git file pretending to be current. Approved semantic definitions can live in Git; governance rules must remain under their existing authorized change processes.

Each contextual assertion should have a source, scope, freshness or validity information, and a trust status. An inferred dependency is not automatically a verified one. Context must also respect access boundaries: a read-only interface is not permission to disclose everything it can read.

## Four engineering disciplines

| Discipline | The question |
| --- | --- |
| Prompt Engineering | What do we ask the AI? |
| Context Engineering | What must the AI know and understand? |
| Contract Engineering | What may be requested, and under which boundaries? |
| Evidence Engineering | How do we verify what actually happened? |

Together these disciplines connect intelligence with accountable operations. They are a useful way to explain our direction, not a new normative OpenKubes contract taxonomy.

## We already have a starting point

The [OpenKubes Living Knowledge Graph](/knowledge-graph/) connects architecture decisions, components, capabilities and issue references derived from Git. It lets people explore how the platform evolved.

Its edges are text-derived relationships, not certified runtime dependencies. It is an existing knowledge projection, not yet a complete semantic context service for agents.

Our proposed [Agentic AI ADR](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-015-agentic-ai.md) already identifies read-only Knowledge Graph and Documentation skill contracts. The draft [Platform Diagnostics Contract](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-021-read-only-platform-diagnostics-contract.md) describes evidence references and an HTTP/OpenAPI interface with MCP as an optional adapter.

That is where Context Engineering belongs: behind existing contracts, not in a new execution authority.

[NVIDIA Auto Ontology](https://github.com/NVIDIA/auto-ontology) provides useful inspiration for discovering semantic relationships from metadata and validating definitions before reuse. We are exploring the architectural ideas, not announcing an integration.

For OpenKubes and Kubernautic, the proposed direction is to let authorized context providers supply knowledge and agents consume it for reasoning. MCP can expose such interfaces; potential coordinated multi-agent context mechanisms remain a discovery topic. Neither an adapter nor agent coordination may grant operational permissions.

## From human approval to human oversight

In Human-in-the-Loop (HITL), a person approves a particular proposed operation. In Human-on-the-Loop (HOTL), people can establish narrowly bounded rules in advance and oversee operation within those rules.

Better context may reduce unnecessary approval requests, but only where a separate authorization mechanism actually enforces the pre-approved boundaries. Context alone cannot replace approval.

Our [Experiments & Evidence](/research/experiments/) page documents local recovery experiments and their limitations. General production HOTL and a complete Context-as-Code lifecycle remain future work. The proposed [Execution Model](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-030-control-plane-execution-model.md) does not authorize write-capable AI agents.

## The bigger picture

The [Immortal Platform](/openkubes-self-healing-blog-post/) asks how infrastructure can survive failure. The [Immortal Mind](/openkubes-ai-immortal-mind-manifesto/) asks how knowledge can survive change. Context Engineering connects that knowledge to the decisions agents help us make.

Our goal is not an AI that knows everything or can do everything. It is an architecture in which intelligence can grow without silently expanding authority.

**Context Grounds.** Knowledge gives decisions a foundation.  
**AI Thinks.** Agents analyze and propose.  
**Humans Govern.** People define the rules and limits.  
**OpenKubes Executes.** Trusted mechanisms carry out authorized actions.  
**Evidence Proves.** Scoped verification establishes what happened.

[Explore the Living Knowledge Graph](/knowledge-graph/) · [Return to the Architecture Series](index.md)
