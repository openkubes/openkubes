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
| Engine: roles, canonicalization, digests, plugin interface, execution sequence, error classification | [spec/engine.md](spec/engine.md) | `ok-jcs-v1`: [internal/jcs](internal/jcs/) tests (RFC 8785 vectors); [internal/engine](internal/engine/): §5 sequence, §6 classification, §7 detector loop, five plugins, signed witness checks (in-memory cluster); [internal/kube](internal/kube/): `client-go` reader, writer and witness, identity separation; `envtest` (real kube-apiserver v1.34, RBAC) end to end through the engine |
| Normative HTTP API | [spec/api.openapi.yaml](spec/api.openapi.yaml) | YAML parse; OpenAPI lint from Step 3 |
| Capability policy | [spec/policy.schema.json](spec/policy.schema.json), [spec/policy.md](spec/policy.md), [examples](spec/examples/) | [internal/policy](internal/policy/): loader rules P1–P12, evaluation, lab parity |
| Ledger schema and store | [spec/store/0001_init.sqlite.sql](spec/store/0001_init.sqlite.sql), [spec/store.md](spec/store.md) | [internal/store](internal/store/): state machine, TOCTOU-safe claim, concurrency across handles, SIGKILL crash tests, chain tamper tests, signed export and archival; schema guards: [smoke-test.sh](spec/store/smoke-test.sh), [mutation-test.sh](spec/store/mutation-test.sh) |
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
make deps     # once, needs network: modules into .runtime/ and go.sum, plus the sha512-pinned envtest binaries
make verify   # offline gate: gofmt, vet, tests, envtest, build, mutation, ledger checks, yamllint
make envtest  # internal/kube against a real kube-apiserver and etcd (envtest v1.34.1), offline
make mutation # 158 mutants of the policy, JCS, store, engine and kube guards; each must fail the tests

