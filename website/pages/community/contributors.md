# Contributor roles and getting started

**OKCQ enrollment is closed.** Questions, testing, bug reports and pull requests are welcome now. Choose a role that fits your interests. You can start with any contributor path.

## Choose a path

| Role | What you do | Formal requirements |
|---|---|---|
| Learner | Explore, ask questions and share what you find | None |
| Test Contributor | Reproduce a test and explain the result | Trainer completion and Standard Local (OKCQ-L) |
| Documentation Contributor | Check a guide against product behavior | Trainer completion and Standard Local (OKCQ-L) |
| Engineering Contributor | Work on scoped changes and follow engineering and repository rules | Trainer completion and Standard BYOH (OKCQ-B), plus at least CKAD, preferably CKA, or an explicitly approved, documented Founder exception |
| Maintainer | Steward a defined area | Demonstrated competence, relevant experience, appropriate qualification and explicit human appointment for a defined scope |

Local is designed for an isolated cluster created on your computer through the Console installer. Matching Local results may support both testing and documentation, with a separate assessment and decision for each. BYOH uses your own dedicated management, control-plane and worker hosts plus an operator computer. Advanced HA (OKCQ-HA) is an optional additional exercise.

## From learning to recognition

1. Explore [OpenKubes](index.md) and its projects.
2. Start the [Operator Trainer](https://trainer.openkubes.org/).
3. Join the conversation in [GitHub issues](https://github.com/openkubes/openkubes/issues).
4. [Test a change](testing.md), report a problem or submit a pull request.
5. If you want recognition, choose a role.
6. Once enrollment opens, complete the required learning and approved practical exercise. Create a fresh isolated cluster, install Console and verify both.
7. Submit only sanitized results through the approved private route when available.
8. Explain your decisions and demonstrate a fresh check to an independent, authorized human reviewer.
9. If accepted, receive a private record for that role. Public acknowledgment requires your separate consent.

OKCQ is free community recognition, separate from professional certification. Infrastructure and external exams may cost money. Recognition lasts 24 months and grants no repository permissions, merge or release authority, or infrastructure access. Maintainers are appointed separately.

[Frequently asked questions](faq.md) · [Community](index.md)

## Project work

Read the [architecture decisions](https://github.com/openkubes/openkubes/tree/main/architecture/decisions) and [engineering method](https://github.com/openkubes/openkubes/blob/main/docs/platform-engineering-method.md). Ground new abstractions in real use cases. Work on a branch, open a pull request and run the required checks. Review counterarguments and consistency across decisions. AI cannot replace CI or human approval. Merge, publication and live access each require separate authority. Keep credentials and sensitive provider values private.

| Repository | Scope |
| --- | --- |
| [openkubes](https://github.com/openkubes/openkubes) | Framework, architecture, ADRs and knowledge graph |
| [ok-cluster](https://github.com/openkubes/ok-cluster) | Cluster lifecycle and CLI |
| [ok-baremetal-byoh](https://github.com/openkubes/ok-baremetal-byoh) | Native BYOH infrastructure provider |
| [ok-storage](https://github.com/openkubes/ok-storage) | Storage contracts and implementation profiles |
| [ok-observability](https://github.com/openkubes/ok-observability) | Per-cluster observability capability |
| [ok-local](https://github.com/openkubes/ok-local) | Alternative local development environment |
| [ok-linux](https://github.com/openkubes/ok-linux) | Base OS and edge profiles |
| [ok-console](https://github.com/openkubes/ok-console) | Platform Console |
