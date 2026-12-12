# OK-236 Productization Workflow

Step-by-step plan for evolving this PoC into a policy-driven control plane
(source brief: the "Productize the kagent HITL/HOTL Control Plane" prompt).
Work stops after **every** step for human verification. Each step ends in a
working state: the existing lab keeps building and passing its offline suites,
and any new code builds and passes its own tests.

## Ground rules

- **Branches.** Work happens on `feat/ok-236-productize-control-plane`.
  `backup/ok-236-poc-snapshot-2026-12-08` is a frozen copy of the PoC exactly
  as found (including previously uncommitted work); never commit to it.
  `feat/ok-236-risk-based-hitl-hotl` is untouched at `4b3f61f`.
- **Checkpoint tags.** Each finished step is tagged `ok236-prod/step-NN`, so
  `git diff ok236-prod/step-NN..ok236-prod/step-MM` shows exactly one review
  unit and `git reset --hard ok236-prod/step-NN` rolls back.
- **Strangler approach.** New code is built beside the lab. The lab is switched
  over only once parity and security tests show the new path matches it. Old
  paths are deleted last (Step 19).
- **Verification vocabulary.** Every result is PASS / FAIL / NOT PROVEN and
  names the exact command or test.
- **Cluster safety.** Only offline containers, `envtest`, or the
  ownership-verified `kind-ok-hitl-hotl-lab` context. Steps that touch the
  live lab cluster are marked **[live]** and need explicit go-ahead.

### Offline regression gate (run at the end of every step)

| Command | Covers |
|---|---|
| `make test-executor` | all Go unit tests (pinned builder, `--network none`) |
| `make test-executor-mutation` | 7 executor guard mutations |
| `make test-repair-mutation` | 17 HOTL guard mutations |
| `make test-hotl-json-mutation` | 4 HOTL JSON mutations |
| `make test-operator-ui-mutation` | 8 console mutations |
| `make test-model-eval-mutation`, `make test-cloud-model-mutation` | model-eval grading guards |
| `make lint` | shell syntax, manifest YAML |
| `make test`, `make test-mutation` | lifecycle/cleanup safety |
| `make test-local-workflow`, `make test-local-workflow-mutation` | local workflow ordering/fail-closed |

From Step 3 on, the new module's own suite (unit, mutation, later envtest)
joins this gate behind one aggregate target: `make verify` in
`research/ok-control-plane` (from Step 4 it includes `make mutation` and the lab
parity tests, which read `executor/testdata/policy-parity.json`).

## Steps

Status legend: ✅ done · 🔶 in progress · ⏸ awaiting review · ⬜ not started · ➖ deferred (D9)

**D9 (2026-12-09): lean path.** The human chose to keep only what makes the new
engine the one working path: Steps 8 (engine only, no HTTP layer), 9, 11, 12
(simple) and 19. Step 10 only as far as Step 11 needs it. Steps 13–18 are
deferred: the console keeps its local pairing link and static roles instead of
OIDC; no mTLS, Helm, CI, PostgreSQL, GitOps PRs or extra diagnostics for now.

**D10 (2026-12-09): Step 9 in two parts.** The human chose 9a (HITL tier) then
9b (HOTL tier), each with its own gate, tag and live check. The old JSON
ledgers stay untouched on their PVCs as an archive; the new SQLite store starts
empty, so old proposals and mandates are not carried over. Workloads in the lab
cluster are expendable for live checks (only the ownership-verified lab
context is used).

**D11 (2026-12-09): HOTL repairs run in the detector loop.** The human chose
the deterministic detector loop for 9b: `lab-repair-executor` repairs only
through the engine's `RunDetectors` under ACTIVE human-issued mandates; no LLM
is in the write path. The agent `lab-hotl` only reports: its single tool is
`inspect_repair`; `execute_repair` and `propose_rollout_restore` are refused
with `UNSUPPORTED_REPAIR_TOOL`. Consequences: the store allows one ACTIVE
mandate per deployment, so `allow_restore=true` grants a restore mandate
*instead of* an eviction mandate; mandate TTL is 60 s to 1 h (store
constraint; the old tier allowed 1 s); a single-use mandate becomes `EXHAUSTED`
(shown as revoked) after its use.

### Phase 0: Architecture, ADR review, contracts (docs only)

| # | Step | Deliverable | Status |
|---|---|---|---|
| 0 | Backup + baseline | backup branch, WIP snapshot commit, baseline gate run, 2 pre-existing test defects fixed | ✅ |
| 1 | ADR and design-doc audit | `ADR-AUDIT.md` in this directory: every claim in ADR-015, ADR-021 (plus 001, 011, 017 where they touch this) and the lab's design docs checked against code, marked accurate / inaccurate / unverified, with proposed corrections | ✅ |
| 2 | New ADR + contracts (**Checkpoint 1**) | ADR for the unified control plane; specs for engine interfaces, policy-as-code schema (YAML + JSON Schema), DB ledger schema (SQL migrations), `UNKNOWN`/`UNVERIFIED` reconciliation state machine, OIDC identity model; ADR corrections applied; open decisions listed | ✅ |

### Phase 1: Unified engine, policy, store, `client-go`

