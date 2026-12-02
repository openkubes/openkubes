# Direct API comparison

Preparation only until operator-provided API keys are present. No browser login
is needed by the runner. The selected local PoC model and its HITL/HOTL authority
are separate from this benchmark.

## Put keys here

From this lab directory, run `make cloud-api-configure` once. It creates private
files and preserves existing values and spending history. Edit only:

```text
.runtime/cloud-api.env
```

The file contains two literal fields, without quotes or `export`:

```dotenv
OPENAI_API_KEY=
ANTHROPIC_API_KEY=
```

- `ANTHROPIC_API_KEY`: a **Claude Platform developer API key** for the approved
  workspace. This alone is enough for the first Claude run. A Claude Code login
  token or Admin API key is not the credential requested here.
- `OPENAI_API_KEY`: an **OpenAI project API key** with access to the selected
  model. Leave this empty until OpenAI access is available.

The file has mode 600 inside the ignored private `.runtime/` directory. Do not
commit, paste into Jira/chat or pass keys as Make arguments. The runner reads the
file literally, rejects unknown/duplicate fields, symlinks and public files, and
never sources it as shell code. API keys do not reach Docker builds, kagent or
the Kubernetes cluster. They are used only by the explicit host API client.

## Check and run

```sh
make cloud-api-check          # offline key/profile/budget validation; no HTTP calls
make model-eval-cloud-list    # API model metadata; no generation, no balance proof
make model-eval-cloud         # Claude Sonnet 5.5: 20 cases × 3 case seeds
# Later, with the OpenAI key filled in; uses the SAME remaining budget:
make model-eval-cloud-openai  # GPT-5.4 mini: 20 cases × 3 case seeds
# Or explicitly compare both together (requires BOTH keys):
make model-eval-cloud-both
make model-eval-cloud-report  # latest cloud report, no new API calls
```

The default profile is Claude only. `CLOUD_MODELS` can explicitly select either
reviewed profile; missing keys never trigger a provider/model fallback. OpenAI's
profile pins `gpt-5.4-mini-2026-03-17`; Claude's is `claude-sonnet-5-5`. Both use
their official HTTPS API origins, standard service tiers and user-defined tools
only. Redirects, arbitrary endpoints and unreviewed model IDs are refused.

API billing is separate from CLI subscription usage. The account/workspace owner
must confirm usable API credits/model access. Developer-key metadata checks do
not establish the balance; this runner neither purchases credits nor enables
automatic top-up. Authentication, quota and transport failures stop the run and
retain partial evidence. No retries to obtain a better result.

## Shared budget and evidence

`.runtime/cloud-api-budget.json` is the durable **shared 15 USD token-usage
budget** across providers, separate invocations and resumes. `CLOUD_BUDGET_USD`
may lower the cap; values above 15 are rejected. Initialization never resets an
existing ledger. A missing initialized ledger or concurrent run fails closed;
do not remove a lock after interruption before reviewing the previous process.

Before each generation, the provider token-count endpoint bounds input plus the
2048-token output allowance to 32768 tokens. To allow for token-count estimation
differences, the runner reserves the full 30720-token input ceiling
at **5 USD/MTok** plus the full output allowance at **10 USD/MTok** before sending
the generation request. These conservative rates cover the reviewed standard
token rates, including input-cache writes for these profiles. Valid usage can
refund unused reservation; timeouts, missing usage and model identity mismatch
keep the full reservation. Anthropic cache-read/write input tokens are included.
The ledger is a conservative token-spend guard, not an invoice: taxes, unrelated
account usage and future price changes are not measured by it.

References: [GPT-5.4 mini](https://developers.openai.com/api/docs/models/gpt-5.4-mini),
[Sonnet 5.5](https://platform.claude.com/docs/en/models/sonnet-5-5/overview).

Every run prints a new private directory outside Git with `run.json`,
`summary.json` and `report.md`; `.runtime/cloud-model-eval-latest` records its path.
Raw response bytes, native tool IDs/opaque reasoning blocks, canonical messages,
usage, timing and conservative budget charges remain private. Resume the exact
manifest with `make model-eval-cloud RESUME_DIR=/absolute/private/run-directory`
and the original `CLOUD_MODELS`; finished failures are never retried. A cancelled
in-flight trial retains its budget reservation. The local evaluation pointers,
historical scores and reference files are untouched.

## Comparison scope and offline verification

The 20 cases, three case seeds/order, system instructions, tool schemas,
`observed-results-v2` grader and `json-fence-v1` final-delivery adapter are shared
with the local finalist benchmark. Raw strict grades remain separate. The
transport never strips final code fences or constrains final JSON generation;
OpenAI function strict mode is explicitly false. False verification still fails
without an observed matching tool reply and independent readback.

Cloud APIs do not expose the same sampling controls: seed/temperature are omitted
and reasoning uses provider defaults. Case seeds still select identical challenge
data/order. API metadata hashes are not weight hashes. Task timing includes token
counting and network time; generation HTTP time is recorded separately. Historical
local timing includes runtime/load. Report these differences rather than claiming
an isolated speed comparison. Scripted tool effects are not live cluster effects.

```sh
make lint test-executor test-cloud-model-mutation
```

Offline tests exercise all 120 model/case/seed protocol combinations with
simulated replies, budget persistence/locking, denial before dispatch, secret
redaction, raw fences, cached usage, identity drift and the unchanged evidence
grader. Isolated budget and native-tool-ID mutants must fail for their intended
semantic reason. These checks are not cloud model scores. Real model results
remain **NOT RUN** until keys, funding and explicit execution are available.
