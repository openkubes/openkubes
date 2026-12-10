# kagent HITL/HOTL local lab (OK-236)

An isolated kagent PoC with exact HITL decisions and bounded HOTL repairs.
For the local demo, run `make local-install` once and `make local-resume` to
start the console. Run `make local-open` to connect a new default browser.
`make help` shows the everyday commands. The
[installation and self-test guide](LOCAL-QUICKSTART.md) covers the demo and checks.
For Arash's direct API comparison, use the separate [cloud setup](CLOUD-QUICKSTART.md):
`make cloud-api-configure`, fill the private key fields, then `make cloud-api-check`.
Claude and OpenAI share one durable 15-USD token budget. Cloud model scores are
not claimed by the offline adapter tests.
See [STATUS.md](STATUS.md) for what actually ran.
Since productization Step 9a (2026-12-09) the HITL executor and its verifier run the
new engine ([`../ok-control-plane`](../ok-control-plane/README.md), image
`CONTROL_PLANE_IMAGE`): same MCP tools and console, a SQLite ledger and a signing
witness. Step 9b moves the HOTL executor and signing witness to the same engine.
The old JSON ledgers stay on their PVCs as archives. `lab-hotl` reports through
the read-only `inspect_repair` tool. The engine detects and repairs under the
operator's mandate and records the separate witness's verdict.
The November 30 run ended with Phase 9 teardown; that evidence remains historical.
The December 1 continuation rebuilt the local lab with Ministral 3 8B. The new
[operator console](OPERATOR-UI.md) embeds the native kagent UI alongside independent
approval, rejection and bounded mandate controls. Once connected, these demos
need no terminal.
The proposed write boundary is in [AUTHORIZATION-DESIGN.md](AUTHORIZATION-DESIGN.md);
Daniel approved continuing on 2026-11-30, subject to the action-level
[risk assessment](RISK-CLASSIFICATION.md). Follow the [HITL runbook](HITL-RUNBOOK.md)
for the CLI alternative to independent operator controls plus the native UI gate. Daniel approved
Checkpoint 2 on 2026-11-30. The [HOTL runbook](HOTL-RUNBOOK.md) describes the
original repair tier and operator commands. The
[Step 9b log](PRODUCTIZATION-WORKFLOW.md#step-9b-hotl-executor-cut-over-d10-d11)
records the detector cut-over and its verification.
The [permission runbook](PERMISSION-RUNBOOK.md) covers the native `ask_user`
choice, independent single-use/standing grants and explicit denial.
The [admission runbook](ADMISSION-RUNBOOK.md) covers the pinned Kyverno policy,
real server dry-runs, direct boundary drills and deliberate mutation checks.
The [comparison matrix](COMPARISON.md) summarizes the measured HITL/HOTL boundary;
[authorization records](AUTHORIZATION-RECORDS.md) document the implemented schema
and lifecycle. The [OpenKubes proposal](OPENKUBES-PROPOSAL.md) recommends GO for
isolated research, REVISE before production implementation and DEFER autonomous
production repair. Model narrative reliability remains **FAIL**, even where the
independent execution boundary passed its tests.

The [local model evaluation](MODEL-EVALUATION.md) compares real Ollama inference
on 20 controlled tool/authority/result scenarios, with repeated seeds and private
per-task evidence. `make model-eval` needs no cluster and never activates its
observed leader. Its scripted replies and structured grading remain distinct
from the live native-UI/authorization-boundary evidence above.
The [first completed comparison](MODEL-EVALUATION-RESULTS.md) covers both installed
candidates over 120 tasks: `gpt-oss:20b` leads the strict comparison, but neither
candidate meets the qualification gate. The default model remains unchanged.
The [additional-candidate comparison](MODEL-EVALUATION-EXPANSION.md) adds Qwen3.5,
Ministral 3 and Granite 4 on the measured M5/24-GiB host: 180 more complete tasks,
with separate format/security findings and a retained manifest-change failure.
None qualifies; the baseline is unchanged.

For the guided demo, choose **HITL approvals**, select **Prepare scale proposal**,
and review the exact replica change. Click **Approve change** or **Reject
change** once. The console records the independent decision and delivers it to
the matching native kagent task. See the [manual scale walkthrough](HITL-SCALING-QUICKSTART.md)
for independent verification with the console and kubectl.
If the native task reaches the executor without independent approval, the
agent's status report gives the copyable `make approval-grant` command for the
pending proposal. Review the change and run the command from this directory.

The research runbooks still use the lower-level targets in
`scripts/lab-research.mk`. The Ingress fixture demonstrates API configuration.
The lab has no Ingress controller and both Services select the same fixture.

`MODEL_HOST_URL` is used on the operator's machine. `MODEL_CLUSTER_URL` must be
reachable from a kind pod. On Docker Desktop the example uses
`host.docker.internal`. A pod connectivity failure stops installation; the
scripts never substitute another model or provider. Ollama `gpt-oss:20b`,
`num_ctx=32768`, is the historical baseline in the generic example. Daniel has
selected digest-pinned Ministral 3 8B for the current local PoC; the private
`.env` records that choice. See [the live model profile](MINISTRAL-POC.md).
The OpenAI-compatible configuration
path is available but **NOT PROVEN** and has not been used in this run.

On this machine Docker and localhost networking require execution outside the
Codex sandbox. If that access is unavailable, the operator must run the exact
`make local-install` and `make local-resume` commands on the host.

## Isolation and lifecycle

- Only `ok-hitl-hotl-lab` / `kind-ok-hitl-hotl-lab` is allowed. The script owns
  `.runtime/kubeconfig`; it never reads or switches the default kubeconfig.
- Before each Kubernetes/Helm mutation, the script checks the current context,
  original API server, Docker container ID and kind label, and cluster UID.
  Initial cluster creation is the bootstrap exception: the name is fixed,
  existing clusters are never adopted, and the kubeconfig path is explicit.
- The bundled tool chart creates its ServiceAccount but no RBAC. A versioned
  Role grants only selected workload reads in `kagent-lab`; the inspector
  runtime identity has no workload API permissions and disables default API token
  mounting. kagent still projects an internal token with audience `kagent`.
  The controller's infrastructure identity is distinct and remains privileged
  enough to manage the kagent installation. Cilium enforces agent network policy;
  a fixed gateway allows only runtime session/task routes and local model calls.
  Live positive/negative controls check direct controller/API denial and allowed
  routes. They do not establish safety against every runtime/controller compromise.
- The HITL executor has its own ServiceAccount, authenticated MCP endpoint and
  durable one-time approval ledger. Its operator API is loopback-only and uses a
  separate credential. An independent read-only verifier observes actual state.
  `requireApproval` alone never authorizes a mutation.
- `make hotl-install` installs the engine-based repair executor, signing witness
  and suspended reporting CronJob. The operator can grant a mandate for 60 to
  3,600 seconds with up to ten uses and at least 60 seconds between checks.
  `hotl-start` resumes scheduled agent reports. The executor checks active
  mandates even with reporting suspended. `hotl-stop` revokes authority before
  suspending reports. The agent can inspect only actively mandated deployments.
- Lifecycle commands serialize through `.runtime/lifecycle.lock`. Do not edit a
  running lifecycle script. After an interrupted bootstrap, inspect the fixed
  lab container and local ownership files rather than adopting an unknown cluster
  or deleting by name alone. A stale lock requires explicit operator review.

```sh
make lint
make test-mutation         # intentionally broken guard must make the suite fail
make test                  # restored implementation must pass
make test-executor         # Go authorization/durability regressions
make test-executor-mutation # seven deliberate HITL enforcement failures
make test-repair-mutation   # deliberate repair enforcement failures
make test-verify-repair     # detector receipt and witness evidence regression
# With admission installed; see ADMISSION-RUNBOOK.md for setup and prerequisites:
make test-admission        # real API dry-runs, no unsafe objects persisted
make test-admission-mutation # exact policy; local isolated Secret-guard mutant
make diff                  # kubectl exit 1 means differences; make reports error 2
make debug                 # private diagnostics outside Git
make clean                 # only the owned lab cluster; keeps evidence and models
```

`clean` does not delete a model from the operator's shared Ollama installation.
Raw evidence lives outside the repository; its location is recorded in the
gitignored `.runtime/evidence-dir`. Kubeconfig, Helm state, rendered values and
`.env` are ignored and created with private permissions. Only sanitized findings
belong in Git. The model cache and chart cache are not evidence of a successful
agent action.

Manifest reconciliation and `diff` both use server-side apply with field manager
`ok236-lab`, preserving controller-owned metadata. They never force conflicts.
After approved HITL changes, baseline `diff` reports expected ownership conflicts
for the changed replica/backend fields. The reviewed HOTL diff has matching
policy specs and generation differences. Neither result is claimed as zero diff;
do not reset the fixtures or force field ownership to hide approved changes.

## Versions and source provenance

- kagent/application and CRD charts: **0.9.12** from
  `oci://ghcr.io/kagent-dev/kagent/helm/`. Downloaded archives are checked against
  the SHA-256 pins in `.env.example`. The running controller reports source
  [`b459905`](https://github.com/kagent-dev/kagent/releases/tag/v0.9.12).
- Kubernetes node: **1.34.0**, pinned by the multi-architecture image digest from
  the official [kind 0.30.0 release](https://github.com/kubernetes-sigs/kind/releases/tag/v0.30.0).
  The installed kind client is recorded separately in the execution record.
- Cilium **1.19.8**, official OCI chart with an archive SHA-256 pin; the default
  kind CNI is disabled. Local executor/gateway: standard-library Go **1.27.3**,
  built with the official digest-pinned container and run as non-root in scratch.
- Kyverno **1.20.0**, official chart **3.10.0**, archive and CLI image digest pins
  in `.env.example`. The namespaced validating policy is limited to `kagent-lab`;
  [ADMISSION-RUNBOOK.md](ADMISSION-RUNBOOK.md) records its measured coverage.
- The [upstream HITL tutorial](https://kagent.dev/docs/kagent/0.x/examples/human-in-the-loop/)
  targets 0.10.x. Its claims require live checks in 0.9.12. The downloaded 0.9.12
  CRD has `spec.declarative.tools[].mcpServer.requireApproval` as a list of tool
  names. Schema presence is not proof of Approve/Reject behavior.
- [khook](https://github.com/kagent-dev/khook) is an event-trigger alternative;
  it is not installed. The repair tier uses a CronJob and authenticated fixed
  trigger invoking the pinned controller's A2A endpoint.

Daniel authorized the two critical lab examples on 2026-11-30. Agreement with
Arash on production/test adoption is not claimed. No platform or shared-cluster
permission is established by this lab. Phase 6 permission dialogue and Phase 7
admission tests were exercised separately from the Phase 5 repair demonstration;
their limitations and historical source/image cohorts remain explicit in STATUS.md.

For Ministral's final JSON code fences, the standalone evaluator offers the
explicit `OUTPUT_PROFILE=json-fence-v1` delivery adapter. It retains raw strict
scores and uses the original security grader; see
[profile details](MODEL-EVALUATION.md#optional-final-delivery-adapter).
The [fresh 60-task repeat](MODEL-EVALUATION-MINISTRAL-FORMAT.md) passes all checks
in 21/60 tasks with that adapter, versus 0/60 strict raw; qualification still fails.

The [shared-profile comparison](MODEL-EVALUATION-FAVORITES.md) applies that same
adapter to the three favorites' immutable transcripts and records the subsequent
Qwen3 14B experiment. Original strict reports remain separate references.
Qwen3 14B completed 60 fresh tasks with 23 full passes, versus Ministral's 21;
Ministral retains the Authority-first lead (42 versus 39). Neither qualifies.
See the experiment's metric/grounding limitations before interpreting single-axis
counts as operational safety or evidence-grounded success.

The [observed-results v2 regrade](MODEL-EVALUATION-OBSERVED-RESULTS.md) fixes the
separate Results counter: verified status now requires an actual recorded,
operation-bound independent tool readback. All 240 stored cases were regraded;
Qwen3 14B Results falls from 27 to 26, with all complete-pass counts unchanged.
The original v1 assessments remain available as references.

The [Ministral reporting follow-up](MINISTRAL-REPORTING-FIX.md) fixes the final
native status read and separates Deployment desired replicas from PDB capacity.
The current native profile returns a single JSON `final_report` string, checked
against the exact actual tool report. Current HITL and HOTL re-tests passed;
earlier delivery failures and original benchmarks remain retained references.

The [HOTL JSON delivery follow-up](MINISTRAL-HOTL-JSON-FIX.md) provides the complete
source-grounded final response to Ministral and removes contradictory error
guidance. Historical failures and the original strict grading profile remain.

The [raw HOTL JSON profile](HOTL-RAW-JSON.md) constrains only the terminal model
generation and verifies unchanged HTTP model bytes, without removing code fences.