| # | Step | Deliverable | Status |
|---|---|---|---|
| 3 | Module scaffold + dependency strategy | new Go module at the target path approved at Checkpoint 1; pinned `go.sum`; offline-reproducible builds; aggregate `make verify` target; no behavior | ✅ |
| 4 | Policy-as-Code registry | typed policy loader + validator + JSON Schema; the lab's hard-coded namespace, fixtures and replica cap expressed as a policy file; parity tests | ✅ |
| 5 | Transactional store | store interface; SQLite implementation (migrations, locking, retention, append-only audit export); concurrency and crash tests; removes the 256/4096 "brick" caps by design | ✅ |
| 6 | Unified authorization engine | one engine with `one-time` / `standing` grant modes and typed action plugins (scale, image, restore, evict, ingress); TOCTOU sequence; fail-closed states; existing HITL/HOTL tests ported; mutation suite | ✅ |
| 7 | `client-go` adapter | typed snapshot/patch/witness clients with separate writer and witness identities; fake-clientset and `envtest` tests | ✅ |
| 8 | Reconciliation | engine functions for `UNKNOWN`/`UNVERIFIED`: fresh witness evidence, intended vs. actual comparison, acknowledgement with role check; mutation tests. No HTTP layer (D9): the console calls the engine in-process | ✅ |
| 9a | HITL executor cut-over **[live]** | `lab-executor` and `lab-verifier` run on the new engine (SQLite store, client-go, signing witness service) with wire-compatible `/mcp`, `/diagnose`, admin `/state` (old ledger shape, projected) and `/decision`; offline parity suite; live lab HITL re-verified (D10) | ✅ |
| 9b | HOTL executor cut-over **[live]** | `lab-repair-executor` and `lab-repair-verifier` run on the unified engine with standing mandates, detector loop, eviction and restore. Live lab eviction and authorization boundaries re-verified (D10, D11). | ✅ |

### Phase 2: Native operations backend and streaming

| # | Step | Deliverable | Status |
|---|---|---|---|
| 10 | Native collectors + clients | Operations workload collector and clients used by the console (D9) | ✅ included in Step 11 |
| 11 | Native backend + SSE | Host console uses the native Go backend and an authenticated `EventSource` stream | ✅ |
| 12 | Reconciliation UI **[live]** | before/intended/actual signed comparison and bound acknowledgement in the console; live HITL lab check | ✅ |

### Phase 3: Deterministic orchestration, diagnostics, GitOps

| # | Step | Deliverable | Status |
|---|---|---|---|
| 13 | Deterministic orchestration | UI/scheduled actions call the engine directly; LLM limited to RCA and structured intents; prompt state machines and `hotl_json.go` retired | ➖ |
| 14 | Expanded diagnostics | read-only collectors for Services, EndpointSlices, Ingresses, HPAs, PDBs, PVCs, ResourceQuotas, Node conditions; Secret-exclusion tests | ➖ |
| 15 | `propose_git_pr` action | HITL-only GitOps PR action behind a pluggable git provider; never merges | ➖ |

### Phase 4: IAM, transport, packaging, CI

| # | Step | Deliverable | Status |
|---|---|---|---|
| 16 | OIDC authentication | pluggable OIDC; local-key mode only behind an explicit dev flag; identity in audit + role checks | ➖ |
| 17 | mTLS + hardening | TLS/mTLS between all components; read-only root FS, probes, requests/limits; updated Kyverno policies | ➖ |
| 18 | Packaging + CI | Helm chart; CI running unit, mutation, `envtest`, `kind` e2e, admission and RBAC checks; PostgreSQL store tests | ➖ |
| 19 | Parity, evidence, retirement **[live]** | full parity + security evidence; promotion package per `research/README.md`; old lab code paths retired | ✅ |

## Step log

### Step 0: Backup + baseline

- Worktree note: this worktree's `.git` file points to a sandbox path
  (`/sessions/...`) that does not exist on the Mac host. Git commands here run
  with `GIT_DIR=<main>/.git/worktrees/openkubes-ok-236` and
  `GIT_WORK_TREE=<this worktree>`; nothing in the worktree metadata was changed.
- `ae24ccd` snapshot of the previously uncommitted PoC work (67 paths), no
  content changes. Branch `backup/ok-236-poc-snapshot-2026-12-08` points here.
- Baseline gate before any change: Go vet/test, lint, local-workflow suites
  PASS; `make test` FAIL (sandbox lacked `scripts/operations.sh`);
  `make test-executor-mutation` FAIL (`primitive` mutant was a no-op because
  its `sed` pattern no longer matched the refactored guard).
- `ce61a63` fixes the safety-test sandbox; `ed7f7c1` re-arms the primitive
  mutation and makes every executor mutation fail if it does not change the
  source.
- Gate after fixes: all rows of the offline regression gate PASS.
  `make test-report-mutation` NOT PROVEN (needs a captured live session).
  Live-cluster checks NOT PROVEN (not run in this step).

### Step 1: ADR and design-doc audit

- Deliverable: [ADR-AUDIT.md](ADR-AUDIT.md). Docs only; no code, manifest or
  ADR file was modified.
- Covered: ADR-015, ADR-021 (claim-by-claim), ADR-001/011/017 (relevance),
  `research/README.md`, `requirements-inventory.md`, and the lab's
  AUTHORIZATION-DESIGN, AUTHORIZATION-RECORDS, RISK-CLASSIFICATION,
  OPERATOR-UI, OPENKUBES-PROPOSAL and CHANGELOG, checked against code,
  RBAC and admission manifests at `ok236-prod/step-00`.
- Result: 3 CONFLICTs needing a human position (ADR-015 Decision 5 / Out of
  Scope vs. productized mutation; lab proposal vs. standing mandates),
  4 INACCURATE and 6 STALE lab-doc claims, and 13 security findings (S1–S13),
  of which S2 (HITL `UNKNOWN` blocks nothing), S3 (unsigned witness, `VERIFIED`
  written by the writer) and S9 (no per-human identity) rate high for the product.
