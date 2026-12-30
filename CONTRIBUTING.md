# Contributing to OpenKubes

You can ask a question, report a bug, test a release, improve a guide or submit a pull request today. No certification, Trainer completion, Slack membership or formal Contributor status is required.

Start with the [Community](https://openkubes.org/community/) or learn the concepts in the [OpenKubes Operator Trainer](https://trainer.openkubes.org/). [Contributor roles and optional qualification](website/pages/community/contributors.md) explain how recognition works. Enrollment is closed.

## Find the right place

| Topic | Repository |
|---|---|
| Framework, architecture or website | [openkubes](https://github.com/openkubes/openkubes) |
| Trainer lessons and exercises | [ok-academy](https://github.com/openkubes/ok-academy) |
| OK CLI and BYOH installation | [ok-cluster](https://github.com/openkubes/ok-cluster) |
| Console and Helm chart | [ok-console](https://github.com/openkubes/ok-console) |

Browse the [organization](https://github.com/openkubes) for other components. Search existing issues and pull requests in the owning repository. For a substantial change, describe one goal, what’s out of scope and how you’ll know it works. Discuss the approach before investing time. Small corrections can start with a focused PR.

## Ask a question or report a bug

Tell us the component, release, environment type and first step that differed from what you expected. Include the shortest safe steps, expected behavior, observed behavior and whether you could repeat it. For a versioned test, include the ID, revision and [community testing result](website/pages/community/testing.md). Comment on an existing report when possible.

Never post credentials, tokens, kubeconfigs, private host details, complete logs or private qualification records. Check screenshots and command output before sharing. For a suspected vulnerability, stop and use the owning project’s verified private disclosure route. If you cannot confirm a route, request private reporting instructions without sharing the issue details. Do not post a public reproduction.

## Prepare a change

1. Read the target repository’s README, contributor instructions and relevant architecture decisions. Check which tests apply.
2. Fork the repository, clone your fork and create a short-lived branch from the current upstream default branch. For example, use `docs/clarify-first-step`. Keep unrelated edits separate.
3. For docs, edit the original source. See [How to update the docs](https://openkubes.org/community/how-to-update-docs/). Check both languages, links and the rendered preview. Generated output is not an editing surface.
4. For engineering, describe risks and compatibility. Use the repository’s supported build and test workflow. Include a targeted regression check where practical. Explain recovery for operational changes. Never test against shared systems without explicit authority.
5. For installation questions use the exact release you tested. Examples include the [BYOH v1.2.4 release and packaged guide](https://github.com/openkubes/ok-cluster/releases/tag/v1.2.4) and [Console v1.2.7 chart guide](https://github.com/openkubes/ok-console/blob/console-v1.2.7/deploy/helm/openkubes-console/README.md). These are separate references. Check the owning release notes for scope and limitations.

## Submit and review

Push your branch to your fork and open a PR against the owning repository. Link the issue if there is one. Explain the change, limitations, commands or manual checks, results and any checks you skipped. Mark unfinished work as a draft. Keep sensitive evidence out of the PR.

An independent reviewer checks the actual changes and evidence. Respond to feedback, explain disagreements and rerun affected checks after edits. Review and required CI must cover the final revision. A green build alone cannot authorize a merge. An authorized human decides whether to merge. Publishing, deploying and releasing require separate authority.

AI-assisted review can help on complex changes. You remain responsible for your submission. No specific AI tool or multi-agent workflow is required.
