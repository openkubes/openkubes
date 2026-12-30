# OpenKubes Research

**Open questions. Explicit assumptions. Independently verifiable evidence.**

Research is where OpenKubes investigates security architecture, Kubernetes lifecycle behavior, and experimental approaches **before** they become accepted architecture decisions or production capabilities.

Research findings do not automatically change an ADR, approve an implementation, or certify a deployment.

## Research areas

[![Policy-Bounded Autonomy research architecture diagram: human governance, independent authorization, Kubernetes reconciliation and evidence.](security/policy-bounded-autonomy.svg)](security/hitl-hotl-policy-bounded-autonomy.md)

*Research Paper 001 — a reviewed architecture hypothesis, not deployed HOTL functionality. [Read the paper overview](security/hitl-hotl-policy-bounded-autonomy.md).*

### [Security & Trust](security/index.md)

Human oversight, operational authority, least privilege, revocation, recovery, and policy-bounded autonomy.

### [Experiments & Evidence](experiments/index.md)

Reproducible validation, negative tests, and clearly scoped evidence. Experiments only support claims about their tested versions, profiles, and conditions.

## How to read research status

| Status | Meaning |
| --- | --- |
| Research Draft | Investigation and proposed design; no independent validation implied |
| Reviewed Research | Independent feedback has been recorded; open findings remain visible |
| Experimental Validation | Specific mechanisms are being tested; individual results must state PASS, FAIL, or NOT PROVEN |
| Architecture Decision | Normative decisions live separately in the [ADR repository](https://github.com/openkubes/openkubes/tree/main/architecture/decisions), with their own acceptance status |

These labels describe **documents and evidence**, not a progression toward autonomous infrastructure control.

For established principles, see [Security First](/architecture/security-first/). For implementation stories and announcements, see the [Blog](/blog/).

## Open research and engineering opportunities

Historical work areas include constrained edge profiles (OS, GitOps, images, storage and autonomy under partition), CLI design, requirements inventory and cluster deregistration. These are not assertions that the original spikes are still open; check the [current issues](https://github.com/openkubes/openkubes/issues) and research areas above before starting work.

[Community](../community/index.md)