- Proposed ADR actions and decisions D1–D6 are listed for Step 2 / Checkpoint 1.
- Live-cluster claims: NOT PROVEN in this step (no cluster access used).

### Step 2: New ADR and contracts (Checkpoint 1)

- Decisions D1–D6 accepted as recommended (recorded in
  `research/ok-control-plane/README.md`). New open decision **D7**: when to rebase
  onto `main` (see ADR-AUDIT.md §6).
- New: `architecture/decisions/ADR-Platform-036-human-authorized-workload-mutation.md`
  (Proposed, number provisional). Small draft amendments appended to ADR-015 and
  ADR-021; their statuses are unchanged.
- New contracts under `research/ok-control-plane/spec/`: engine, policy (JSON Schema +
  semantics + two examples), ledger schema (SQLite) with store/audit/retention spec,
  reconciliation state machine, identity model, normative OpenAPI.
- Lab docs: dated current-code notes in AUTHORIZATION-DESIGN, AUTHORIZATION-RECORDS,
  RISK-CLASSIFICATION, CHANGELOG; `research/README.md` index updated.
- Audit addendum: ADR-030/034/035 exist on `main` but not on this branch; they were
  read and applied. S4 raised to High.

### Step 3: Module scaffold and dependency strategy

- **D7 decided (2026-12-08): no rebase.** This feature branch stays on its current
  base; ADR-030/034/035 are referenced, not merged in. Revisit at PR time.
- New Go module `openkubes.org/research/ok-control-plane` (Go 1.27): a scaffold
  binary that refuses to start, `internal/strictyaml` (ok-jcs-v1 YAML input rules)
  and `spec/schema_test.go`, which validates both example policies against the
  JSON Schema and checks that 11 broken variants are rejected at the expected field.
- Dependencies (D3): `make deps` is the only networked target; pinned in `go.sum`:
  `github.com/santhosh-tekuri/jsonschema/v6 v6.0.3`, `go.yaml.in/yaml/v3 v3.0.6`.
  `make verify` (gofmt, vet, test, build, store checks, yamllint) runs offline.
- Found and fixed while doing it: `gofmt .` descended into the module cache under
  `.runtime/` and rewrote vendored test files; `go mod verify` caught it. Formatting
  is now scoped to `cmd internal spec` and the cache was re-downloaded.
- Deferred: removing the stray lab-root `kyverno.yaml` (L-21), to keep the lab
  untouched before the demo.

### Step 4: Policy-as-Code registry

- `internal/jcs`: the `ok-jcs-v1` profile. Strict JSON (no duplicate keys, trailing
  data, invalid UTF-8, non-integers or integers beyond ±(2^53−1)) and RFC 8785
  output, checked against the RFC's key-order and escaping vectors.
- `internal/policy`: `Load` runs strict YAML → JSON Schema → typed decode (unknown
  fields refused again) → loader rules P1–P10 → digest (P12), and reports every
  violation as `<rule> <JSON pointer>: <reason>`. `Evaluate` covers policy.md
  steps 1–4 (namespace, exactly one rule, tier floor, GitOps); `EvaluateMandate`
  adds the HOTL-only check and limits, which are refused rather than clamped;
  `CheckReplicas`, `CheckContainer`, `CheckImage` and `CheckIngressBackend` are the
  parameter bounds. Live requirements remain Step 6 plugin work.
- `ok-control-plane policy check --control-plane-namespaces NS FILE` validates a
  policy and prints its digest; serving still refuses to start.
- Lab parity: `executor/testdata/policy-parity.json` (22 change cases, 9 mandate
  limit cases, 9 GitOps heuristic cases, 5 GitOps-refused actions), checked by the
  lab (`policy_parity_test.go`, in `make test-executor`) and by the policy
  (`internal/policy/parity_test.go`). The policy may only be stricter, with a
  stated reason: other registries and uppercase repositories (audit S6).
  The executor `Dockerfile` copies `testdata/` so the in-image `go test` sees it.
- Found while doing it: the Step 2 contract let `evict_unhealthy_pod` run on
  GitOps-managed objects, but the lab refuses that (`repair_kubernetes.go`). The
  policy now refuses it too; whether to allow it is open decision **D8**.
- Mutation: `make mutation` breaks 34 guards (P1–P10, schema, typed decode,
  evaluation, GitOps, mandates, images, JCS); all 34 are killed. The first run
  found a real gap: P6's own check had no test that reached it behind the
  schema; a direct test was added.

### Step 5: Transactional store

- Found at the start (2026-12-09): uncommitted work by another agent (opencode)
  in `research/ok-control-plane`: a store draft plus an engine draft (Step 6).
  Both are preserved verbatim on branch `wip/ok-236-opencode-draft`; the engine
  draft was taken out of the worktree for Step 6. Review of the store draft found
  fail-open defects, so the store was rewritten; the draft's `spec.StoreSchema`
  embed and `modernc.org/sqlite` pin were kept. Defects found:
  - `MarkVerified` and `CompleteReconciliation` cleared the block even when the
    operation was not in the expected state (an `UNKNOWN` target could be
    unblocked by a verification attestation);
  - `ClaimOperation` consumed any ISSUED authorization without checking that it
    belonged to the proposal, and checked no expiry, policy, mandate status,
    interval or target binding;
  - `PRAGMA foreign_keys`/`busy_timeout` reached only one pooled connection, and
    transactions were deferred, not `BEGIN IMMEDIATE`;
  - the windowed startup check required the first event of the window to start
    at the zero hash, so the store would have refused to open past 10 000 events
    (a new brick);
  - archival deleted rows without exporting them, and deleting a mandate deleted
    its `UNKNOWN` operations;
  - the export signing key was random per process (signatures unverifiable after
    a restart).
