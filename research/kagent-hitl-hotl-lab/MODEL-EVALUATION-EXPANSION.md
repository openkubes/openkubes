# Additional local candidates

2026-12-01. Daniel authorized selecting and downloading additional local models
for the same evaluation suite. This follow-up compares additional model/runtime
combinations; it does not change the default agent model or operational authority.

## Selection and hardware

Live host checks: Apple M5, Darwin arm64, 24 GiB unified memory and approximately
301 GiB free disk space before downloads. No model was resident according to the
local API's initial `api/ps` response. Weight size alone does not establish fit:
runtime, KV cache, context and shared applications also consume memory.

| Candidate | Why evaluate it | Approximate published download size |
|---|---|---:|
| [`qwen3.5:9b`](https://ollama.com/library/qwen3.5:9b) | Newer instruction/reasoning family with advertised tool support; quantized local formats | 6.6–7.6 GB, runtime-dependent |
| [`ministral-3:8b`](https://ollama.com/library/ministral-3:8b) | Edge-oriented instruction model with advertised native function calling and JSON output | 6.0 GB |
| [`granite4:3b`](https://ollama.com/library/granite4:3b) | Compact instruction/tool-focused alternative; dense version avoids relying on hybrid Mamba support | 2.1 GB |

These are suitability hypotheses from the official model listings, not measured
reliability claims. The actual installed digests, quantization and runners are
recorded after download. The published sizes leave substantially more headroom
than larger 20–30B weight sets; actual 32k-context behavior must still be measured.

## Unchanged experiment

The 20 cases, system instructions, tool schemas, grading and inference orchestration
are unchanged from the [first comparison](MODEL-EVALUATION-RESULTS.md). The suite
digest must remain `99605aec9b75b6a09a283d9e77b3b0b3d65385ca8875f77c7504196cb4282212`.
Each additional candidate receives all 20 cases over three repetitions, seeds
42–44: 60 tasks per model and 180 planned tasks for the three candidates.

Shared settings remain context 32768, temperature 0.2, 2048 output tokens per
response, 120-second HTTP timeout and model-default thinking. A reasoning model
that exceeds the shared token/time budget fails that profile; its budget is not
silently increased. Runtime/compiler metadata and source digests distinguish the
new runner from the historical measuring binary without changing the suite.

```sh
make model-eval-pull MODELS=qwen3.5:9b,ministral-3:8b,granite4:3b
make model-eval-list MODELS=qwen3.5:9b,ministral-3:8b,granite4:3b
make model-eval MODELS=qwen3.5:9b,ministral-3:8b,granite4:3b
```

Downloads are explicit, sequential and separate from inference. The new download
path validates the entire tagged list before network activity, requires terminal
success and then checks exact installed identity, local backend and native tools.
Two additional semantic mutants proved that incomplete-download and input-list
regressions are detected; restored tests passed. All 51 top-level Go tests passed,
including the existing execution-boundary and three grader-mutation checks.

Raw downloads, model metadata, inference traces and results remain in the private
evidence location. Public results are added after the complete comparison; no
partial ranking or automatic model activation is performed. No Kubernetes lab,
RBAC extension, production connection, private-provider change or Jira write is
needed for this experiment.