# Validate a policy (from the pinned builder; product binaries never need make):
go run ./cmd/ok-control-plane policy check --control-plane-namespaces kagent-execution,kagent spec/examples/kagent-lab.policy.yaml
```

### Lab parity (Step 4)

The lab executor is the baseline. Its bounds and decisions are recorded once, in
[`../kagent-hitl-hotl-lab/executor/testdata/policy-parity.json`](../kagent-hitl-hotl-lab/executor/testdata/policy-parity.json),
and checked from both sides: the lab's `policy_parity_test.go` (runs in
`make test-executor`) and this module's `internal/policy/parity_test.go` (runs in
`make test`, which mounts the fixture read-only; a missing fixture fails). The
policy may be stricter than the lab, never looser, and each stricter case states
why. Today: images outside `docker.io/library/` and uppercase repositories (audit
S6). The lab refuses every mutation on a GitOps-managed object, eviction
included; the policy does the same (open decision D8 in
[spec/policy.md](spec/policy.md#open-decisions)). Lab-side, scale, ingress and
eviction refusals are executed; image and restore refusals are cited from
`rollout.go`.

### Store (Step 5)

[`internal/store`](internal/store/) implements the ledger on SQLite
(`modernc.org/sqlite` v1.64.0, pure Go, no cgo). Every state change is one
`BEGIN IMMEDIATE` transaction that re-reads what it depends on; `Claim` repeats
every check of `Preflight` inside the transaction that consumes the authority.
Every connection gets `foreign_keys`, `WAL`, `synchronous=FULL` and
`busy_timeout` through the DSN. There is no capacity cap: a ledger with more than
10 000 events and 300 operations keeps working and reopens (the lab disabled
itself at 256/4096, audit S8). Retention archives finished records into a signed
export before deleting them.

### Engine (Step 6)

[`internal/engine`](internal/engine/) is the one authorization engine for both
grant modes: a one-time authorization (HITL) and a standing mandate (HOTL)
execute through the same sequence (`spec/engine.md` §5): ledger preflight,
policy re-evaluation and re-planning against live state (the fresh plan must be
identical to the approved one), the claim that consumes the authority, an
expiry re-check, exactly one API call, the recorded outcome. Outcomes are
classified per §6, defaulting to `UNKNOWN`. Verification accepts only an
Ed25519-signed observation from a configured witness key that answers this
operation, was made after the claim, and shows this operation's transition
annotation. Plugins: `scale_deployment`, `set_deployment_image`,
`set_ingress_backend` (HITL only), `restore_rollout`, `evict_unhealthy_pod`
(HOTL-capable); `propose_git_pr` is refused until Step 15. The engine talks to
Kubernetes only through the `LiveReader`, `Writer` and `Witness` interfaces;
`internal/kube` implements them (Step 7). The binary does not run the engine yet
(Step 9).

### Kubernetes adapter (Step 7)

[`internal/kube`](internal/kube/) implements the engine's interfaces with
`client-go` v0.37.4, one identity each:

- **Reader** (read identity): a fixed set of seven kinds the plugins need; no
  Secrets or ConfigMaps. Every read is a quorum read (empty `resourceVersion`),
  never a cache. It refuses an invalid namespace, name or selector and an answer
  outside the namespace or selector it asked for.
- **Writer** (write identity): only the two request shapes the engine produces, a
  JSON Patch that tests `metadata.uid` and `metadata.resourceVersion` (Deployment,
  Ingress) and an Eviction with UID and `resourceVersion` preconditions. Anything
  else is refused before sending (`NOT_SUBMITTED`). client-go's Retry-After
  retries are off (`MaxRetries(0)`) and redirects are not followed, so a request
  reaches the API server at most once. An HTTP status is reported as such; only
  a failed TCP dial counts as "not sent"; every other transport failure is left
  to the engine as `UNKNOWN`.
- **Witness** (witness identity): reads the requested objects and signs them
  (`ok.attestation/v1`). It names itself with the user the API server
  authenticates (SelfSubjectReview) and the cluster by the `kube-system`
  namespace UID; it refuses to observe for another cluster and never signs a
  failed read as "absent".
- **`CheckSeparation`**: at start, the three identities must be different users;
  none may hold wildcard, Secret, Pod create/exec, delete, impersonation, RBAC
  escalation or token-minting permissions; the reader and witness may hold no
  write. Checked by access reviews in every namespace in scope and cluster-wide;
  an unanswerable review fails the check.

`make envtest` runs a real kube-apiserver and etcd (v1.34.1, the lab's kind
version) with RBAC and three certificate users, and drives the engine through
HITL scale and HOTL eviction against it: execution and witness verification,
revalidation refusing a changed or recreated object, the API server refusing a
change inside the race window (422), a PodDisruptionBudget refusing an eviction
(429), and a read identity refused (403).

**Server behaviour found with envtest.** For a Pod that is *not Ready* under a
healthy disruption budget, kube-apiserver replaces the Eviction's
`resourceVersion` precondition with the version it read itself
(`pkg/registry/core/pod/storage/eviction.go`). The UID precondition, the
not-Ready check and the budget check still hold; the `resourceVersion` pin does
not. A Ready Pod's stale `resourceVersion` is refused (409). The test
`TestEnvServerEnforcesPreconditions` records this behaviour and fails if it
changes.

### Reconciliation (Step 8)

[`internal/engine/reconcile.go`](internal/engine/reconcile.go) clears the block
an `UNKNOWN` or `UNVERIFIED` operation leaves, without touching the cluster:

1. `CollectEvidence`: the witness observes the target again (purpose
   `reconciliation`); the signed observation is checked and recorded, and the
   plugin compares before / intended / actual and suggests one of
   `MATCHES_INTENDED`, `MATCHES_BEFORE`, `DIVERGED`, `TARGET_GONE`.
2. `Acknowledge`: a reconciler classifies the operation against that evidence
   (attestation ID and payload digest) with a note. Under the lab policy this
   completes: the operation becomes `RECONCILED` and the block is cleared. A
   policy requiring two reconcilers leaves it pending for
   `DecideReconciliation` by a second one.

Only principals with the `reconciler` role may do this; a `dev` principal only
under a lab policy. Nothing is re-submitted, consumed authority stays consumed
and a suspended mandate stays suspended. There is no HTTP layer (D9): the console
calls these functions directly. Details: [spec/reconciliation.md](spec/reconciliation.md).

### Lab cut-over, HITL tier (Step 9a)

The lab's HITL tier now runs on this engine. `ok-control-plane lab …` holds the
lab-only entry points (no shell or `make` at runtime):

| Command | Pod | Role |
|---|---|---|
| `lab hitl-executor` | `lab-executor` | SQLite store on the `hitl-ledger` PVC, `client-go` writer, lab policy [`spec/examples/kagent-lab.policy.yaml`](spec/examples/kagent-lab.policy.yaml); serves `/mcp` (agent key) on `:8080` and admin `/state`, `/decision` (operator key) on `127.0.0.1:9090`; verifies its own applied operations every 3 s; holds the `hitl` lease |
| `lab witness` | `lab-verifier` | signing witness (Ed25519, key ID `lab-verifier-1`) with its own read-only identity; `POST /v1/observe` on `:8081` (executor key only, NetworkPolicy: executor pods only); unsigned ad hoc `/observe` for the operator on `127.0.0.1:9090` |
| `lab keygen DIR` | — | writes `witness.key`, `witness.pub`, `audit.key` (PEM), never overwrites |

[`internal/labcompat`](internal/labcompat) keeps the agent and operator wire
contracts byte-compatible: the MCP tool list is the old executor's
(golden file `testdata/hitl-tools.json`), refusals keep their old codes and
order, and `/state` is the old ledger shape projected from the store plus
`engine` and `verifications` (signed witness verdicts). `/diagnose` stays on a
read-only sidecar of the old binary (`LAB_MODE=diagnose`, loopback only).
[`internal/remote`](internal/remote) is the witness transport (bearer key,
strict JSON, no redirects). `make image` builds the `FROM scratch` image offline.

Behavior changes against the old executor: a proposal reaches `VERIFIED` once
the witness confirms it (before: `APPLIED_NOT_VERIFIED` until `make
verify-evidence`); the approval TTL is min(`ttl_seconds`, policy 120 s); a
reject of an already approved proposal is `PROPOSAL_NOT_PENDING`; a lost API
answer leaves `UNKNOWN` and blocks the target until reconciliation. After
`PERMISSION_REQUIRED`, `get_proposal` supplies the exact `make approval-grant`
command for the unexpired, unapproved proposal. The agent returns that single
shell command for the operator to review and run locally.

### Lab cut-over, HOTL tier (Step 9b)

Both repair services run the same offline-built `ok-control-plane:lab` image.

| Command | Pod | Role |
|---|---|---|
| `lab hotl-executor` | `lab-repair-executor` | Holds the `hotl` lease and keeps a SQLite ledger on the `repair-ledger` PVC alongside the archived JSON ledger. Every five seconds it expires records, checks due mandates with `RunDetectors` and verifies pending operations. Each mandate's interval limits detector checks. |
| `lab witness --key-id lab-repair-verifier-1` | `lab-repair-verifier` | Signs verification observations on port 8081 with a separate read-only identity. Its unsigned ad hoc `/observe` is operator-only and listens on `127.0.0.1:9090`. |

The agent-facing MCP endpoint offers only `inspect_repair`, scoped to deployments
with an active human-issued mandate. The trigger and CronJob request reports.
The operator API serves `/grant`, `/revoke`, `/stop` and `/state` on
`127.0.0.1:9090` with a separate credential. `/state` projects the legacy ledger
shape from SQLite and adds `engine`, `verifications`, and mandate `status` and
`binding`.

Mandates allow either eviction or a pinned rollout restore for a deployment.
Setting `allow_restore=true` selects restore. TTL is 60 to 3,600 seconds, and
using a single-use mandate moves it to `EXHAUSTED`. The engine revalidates each
claim before submission. A lost API answer or an effect that lacks verification
blocks the target pending reconciliation.

### Native lab console (Step 11)

`make local-ui` from the lab builds and launches `cmd/lab-console`. The Go
backend under `internal/labconsole` uses the dedicated local Kubernetes
configuration, checks the owned lab namespace UID, and forwards fixed endpoints
through `client-go`. It uses the existing namespace-scoped Operations observer
for Deployment, ReplicaSet, Pod and Warning-event evidence, and invokes the
native kagent task API for advisory diagnosis and HITL workflows.

The browser receives snapshots via the authenticated same-origin
`/api/events` stream. Existing JSON action requests preserve exact proposal
bindings and route approval and mandate changes through the separate
operator-authenticated executor endpoints. The console keeps local incident
history and proof files. The [console guide](../kagent-hitl-hotl-lab/OPERATOR-UI.md)
describes startup and scope.

### Lab reconciliation console (Step 12)

The Operations view lists blocked `UNKNOWN` and `UNVERIFIED` operations from
both lab executors. It renders the witness comparison, suggestion and expiry,
and records the authenticated operator's classification and note against the
exact attestation ID and digest. The existing private executor listeners call
the reconciliation engine against their respective SQLite ledgers. See the
[reconciliation contract](spec/reconciliation.md) for block and authority
transitions.

### Shared lab authority boundary (Step 19)

The HITL and HOTL tiers have separate SQLite ledgers on their existing PVCs.
Both writers use a shared local coordination PVC on the single Kind node.
An unresolved claim blocks the same workload in both tiers until the ledger
records verification or reconciliation. Each tier uses separate Kubernetes
ServiceAccounts for planning reads, writes and signed witness observations.

The native console records bounded HOTL mandates. Lab reporting and diagnosis
continue through their scoped read-only interfaces. See the
[Step 19 adoption draft](../kagent-hitl-hotl-lab/STEP-19-PROMOTION.md) for rollout
requirements and the remaining platform decisions.