- `internal/store`: `Store` interface and SQLite implementation. Every change is
  one `BEGIN IMMEDIATE` transaction; `Claim` repeats all `Preflight` checks
  (lease, cluster, active policy, proposal state and expiry, authorization
  binding or mandate state/expiry/uses/interval/target, open block) in the
  transaction that consumes the authority. Guarded updates must change exactly
  one row. Digests of proposals, reviews and mandates are recomputed on insert.
  Decisions must bind current digests; agents cannot decide.
- Events: hash-chained with `seq` in the hash, anchored windowed startup check,
  tail truncation detected via `sqlite_sequence`; signed JSONL audit export with
  an offline verifier (`VerifyAuditExport`); signed archive export before any
  deletion (`VerifyArchiveExport`).
- Tests (`go test ./internal/store`, 38 tests): state machine and every claim
  refusal (each leaves the ledger unchanged); 16 concurrent claims on one
  authorization and 8 on one target across 4 store handles (exactly one wins);
  40 revoke-vs-claim races (never both); real `SIGKILL` of a child process inside
  and after the claim transaction; five tamper variants plus a rehashed event and
  a re-signed export; >10 000 events and 300 operations without a cap.
- Mutation: `make mutation` now has 71 mutants (34 policy/JCS + 37 store); all
  killed. The first run showed 7 mutants that did not compile and one guard
  (archive eligibility) that only a second guard backed up; a test for that case
  was added.
- Not yet: the engine and the binary do not use the store (Step 6); PostgreSQL
  remains Step 18; the race detector needs cgo and is not available in the
  offline builder (NOT PROVEN under `-race`).

### Step 6: Unified authorization engine

- Start (2026-12-09): opencode's engine draft (preserved on
  `wip/ok-236-opencode-draft`) was not reused. It targeted the old store API,
  ran its preflight outside any transaction, and its result classification
  mapped 5xx to `REFUSED`, which clears the target block (fail-open). The engine
  was written against `spec/engine.md`, with plugin logic ported from the
  running lab (`kubernetes.go`, `rollout.go`, `repair_kubernetes.go`,
  `repair.go`).
- `internal/engine`: one engine for one-time authorizations and standing
  mandates. `Propose` evaluates the policy on live labels and annotations,
  decodes parameters strictly, plans one exact API call and stores the proposal
  with its review artifact and digests. `ExecuteAuthorized` and the detector
  loop share the §5 sequence: ledger preflight (no live read for refused
  authority), policy re-evaluation and re-planning (the fresh plan must equal
  the approved one), claim, expiry re-check (`NOT_SUBMITTED` when the authority
  ran out after the claim), exactly one call, recorded outcome (also when the
  caller cancels). `Verify` accepts only a signed, fresh witness observation of
  this operation and needs the transition annotation; at
  `verifyTimeoutSeconds` the operation becomes `UNVERIFIED` and stays blocked.
  `Start` binds the cluster and policy and converts crash leftovers to `UNKNOWN`.
- Plugins: scale, image, ingress (HITL only); restore and evict (HOTL-capable,
  with pins). Requirements from the policy: minimum replicas, PDB present,
  unique, current and covering the Deployment, the stateless-unprivileged
  profile, autoscaler refusal, and failure signals and exit codes for eviction.
  `propose_git_pr` is refused as `PLUGIN_UNAVAILABLE` until Step 15.
- Store additions: `Proposal`, `Authorization` and `ActiveMandates` getters;
  the authorization TTL comes from the policy (`oneTime.ttlSeconds`). The policy
  loader now keeps the canonical document so the engine can store it.
- Ported tests (37 in `internal/engine`, against an in-memory API server that
  applies JSON Patch `test` preconditions and Eviction preconditions, and a
  signing witness): approved-exactly-once with the exact patch; replay; 16
  concurrent executions → one write; parameter, scope, GitOps, autoscaler and
  plugin refusals; digest binding; state change after approval (6 kinds, the
  authority stays `ISSUED`); expiry while revalidating and between claim and
  submit; missing, revoked, rejected, expired and foreign authority; standing
  grants refused for HITL actions and outside limits; every submit outcome with
  its block and authority effect; persistence failure before submit; lost
  result → `UNKNOWN` after restart, never replayed; image and ingress changes;
  a writer acknowledgement or someone else's identical change is not
  verification; 11 forged or stale witness variants; mandate eviction with
  verification, interval and healthy checks; 12 eviction refusals; six failure
  signals each on its own; revoked, expired and exhausted mandates; revocation
  during revalidation wins; pins (template, PDB, recreation); PDB 429; an
  uncertain outcome suspends only its mandate and blocks only its Deployment
  across a restart; restore one-time and under a mandate (pinned template
  only); detector proposals bound to their mandate; policy change stops
  mandates.
- New guard found by a test: a proposal without an authenticated proposer
  reached the ledger's `CHECK` constraint; the engine now refuses it as
  `BAD_REQUEST`.
