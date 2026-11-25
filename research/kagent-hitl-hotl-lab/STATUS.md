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

## Phase 1 — read-only installation

| Property | Result | Observation / remaining step |
|---|---|---|
| `make up` | PASS | Owned kind cluster, Kubernetes 1.34.0; official kagent and CRD charts 0.9.12, archive digest checks; repeat reconciliation completed with exit 0. |
| Core readiness | PASS | Controller, UI, tools, PostgreSQL rolled out; kmcp was also observed Ready. Controller reports version 0.9.12 / source `b459905`. |
| Pod to local model connectivity | PASS | Restricted, tokenless probe completed successfully inside kind. |
| Actual tool identity and rights | PASS | Deployment uses `kagent/kagent-tools`. `auth can-i` confirmed selected reads in `kagent-lab`; writes, Secret/ServiceAccount/RBAC reads, sample foreign-namespace reads and cluster-resource access were denied. Inspector runtime identity has no workload reads. |
| Lifecycle guard tests | PASS | Eight isolated cases: wrong context/server/UID/container/label, missing/malformed owner record, valid cleanup. Deliberately disabling the cleanup guard caused the suite to fail; the restored suite passed. These are mock tests, not a live teardown. |
| `make lint` | PASS | Bash syntax and versioned YAML. |
| Live UI agent / function calling | NOT PROVEN | Phase 2. |
| Live teardown | PASS | `make clean` completed on Daniel's shutdown request after Checkpoint 1; see the shutdown record below. |
| Reinstall after teardown | NOT PROVEN | Not run; Daniel requested a pause. |

The first install's controller restarted while PostgreSQL initialized. All core
pods later became Ready. The first process also ended with a shell error because
the lifecycle script was edited while it was still running. The script was
corrected and the complete idempotent `make up` run repeated successfully; no
active lifecycle script will be edited again. Both outputs are retained outside
Git in the private evidence directory.

## Phase 2 — fixtures and read-only agent

| Property | Result | Observation / remaining step |
|---|---|---|
| Scripted fixtures | PASS | Healthy HTTP control Ready; `crashloop` observed in CrashLoopBackOff; `imagepull` observed in ImagePullBackOff/ErrImagePull; two Services and real `lab-ingress` exist in `kagent-lab`. |
| Inspector runtime | PASS | Ready and Accepted; explicit Go runtime, explicit `lab-inspector` ServiceAccount. Default API token mounting is disabled. The controller nevertheless injects an internal token with audience `kagent`; the verifier rejects other token audiences. |
| Native UI first | PASS | Opened the native UI, selected `kagent/lab-inspector`, submitted an image-pull diagnosis, observed two real `k8s_get_resources` calls and the correct missing-image explanation. Screenshot retained as private `phase2-ui.jpg`. |
| A2A endpoint | PASS | Real JSON-RPC `message/send` with a unique `messageId` completed at controller port 8083, `/api/a2a/kagent/lab-inspector`. Final run used `k8s_describe_resource` and `k8s_get_resources`, both in the test namespace. |
| Model answer calibration | FAIL | The first A2A answer correctly identified the failure but also excluded other possible configuration causes without sufficient evidence. It also first tried an incorrect Pod name before listing Pods. Do not describe these small samples as a reliability guarantee. |
| `make verify` / final `make up` | PASS | Actual model/provider/context configuration checked; core and fixture readiness, 162 API permission queries and token audience checks passed. Final `make up` includes fixtures and the inspector. |
| Network isolation / full security boundary | NOT PROVEN | No write path or mandate exists. CNI enforcement, controller API access from an agent and later executor boundaries must be checked before write tools are installed. |
| HITL UI approval / rejection reason / `ask_user` in 0.9.12 | NOT PROVEN | Downloaded chart schema confirms `requireApproval`; live behavior remains for the later drills. |
| Ingress traffic delivery | NOT PROVEN | No Ingress controller is installed. The planned drill changes and verifies real Ingress API state. |

The first A2A task completed, but its helper initially failed when an exit trap
referenced a function-local PID after return. The helper was corrected, no
orphaned controller port-forward was found, and the repeated command completed
with exit 0. The retained native UI port-forward is deliberate.

The initial client-side diff exposed kagent-owned metadata on the existing
inspector ServiceAccount. Reconciliation and diff now consistently use
server-side apply with `ok236-lab`, without forcing conflicts. Runtime evidence
remains outside Git; only these sanitized findings are committed.

The final `make diff` using server-side apply completed with exit 0: **PASS**.
Implementation commits before the design: Phase 0 `bc9fdad`, Phase 1 `401776e`,
Phase 2 `e529879`, on the supplied base `5333d8c`.

## Phase 3 — Checkpoint 1

[AUTHORIZATION-DESIGN.md](AUTHORIZATION-DESIGN.md) contains the proposed schema,
storage, independent executor and read-back, native UI/CLI decision flow, rights
requests and an admission-based alternative. **Awaiting Daniel's approval.** No
write executor, write Role, mandate, approval store or scheduler was implemented.
Arash's agreement on the two concrete actions and the pre-write security checks
remain outstanding; design approval alone does not claim them completed.

## Pending phases and checkpoints

Phases 4–9 are pending. Checkpoint 1 and Checkpoint 2 require Daniel's explicit
approval. The local model remains configurable; a multi-model quality/latency
evaluation is follow-up work, with the same grounded diagnosis cases and without
automatic changes to permissions or providers.

## Shutdown requested by Daniel — 2026-11-25

Daniel accepted the current result provisionally and requested that the lab be
shut down, with further work deferred. No Phase 4 work was started.

- **PASS:** final read-only diagnostic snapshot captured; `make clean` completed
  with exit 0 after checking the dedicated context, container identity and cluster
  UID. The named kind cluster and all containers bearing its kind label were absent.
- **PASS:** dedicated kubeconfig and ownership record removed. The UI port-forward
  terminated when its Pod disappeared; process inspection found no remaining lab
  port-forward, and connecting to localhost:8086 failed as expected.
- **PASS:** raw evidence copied and compared to a persistent private directory
  outside every Git repository. Its location remains in `.runtime/evidence-dir`.
  Source files, commits, `.env`, downloaded model and ignored chart cache remain.
- Docker and Ollama were left running as shared host services. No other cluster
  or default kubeconfig was changed. Nothing was pushed or edited in Jira.

Resume before Phase 4. Recreate the disposable environment with `make up`, then
`make dashboard` when UI inspection is needed. Reinstall after this teardown is
still **NOT PROVEN**; Checkpoint 2 and the pre-write prerequisites in the design
remain applicable. This early shutdown is not completion of Phases 4–9.
