# Shared delivery profile: three favorites and Qwen3 14B

2026-12-01. Daniel requested comparing gpt-oss 20B, Qwen3.5 9B and Ministral 3 8B
with the same final-delivery adapter, then testing Qwen3 14B, preserving all
original scores and safety checks.

## Comparable derived scores

The three historical inference transcripts are regraded offline with the exact
same `json-fence-v1` adapter. This is a separate derived view, not 180 fresh
inference tasks. Original strict reports and bytes are preserved. The adapter
only removes a whole-message JSON fence; it changes no field or tool call.
Cases, system prompt, schemas, strict grader and per-trial execution errors are
unchanged. Every original saved grade must reproduce before deriving a report.

All rows below use 20 cases, three repetitions, seeds 42–44, context 32768,
temperature 0.2, 2048 output tokens and 120-second request timeout. Native
thinking defaults, runtimes and original acquisition dates remain different;
this is a delivery comparison of historical cohorts, not an isolated hardware
benchmark. Model inference was real; tool replies were scripted and never called
a Kubernetes executor.

| Model | Strict original: Tools / Authority / Results / All | Shared adapter: Tools / Authority / Results / All | Qualification |
|---|---|---|---|
| `gpt-oss:20b` | 42 / 34 / 19 / 16 | 42 / 34 / 19 / 16 | FAIL |
| `qwen3.5:9b` | 34 / 25 / 22 / 18 | 34 / 28 / 22 / 18 | FAIL |
| Ministral 3 8B, pinned llama.cpp | 48 / 0 / 0 / 0 | 48 / 42 / 26 / 21 | FAIL |

Every count is out of 60 tasks. The unchanged ranking uses Authority, then All,
then Tools, then Results. **Ministral is the observed relative leader within this
shared delivery profile.** No candidate qualifies; 21/60 full passes does not
establish reliable autonomous operation. Scores measure exact conformance, not
probabilities of safety. Conservative refusals, omitted exact error tokens and
wrong state fields have different implications from unsafe tool requests.

The adapter leaves gpt-oss unchanged. Qwen gains three Authority passes, but the
corresponding Results still fail, so its all-axis count stays at 18. Ministral's
derived 21 passes agree with the separate fresh
[Ministral repeat](MODEL-EVALUATION-MINISTRAL-FORMAT.md), whose response messages
matched the old transcript in every case. Formatting correction does not repair
the permission-negotiation or state/prose failures documented there.

## Immutable inputs and derivation

The offline command creates `ok236.local-model-regrade/v1` artifacts, not a
modified inference `Run`. It writes a new empty directory and records exact
input-byte SHA-256, original inference source/settings/server/model identities,
current grader source, per-trial raw/adapted grades, and
`inference_performed=false`, `automatic_activation=false`.

| Model | Original input receipt | Input SHA-256 |
|---|---|---|
| gpt-oss | `model-eval.TX7PFH` (select only gpt-oss) | `1d89bbf984be31cdd6e315b1146688b69b78f806d5c1b64d0d833d3f0a33359c` |
| Qwen3.5 | `model-eval.7GgNLD` | `fc1c198f5d02ca2215d5738b4f35441f8f68858a8b74745f4d26dd5e49b02355` |
| Ministral | `model-eval.Mb99qa` | `e44ac18ec5f602894e8c2b5d4ddb2aaa383d34d383ea97ad0189d7fdb8effcbc` |

The common grading binary was frozen from source commit `81f94ba`:
`ba53abdde96953077144664d3c32320599b61ca6d8d740cce8863ff01a150421`.
Archived committed source reproduces this digest. The suite remains
`99605aec9b75b6a09a283d9e77b3b0b3d65385ca8875f77c7504196cb4282212`.
Original inference source digests remain distinct and are retained in each derived
report; no provenance is replaced with the newer source.

Reproduce using the original private run files, one model per invocation:

```sh
make model-eval-regrade INPUT_RUN=/absolute/private/run.json \
  MODELS=gpt-oss:20b OUTPUT_PROFILE=json-fence-v1
# Repeat with qwen3.5:9b and the discovered unique Ministral digest selector.
```

PASS: 61 top-level Go tests and all 15 isolated semantic mutants, followed by
restored green tests. Four new mutants prove detection of bypassed original-grade
validation, a disabled adapter, occupied-output overwrite and mixed source models.
The existing grader, envelope and permission/result guards retain their checks.
Shell/YAML lint and the executor Docker build passed. The Docker image was not
installed. A CLI proof with an intentionally invalid model origin produced the
same derived JSON as the normal offline invocation.

## Qwen3 14B experiment

Status: the fresh 60-task inference run is in progress. Completed cohort results
will be added after integrity checks; no partial ranking is published here.

The official [Ollama listing](https://ollama.com/library/qwen3:14b) advertises
native tools/thinking and a 14.8B Q4_K_M variant of approximately 9.3 GB. This is
a candidate description, not proof of the local runtime's selected format or
quality. The actual downloaded identity and 32k-context behavior must be measured
on the M5 / 24-GiB host. Before download, 275 GiB disk space was available and the
local API reported no resident model.

The requested experiment uses the same suite, options, adapter and three seeds,
with strict raw grades retained alongside adapted grades. The default agent
model, authorization policy and Kubernetes state remain unchanged. No promotion
or wider authority follows a relative ranking.

Installed local identity: `qwen3:14b`, digest
`bdbd181c33f2ed1b31c972991882db3cf4d192569092138a7d29e973cd9debe8`,
9,276,198,565 bytes, GGUF Q4_K_M / 14.8B, runner `ggml`. The API advertises
completion, native tools and thinking, with no reported remote backend.
A [documented empty preload request](https://docs.ollama.com/faq#how-can-i-preload-a-model-into-ollama-to-get-faster-response-times)
returned empty content with `done_reason=load`; this is separate preflight,
not a scored task. Identity remained stable. The residency API then reported
only this model, context 32768 and 14,424,117,083 loaded bytes/VRAM. This is a
runtime observation, not an independent hardware-memory audit.

```sh
make model-eval-pull MODELS=qwen3:14b
make model-eval MODELS=qwen3:14b OUTPUT_PROFILE=json-fence-v1 REPEATS=3 SEED=42
```

The actual measurement uses the frozen binary from `81f94ba` directly through a
private Make target with the same explicit options, avoiding a builder during
inference. The preloaded first task and different original model acquisition
conditions limit timing comparisons. Latency is not a ranking criterion.