- Mutation: `make mutation` has 126 mutants (34 policy/JCS, 37 store, 55
  engine); all killed. Two equivalent mutants were dropped and documented
  (`request` comparison during revalidation follows from `before` and the
  parameters; strict decoding of the engine's own stored request).
- Not yet: no `client-go` adapter (Step 7: the `LiveReader`, `Writer` and
  `Witness` implementations, including the `NotSentError` contract); no
  reconciliation classification (`Suggest`, Step 8); the lab executors and the
  binary do not run the engine (Step 9). Nothing was run against a cluster.

### Step 7: `client-go` adapter

- Lab fix first (2026-12-09, commit `5342500`): `make local-resume` stopped at
  `local-verify` because the Kyverno policy `lab-workload-boundary` was removed
  deliberately, so the console never started. New `.env` key
  `ADMISSION_POLICY=required|absent` (default `required`): with `absent`, a
  missing policy is reported as NOT PROVEN instead of failing; a present policy
  is still checked strictly; without the opt-in a missing policy still fails.
  Three new mutants in `make test-local-workflow-mutation`.
- Dependencies (D3): `k8s.io/client-go`, `k8s.io/api`, `k8s.io/apimachinery`
  v0.37.4 and `sigs.k8s.io/controller-runtime` v0.25.3 (only for `envtest`).
  `make deps` also downloads the envtest binaries v1.34.1 (the lab's kind
  version) and checks the sha512 published by controller-tools; `make envtest`
  runs offline and is part of `make verify`.
- `internal/kube`: `Reader` (seven fixed kinds, quorum reads, answer checked
  against the question), `Writer` (two guarded request shapes, no retries, no
  redirects, §6 classification at the transport: only a failed dial is
  `NOT_SUBMITTED`), `Witness` (own identity from SelfSubjectReview, cluster UID
  from `kube-system`, never signs a failed read), `CheckSeparation` (three
  distinct users, forbidden permissions by access review in scope and
  cluster-wide, fails closed).
- Tests: 20 unit tests (httptest API server for the writer: every status code,
  Retry-After 429/500/503 sent once, 307/308 not followed, dial failure,
  reset after send, timeout, truncated 2xx, 16 local refusals; fake dynamic
  client and a crafted HTTP answer for reader and witness; fake clientset for
  the separation check) and 9 `envtest` tests against kube-apiserver v1.34.1
  with RBAC and three certificate users: live separation (including a witness
  that gains a write role), read identities refused (403), server-side JSON
  Patch and Eviction preconditions (422, 409, 429), and the engine end to end:
  HITL scale executed once and verified by the real witness, replay refused,
  revalidation refusing a changed and a recreated Deployment without consuming
  the authorization, the API server refusing a change inside the race window
  (`REFUSED`, block cleared), a misconfigured write identity (`REFUSED`), HOTL
  eviction under a mandate with verification after the replacement Pod, and a
  disruption budget refusing an eviction (429, mandate use counted, still
  `ACTIVE`). Coverage of `internal/kube`: 95.2 %.
- Found with envtest: for a Pod that is not Ready under a healthy budget,
  kube-apiserver replaces the Eviction's `resourceVersion` precondition with
  the version it read itself. The UID, not-Ready and budget checks still hold;
  the pinned `resourceVersion` does not. Documented in `spec/engine.md` §10 and
  recorded by a test that fails if the behaviour changes.
- Mutation: 158 mutants (126 before + 32 kube); all killed. The envtest suite
  is not mutated (each mutant would start an API server).
- Not yet: the binary and the lab executors still do not use the adapter
  (Step 9); real ServiceAccount tokens, the lab's RBAC and the kind cluster are
  not exercised (envtest uses certificate users); no reconciliation (Step 8).

### Step 8: Reconciliation (engine only, D9)

- Scope cut first (2026-12-09, D9): the human chose the lean path, Steps 8
  (engine only), 9, 11, 12 (simple) and 19; Steps 13–18 deferred. Step 8 has
  no HTTP layer; `api.openapi.yaml` stays the contract for a later API.
- `internal/engine/reconcile.go`: `CollectEvidence` (fresh witness
  observation, purpose `reconciliation`, checked like verification evidence,
  recorded with verdict `NOT_EVALUATED`), `Acknowledge` (binds attestation ID
  and payload digest, note 1–2000 bytes, suggestion recomputed from the
  recorded attestation, counts as the requester's approval, completes when the
  policy's reconciliation quorum is met) and `DecideReconciliation` (further
  distinct reconcilers; reject needs a reason). All three require the
  `reconciler` role and an OIDC principal, or `dev` under a lab policy only.
  `Decide` refuses reconciliation subjects so the role check cannot be bypassed.
- `internal/engine/suggest.go`: a `Suggest` per plugin comparing before /
  intended / actual: transition annotation *and* intended value for
  `MATCHES_INTENDED`; before value and pinned generation for `MATCHES_BEFORE`;
  a recreated or deleted target is `TARGET_GONE`; anything else `DIVERGED`.
  Eviction decides by the Deployment pins and whether the evicted Pod's UID is
  still present.
- Store: `Attestation(id)`, `Reconciliation(id)`; a second decision by the same
  principal and an identical reconciliation are refused with `DECISION_STATE`
  instead of a unique-index error.
- Tests: 10 engine reconciliation tests (lost answer after apply, eight
  suggestion cases end to end, `UNVERIFIED`, mandate stays `SUSPENDED`, role
  and authentication refusals incl. dev under a production policy, seven
  acknowledgement refusals incl. stale evidence, two-reconciler quorum, reject
  keeps the block, forged or foreign-key evidence and witness down) and 5
  suggestion tests per plugin; store getter and repeat-decision tests. Every
  test asserts that no write reaches the cluster. Coverage: engine 85.9 %,
  store 80.5 %.
- Mutation: 177 mutants (158 before + 19 reconciliation); all killed.
- Not yet: nothing calls these functions outside tests (console: Steps 11/12);
  no envtest run of reconciliation (the witness and store paths it uses are
  covered by Step 7's envtest suite).

### Step 9a: HITL executor cut-over (D10)

- Image: `ok-control-plane:lab` (`make image` in the module: static binary
  built offline, `FROM scratch`, UID 65532). The lab builds and loads it in
  `hitl_install` (`CONTROL_PLANE_IMAGE`); `lab keygen` writes the witness and
  audit Ed25519 keys (host LibreSSL 3.3.6 has no Ed25519).
- `lab-executor`: `lab hitl-executor` on the engine (SQLite on the
  `hitl-ledger` PVC, new store; the old JSON ledger stays there as an archive),
  lab policy from ConfigMap `lab-policy`, `hitl` lease, verifier loop every
  3 s, plus a `diagnose` sidecar running the old binary read-only
  (`LAB_MODE=diagnose`, `127.0.0.1:8090`). `lab-verifier`: `lab witness`,
  signing Ed25519 witness with its own read-only identity
  (`ok236-witness-cluster-identity` reads only namespace `kube-system`); new
  NetworkPolicy `witness-caller-isolation`.
- `internal/labcompat`: wire-compatible `/mcp` (golden tool list), `/diagnose`,
  `/state` (old shape + `engine`, `verifications`), `/decision`, `/observe`
  (old observation shape, unsigned, operator only). `internal/remote`: witness
  HTTP transport. Engine: `AuthorizeWithin` (approver may shorten the TTL),
  exported `SpecDigest`, `TemplateDigest`, `Integer`; before-states carry
  `spec_digest` and `generation`.
- Lab scripts: `verify-evidence.jq` accepts `VERIFIED` and reports
  `witness_verifications`; the console treats `VERIFIED` as approved; the
  isolation probe checks that the agent cannot reach the witness.
- Behavior changes: `VERIFIED` comes from the witness without `make
  verify-evidence`; approval TTL is min(`ttl_seconds`, 120 s); reject after
  approve is `PROPOSAL_NOT_PENDING`; a lost API answer gives `UNKNOWN` and
  blocks the target until reconciliation.
- Tests: labcompat 16 tests (incl. old error order, digest and displayed-change
  checks, lost answer, API refusal, TTL, observer, typed numbers), remote 3,
  `lab keygen` 1;
  mutation 199 (177 + 22 for labcompat and the witness transport), all killed.
- Live (lab `kind-ok-hitl-hotl-lab`, cluster UID verified):
  `make hitl-install` PASS, `make verify-hitl` PASS, isolation with executor
  probes PASS (incl. `agent cannot call the HITL witness`), `make
  boundary-drills` 10/10 PASS with no mutation, approve path (scale `healthy`
  2 → 1) `VERIFIED` with a `SATISFIED` witness verdict and `verify-evidence`
  PASS, reject path PASS, console `/api/state` reads the projected ledger,
  kagent discovers the four tools of `lab-hitl-executor`.
- Found live, fixed: the observer read `generation` only as `float64` (the
  real reader decodes `int64`) and reported 0.
- Not proven: an end-to-end run through the native agent and model (the MCP
  calls were operator-driven); reader and writer still share the
  `lab-executor` identity; no envtest for labcompat; HOTL tier unchanged (9b).

### Step 9b: HOTL executor cut-over (D10, D11)

- `lab-repair-executor` runs `lab hotl-executor` on `ok-control-plane:lab`,
  with the `hotl` lease, policy ConfigMap, SQLite store on the `repair-ledger`
  PVC and a five-second detector and verifier loop. The old JSON ledger stays
  on the PVC as an archive. Loopback operator endpoints grant, revoke, stop
  and project state. `lab-repair-verifier` runs the signing witness with its
  own read-only identity and key `lab-repair-verifier-1`.
- `lab-hotl` has only `inspect_repair`. It reads actively mandated deployments
  and copies the executor report. The old trigger and CronJob request reports.
  The detector checks each active mandate when its interval is due. Each
  deployment gets one active mandate for either eviction or pinned rollout
  restore. `allow_restore=true` selects restore. TTL is 60–3,600 s, and a
  consumed single-use mandate becomes `EXHAUSTED` (projected as revoked).
  `mandate_grant` preserves the refusal body and propagates curl's nonzero exit.
  A verified eviction can show `fault_exit_23=false` when the detector sees a
  `crash-loop` signal first, as it did in the live positive control.
- Module gate **PASS**. `make verify` passed formatting, vet, unit and parity
  tests, Kubernetes `envtest`, build, schema checks and all 230 mutations
  (199 from Step 9a and 31 for Step 9b). The TTL-floor mutant was caught.
- Lab offline gate **PASS**. `make test-executor`, `test-executor-mutation`,
  `test-repair-mutation`, `test-hotl-json-mutation`, `test-operator-ui-mutation`,
  `test-model-eval-mutation`, `test-cloud-model-mutation`, `lint`, `test`,
  `test-mutation`, `test-local-workflow`, `test-local-workflow-mutation` and
  `test-verify-repair` all passed. `test-executor` includes `executor/operatorui`.
- Live **PASS** on `kind-ok-hitl-hotl-lab` with the ownership UID checked.
  `make hotl-install` passed isolation probes and the before/after rights matrix.
  `make repair-boundary-drills` passed credential, tool, scope, stale-review,
  mandate-limit, stop and wall-clock expiry checks. Its positive control
  reached `VERIFIED` with a `SATISFIED` witness verdict and passed
  `verify-repair-evidence`. `make single-use-drill` showed no second use or
  repair before expiry. The `make local-ui` console passed grant, authenticated
  `/api/state`, `proof_repair` and revoke against a witness-verified repair.
- Fixed while running the gates. The previous expiry drill asked for a TTL
  below the store's minimum. The API and console enforce 60 s, and the drill
  waits for a 60 s mandate to expire before injecting a fault. The first resumed
  module run failed while Docker was unavailable. After starting Docker, the
  gate flagged an unformatted Go file. The pinned builder formatted it and
  `fmt-check` now propagates builder failures. The legacy executor image build
  runs its builder with `--network none`. Restarting the console used the
  `operations-close-ui` script entry point after Make reported no such target.
- Operator-requested HITL follow-up **PASS**. After `PERMISSION_REQUIRED`,
  `get_proposal` reports `make approval-grant` with the recorded proposal ID
  and digest for the pending, unexpired proposal. The first native check showed
  the command with a JSON-escaped line break. The agent now returns just the
  command as plain text or a copyable code block. After `make hitl-install` and
  the final agent manifest rollout, a native task crossed the UI gate without
  a CLI approval. The executor refused the write, `get_proposal` returned the
  bound command, and the agent copied it exactly. The ledger recorded no grant
  or write intent, and the Deployment spec and generation matched the baseline.
  The full lab offline gate passed again after the final prompt edit.
- **NOT PROVEN**. Periodic native HOTL reports through the model and live restore
  under `allow_restore` were outside these checks. The HOTL reader and writer
  share `lab-repair-executor`, so separate read/write identities are unproven.
  `envtest` exercises the Kubernetes adapter, and labcompat has no envtest.

### Step 11: Native backend and SSE (D9)

- Step 10 is limited to the console's `client-go` collector and scoped clients.
  The collector uses the existing `lab-ops-observer` identity for Deployments,
  ReplicaSets, Pods and Warning events. It correlates by owner UID and exposes
  bounded event summaries. Native clients use the owned cluster's dedicated
  kubeconfig and UID, loopback port forwards, and the existing kagent task,
  executor and witness endpoints.
- `cmd/lab-console` and `internal/labconsole` replace `MakeBackend` and the
  shell collectors at console runtime. The console serializes its typed
  actions, preserves the independent authorization boundary, binds decisions
  to the exact native task and proposal, and records an unconfirmed delivery
  before requesting authorization. HITL success proof requires the signed
  witness verdict and matching before/after evidence. The prior CLI reference
  commands remain callable explicitly.
- Authenticated same-origin `/api/events` publishes one shared snapshot to
  connected browsers. `app.js` uses `EventSource`. Reconnecting clients receive
  the latest snapshot and expired or revoked sessions receive no further state.
  Action routes retain their CSRF header and review checks.
- Module gate **PASS**. `make verify` passed formatting, vet, unit and parity
  tests, `envtest`, build, schema checks and 233 mutations. Native tests covered
  a real SPDY loopback tunnel against a test server, ownership and evidence
  projection, redirect refusal, exact native task/proposal binding and the
  projected repair fixture. The three new native mutations were caught.
- Lab offline gate **PASS**. All 13 targets from Step 9b passed, including the
  console SSE snapshot, reconnect and origin checks. `make operator-ui-build`
  produced the macOS arm64 launcher. `node --check executor/operatorui/web/app.js`
  passed.
- **NOT PROVEN**. The native console cut-over and browser workflow against the
  live kind lab were outside this offline checkpoint.

### Step 12: Lab reconciliation UI (D9)

- The existing loopback operator listener on each executor serves a private
  reconciliation action. Its `/state` projects open blocks in `UNKNOWN` or
  `UNVERIFIED` independently of the recent ledger window. The authenticated
  operator is the configured lab reconciler. The owning executor invokes
  `CollectEvidence` and `Acknowledge` in-process against its ledger.
- The Operations view displays **Before**, **Intended** and **Actual**, the
  witness identity and key, observation and expiry, and the engine's
  suggestion. The operator chooses a classification, enters a note and
  confirms the specific operation, attestation and digest. The browser
  displays block clearance only after a `COMPLETED` receipt.
- Module gate **PASS**. `make verify` passed formatting, vet, unit and parity
  tests, `envtest`, build, schema checks and 235 mutations. Both new mutants
  failed after dropping the acknowledgement digest or replacing the static
  operator with the agent principal.
- Lab offline gate **PASS**. All 13 targets from Step 11 passed after the final
  form label edit. `make operator-ui-build` and `node --check
  executor/operatorui/web/app.js` passed. Targeted tests covered the console
  authorization boundary, the HITL attestation binding and replay refusal,
  and expired HOTL evidence and continued mandate suspension.
- Live **PASS** in the Kind lab with the recorded `kube-system` UID checked
  before writes. An independently approved disposable Deployment scale from
  1 to 2 reached `UNVERIFIED` while the HITL witness was paused. After restoring
  the witness, Chromium displayed 1 / 2 / 2 for Before / Intended / Actual.
  A false digest returned HTTP 409 and preserved the block. The browser
  required explicit confirmation, then returned a `COMPLETED` receipt for the
  exact attestation. The ledger recorded `RECONCILED` with one original write
  intent and a consumed grant. Kubernetes spec and generation were identical
  before and after the acknowledgement. The witness was Ready and the fixture
  was removed after matching its UID.
- Fixed during verification. The HOTL test now uses the fake writer's
  uncertainty hook for evictions. The first browser run found an ambiguous
  implicit label for the classification selector. Explicit label associations
  passed the repeat browser run and the lab gate.
- **NOT PROVEN live**. Reconciliation of a live `UNKNOWN` operation and a live
  HOTL suspension were covered by offline tests only.

### Step 19: Parity, evidence and retirement

- Scope confirmed by the operator. Keep separate HITL and HOTL ledgers with
  shared target coordination. Use the native mandate form for operator
  decisions. Complete the owned Kind-lab checkpoint and retain the
  [platform adoption draft](STEP-19-PROMOTION.md).
- **PASS, module gate.** `make verify` completed with 239 mutations killed,
  `envtest`, format, vet, unit and parity tests, build, schema and store checks.
  The final console recovery change also passed `make fmt-check vet test
  envtest build store-check spec-lint`. Two stale mutation patterns failed
  on the first run and were re-armed against the refactored guards.
- **PASS, lab offline gate.** All 13 targets from Step 12 passed after
  retirement. The historical HITL bindings and diagnostic scope checks in
  `bash tests/operator-hitl.sh` and the JavaScript syntax check also passed.
- **PASS, independent authority and reconciliation.** The two lab executors
  reserve targets on the shared PVC and keep their private ledgers. A disposable
  drill dropped a successful response to one real eviction. The operation
  became `UNKNOWN` and the mandate was suspended. HITL was refused after the
  restart before claiming authority. The console displayed the signed Before,
  Intended and Actual values, refused a wrong digest, and required confirmation.
  Acknowledgement changed no workload state and kept the mandate suspended.
  A fresh HITL grant succeeded after clearance.
- **PASS, HITL parity.** Browser approval led to witness-verified scale, and
  browser rejection left the fixture unchanged. `make boundary-drills`
  refused missing or invalid authority and stale or out-of-scope requests.
  The witness also verified image change, rollout restore, Ingress backend
  change and restoration. An immediate Ingress reversal was refused during
  shared-block publication. A fresh reversal after publication was verified.
- **PASS, HOTL parity.** `make repair-boundary-drills` and
  `make repair-positive-control` covered caller and scope boundaries, stop,
  expiry and witness-verified eviction. `make single-use-drill` observed
  the second fault unchanged across an interval and the original use count
  stayed at one. A bounded rollback restored the pinned template with two
  updated, Ready replicas. `make verify-repair-evidence EXPECT=verified`
  accepted the signed repair receipts. After retirement, a fixed native
  report passed `make verify-final-report` exactly and rejected all seven
  `make test-report-mutation` variants. A fresh mandate no longer inherits a
  historical repair claim from a prior mandate.
- **PASS, native mandate replacement.** The browser received an authenticated
  SSE snapshot. Leaving the review unconfirmed created no mandate. The form
  recorded a two-minute, single-use eviction mandate and a one-hour
  rollback mandate with a maximum of three uses. Scheduler start and stop
  were checked. The healthy target generated no authorized write. The old
  model had offered the menu as prose instead of calling `ask_user`; the
  operator chose the native form to replace that path.
- **PASS, runtime boundaries and retirement.** Live checks confirmed separate
  reader, writer and witness ServiceAccounts in each tier. The post-retirement
  permission matrix, isolation and scoped diagnosis checks passed. The
  retired Agent and its Deployment and Service were removed from the owned
  cluster. The built image refused the four old executor and verifier modes.
  The shell-backed console and Operations entry points were removed. The
  diagnostic provider, runtime gateway, reporting trigger and historical
  evidence readers remain available.
- Recovered during live verification. A cold Kind start initially left
  incorrect Cilium identities for DNS and two kagent workloads. Rolling their
  Pods restored the existing policies and the isolation probe passed. A
  30-second lookup of a lost native task had delayed snapshots and blocked
  new HITL work. Task history lookups now have a short deadline. A missing
  previous task can be replaced only with a sent decision and its exact
  terminal result in the independent ledger. The HITL browser approve and
  reject tests passed after recovery. The first rollout also hit an SSA
  image-annotation conflict. The lab recovery transferred only that field.
  The kagent controller recreated dependents during foreground Agent
  deletion. The retirement released that Agent's foreground finalizer using
  its recorded UID, and verified the Agent, Deployment and Service were gone.
- The final owned lab has a suspended scheduler, zero active test mandates,
  two Ready repair replicas and the original `healthy` Ingress backend.
  The existing admission controller was left as found. The lab workload
  admission policy is absent. Platform adoption and its deployment controls
  remain **NOT PROVEN** under the lab-only scope.

### Lab follow-up: resource diagnostics and canary Ingress

- **PASS, offline gates.** Module formatting, vet, unit and parity tests,
  `envtest`, build, store and schema checks passed. All 243 module mutations
  failed as expected. The lab offline regression gate passed.
- **PASS, lab rollout and diagnosis.** `make hitl-install` passed isolation
  and RBAC checks after the installer reclaimed one manually managed image
  annotation on `lab-reader`. The owned Kind lab's `kube-system` UID was
  checked. The browser's resource inspection matched Kubernetes reads for a
  Deployment-owned ReplicaSet, a disposable DaemonSet, a Service with
  EndpointSlices, and the canary Ingress. The live agent MCP catalog exposed
  all four kinds and returned the DaemonSet evidence.
- **PASS, Ingress authorization.** An execution without approval returned
  `PERMISSION_REQUIRED`. The executor supplied the exact proposal-bound
  approval command, and the ledger and independent observations showed zero
  grants, zero write intents, and unchanged Ingress state. Browser approval
  of a fresh proposal consumed one exact grant and recorded one write.
  `make verify-evidence` confirmed the separate signed witness's `SATISFIED`
  verdict for the `healthy` to `healthy-alt` change. This checks the
  Kubernetes route configuration. End-to-end traffic delivery was outside
  the drill. A fresh one-time approval restored `healthy` with separate
  verification. The disposable DaemonSet was removed with a UID precondition.
