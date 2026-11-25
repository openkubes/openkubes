# OK-236 execution record

Date: 2026-11-25. This is a disposable local lab, not an OpenKubes platform
feature. No write path may be implemented before Checkpoint 1 approval.

## Phase 0 — preflight

| Property | Result | Observation / remaining step |
|---|---|---|
| Worktree branch and base | PASS | Explicit Git metadata inspection: `feat/ok-236-kagent-hitl-hotl-poc`, HEAD `5333d8c`. |
| Normal Git discovery | FAIL | The supplied `.git` file contains a stale absolute path. Read-only inspection works with explicit `--git-dir` and `--work-tree`. No metadata pointer was rewritten. |
| Required tools | PASS | Docker 29.5.3 client/server; kind 0.33.0; kubectl 1.34.1; Helm 4.3.0; Git 2.50.1; Make 3.81; jq 1.7.1; yamllint 1.38.0; curl 8.7.1. |
| Docker and Ollama inside sandbox | FAIL | Sandbox access cannot reach the host services; elevated commands can. |
| Host-side Ollama | PASS | `/api/version` returned 0.40.0 outside the sandbox. |
| Exact configured model | PASS | Initially absent; explicit `make model-pull` installed `gpt-oss:20b`, digest `f38aa0c53da5f8c49d08c43a99df24ff53167fe68e24664a7777288e7656fdfe`. |
| Model function calling / pod connectivity | NOT PROVEN | Requires a real invocation from the new kind cluster. |

No missing program was installed. Daniel selected the local model and authorized
using/configuring local Ollama. No automatic model/provider fallback is allowed.

The required source reading was completed: main-checkout `CLAUDE.md`,
`CONTRIBUTING.md`, the OK-129 reference/runbook/evidence protocol and access assets,
the private installer/config/guard (read-only), and the W-JAX digest pattern.
W-JAX is explicitly not evidence for real authorization. Jira was read only:
[OK-236](https://kubernauts.atlassian.net/browse/OK-236), including its one comment,
and [OK-129](https://kubernauts.atlassian.net/browse/OK-129), including all 15
comments. Arash's 2026-11-23 standing-mandate requirement governs this lab.

Historical PRs checked read-only: [openkubes#145](https://github.com/openkubes/openkubes/pull/145)
is open/unmerged at `6a0a56a4140dab3d55ade4a926c09412781e1407`;
[ok-cluster#37](https://github.com/openkubes/ok-cluster/pull/37) is open/unmerged
at `8f2895d5681597ffbc67f3a813f7345a011ab506`. Their state does not grant any
permission to reuse the old broad write profile.

## Pending phases and checkpoints

Phases 1–9 are pending. Checkpoint 1 and Checkpoint 2 require Daniel's explicit
approval. The local model remains configurable; a multi-model quality/latency
evaluation is follow-up work, with the same grounded diagnosis cases and without
automatic changes to permissions or providers.
