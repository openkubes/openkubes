# ok-control-plane (research)

Productization of the OK-236 kagent HITL/HOTL lab into a policy-driven control
plane for human-authorized workload mutation. Governing decision (draft):
[ADR-Platform-036](../../architecture/decisions/ADR-Platform-036-human-authorized-workload-mutation.md).

**Status: research, not contracted.** It lives under `research/` until the
promotion criteria in [`../README.md`](../README.md) are met (ADR accepted, a
named consumer, a stable contract, live security evidence). The original lab in
[`../kagent-hitl-hotl-lab/`](../kagent-hitl-hotl-lab/) stays intact as evidence
and as the parity baseline until Step 19 of
[`PRODUCTIZATION-WORKFLOW.md`](../kagent-hitl-hotl-lab/PRODUCTIZATION-WORKFLOW.md).

## Contracts (v1alpha1, Step 2)

| Contract | File | Checked by |
|---|---|---|
| Engine: roles, canonicalization, digests, plugin interface, execution sequence, error classification | [spec/engine.md](spec/engine.md) | review; Go tests from Step 4 |
| Normative HTTP API | [spec/api.openapi.yaml](spec/api.openapi.yaml) | YAML parse; OpenAPI lint from Step 3 |
| Capability policy | [spec/policy.schema.json](spec/policy.schema.json), [spec/policy.md](spec/policy.md), [examples](spec/examples/) | schema validation in the Step 4 loader |
| Ledger schema | [spec/store/0001_init.sqlite.sql](spec/store/0001_init.sqlite.sql), [spec/store.md](spec/store.md) | [smoke-test.sh](spec/store/smoke-test.sh), [mutation-test.sh](spec/store/mutation-test.sh) |
| `UNKNOWN`/`UNVERIFIED` reconciliation | [spec/reconciliation.md](spec/reconciliation.md) | store triggers now; Go tests from Step 8 |
| Identity, roles, transport | [spec/identity.md](spec/identity.md) | Step 16–17 |

## Decisions recorded at Checkpoint 1 (2026-12-08)

| ID | Decision |
|---|---|
| D1 | Code lives here, in `research/ok-control-plane/`, as a new Go module beside the lab. Promotion to `platform/` only after Step 19 evidence. |
| D2 | Standing mandates only for `HOTL_ELIGIBLE` plugins (v1: evict unhealthy Pod, restore the pinned template), originated only by deterministic detectors; four-eyes in production. |
| D3 | Pinned `go.sum`; one explicit dependency-download step into a module cache under the lab's `.runtime/`; all builds and tests afterwards run with `--network none`, `GOFLAGS=-mod=mod`, `GOPROXY=off`. No vendoring in Git. |
| D4 | SQLite via `modernc.org/sqlite` (pure Go). |
| D5 | Dex in the kind lab as OIDC provider; Keycloak remains the platform profile. |
| D6 | `propose_git_pr` against GitHub behind a provider interface; Gitea in kind for offline and e2e tests. |
| D7 | No rebase onto `main` for now: the branch stays a PoC branch; revisit at PR time. |

## Build

```sh
make deps     # once, needs network: resolves modules into .runtime/ and go.sum
make verify   # offline gate: gofmt, vet, tests, build, ledger checks, yamllint
```
