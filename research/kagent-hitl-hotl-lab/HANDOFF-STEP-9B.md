# Handoff: OK-236 Step 9b (HOTL executor cut-over)

Archived after completion. See the [Step 9b log](PRODUCTIZATION-WORKFLOW.md#step-9b-hotl-executor-cut-over-d10-d11)
for the final verification results and remaining evidence gaps.

Written 2026-12-10 when the session ended. The next agent continues from here.
Read first: [PRODUCTIZATION-WORKFLOW.md](PRODUCTIZATION-WORKFLOW.md) (rules,
offline gate, D9–D11, Step 9a log as the model for the 9b log).

## Binding rules (unchanged)

- One step per go-ahead. At the end of a step: offline gate green, commit,
  tag `ok236-prod/step-09b`, step log in the workflow, a **German**
  PASS / FAIL / NOT PROVEN report to the human, then stop and wait.
- Artifacts in English. Never claim "verified" without running it.
- Keep `research/kagent-hitl-hotl-lab/` (old binary, old tests) until parity.
- No bash/make at runtime in product binaries.
- Never touch non-lab clusters or modify `~/.kube/config`. Live checks only on
  the lab context: `kubectl --kubeconfig .runtime/kubeconfig --context
  kind-ok-hitl-hotl-lab` (run from this directory). Before writing, check that
  the `kube-system` namespace UID equals `cluster_uid` in
  `.runtime/owner.json` (`e076e11c-2f52-4b2c-bd94-c9eabae228d3`).
  Workloads in that lab cluster are expendable (the human said so).
- Security invariants: LLM/UI prompts are never authorization; independent
  PEP; TOCTOU safety; fail closed on UNKNOWN/UNVERIFIED; least privilege.
- No rebase (D7). Kyverno stays absent. D9 lean path: no OIDC/mTLS/Helm/CI.
- Git: this worktree's `.git` points into a sandbox path. Use
  `export GIT_DIR=/Users/gawenda/temp/kubernauts/ok/openkubes/.git/worktrees/openkubes-ok-236 GIT_WORK_TREE=/Users/gawenda/temp/kubernauts/ok/openkubes-ok-236`.
  Branch `feat/ok-236-productize-control-plane`, last commit `11616be` (9a).
  Commit trailer used so far: `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`
  (use your own attribution).
- Go only in the pinned builder with `--network none` (see the module
  Makefile; `make verify` in `research/ok-control-plane`).

## Design (D11, the human's choice)

The repair executor `lab-repair-executor` runs `ok-control-plane lab
hotl-executor` (engine image `ok-control-plane:lab`). Every 5 s it sweeps expired
records, runs `Engine.RunDetectors` (each ACTIVE mandate is checked once per
`min_interval`) and asks the witness to verify pending operations
(`VerifyPending`). A human grants mandates via the operator API on
`127.0.0.1:9090` (`/grant`, `/revoke`, `/stop`, `/state`); `/state` is the old
repair ledger shape projected from the SQLite store (`engine`,
`verifications`, mandate `status`/`binding` added). The agent `lab-hotl` sees
only `inspect_repair` (read-only, scoped to deployments with an ACTIVE
mandate). `lab-repair-verifier` runs `lab witness --key-id
lab-repair-verifier-1`: it signs verdicts on 8081 and serves the operator's
unsigned `/observe` on `127.0.0.1:9090`. The trigger and the CronJob keep the
old binary and only ask the agent for a report.

## Done (uncommitted in the work tree)

Module `research/ok-control-plane`:
- `internal/labcompat/repair.go` (new): `RepairObserver` (old observation
  shape and error codes), `Binding`, GET `/observe` handler.
- `internal/labcompat/hotl.go` (new): `HOTL` (grant/revoke/stop/state admin,
  `/mcp` with `inspect_repair` only, `Inspect`, projection `projectRepair`,
  `Loop`, shared `VerifyPending`).
- `internal/labcompat/hotl_test.go` (new): 13 tests incl. detector repair end
  to end, agent tool refusal, grant refusals, review changed before/during
  grant, stop/revoke, single use, supersede, parallel limit, detector refusal,
  allow_restore → restore mandate, missing replica, observer. With
  `OK236_REPAIR_LEDGER_OUT=<file>`, `TestDetectorRepairsUnderMandate` exports
  its projected ledger (source of the lab fixture below).
- `internal/store/view.go`: `ViewQuery.Mandates` (mandates + their own events).
- `internal/engine/kube.go`: exported `SafePodSpec`.
- `cmd/ok-control-plane/lab.go`: executor generalized to tiers `hitl`/`hotl`,
  new `lab hotl-executor`; witness gets `--fixture-image`.
- `internal/labcompat/fake_test.go`, `hitl.go`, `hitl_test.go`: fake supports
  `evict`; `HITL.VerifyOnce` uses `VerifyPending`.
- `tests/go-mutations.sh`: +31 mutants (29 HOTL tier incl. "grant TTL below
  60 s", 2 store view). All 31 were run in subsets and killed (the TTL-floor
  mutant was added last and has not been run yet).

Lab `research/kagent-hitl-hotl-lab`:
- `scripts/hotl.jq` rewritten (engine image for executor and verifier, keys,
  policy ConfigMap `lab-repair-policy`, PVC `repair-ledger` reused; the old
  JSON ledger stays there as archive).
- `scripts/phase5.sh`: `hotl_install` builds/loads the engine image, generates
  repair witness keys with `lab keygen` into `.runtime/repair-keys`;
  `hotl_report_refresh` only refreshes the trigger; `mandate_grant` now keeps
  the refusal body and returns curl's status.
- `manifests/hotl-read-rbac.yaml`: PDB `list`; witness cluster-identity binding
  for `lab-repair-verifier`.
- `manifests/hotl-agent.yaml`: report-only prompt, tool `inspect_repair` only.
- `executor/repair_server.go`: report-only tick prompt.
  `executor/hotl_json.go` (+test, +1 gateway mutation): the model gateway
  constrains the final turn of the read-only agent (`HEALTHY`,
  `REPAIR_PENDING`, `APPLIED_UNVERIFIED`, `DENIED`).
- `scripts/verify-repair.jq` rewritten for detector evidence (detector client,
  SATISFIED verdict by `lab-repair-verifier` key `lab-repair-verifier-1`,
  intents = uses, limits, readback; revoked mode).
  New `tests/verify-repair-evidence.sh` + `tests/fixtures/repair-ledger-verified.json`,
  target `make test-verify-repair` (17 rejections + revoked mode, PASS).
- `scripts/phase7-repair-drills.sh` rewritten (auth 401s, tool list, grant
  refusals, scope, refused write tools, stop, expiry, positive control).
  `scripts/phase6.sh` `single_use_drill` rewritten (exhausted mandate, second
  fault unrepaired across a full interval).
- `scripts/operator-ui.sh`, `executor/operatorui/server.go`,
  `executor/operatorui/web/app.js`: grant TTL floor 60 s; restore wording.
- `PRODUCTIZATION-WORKFLOW.md`: D11, 9b status row.

## Live results so far (lab cluster, UID verified)

- `make hotl-install` PASS (after deleting the old `repair-once` and the three
  old `lab-repair-*` Deployments, which had field-manager conflicts from
  earlier `kubectl edit/patch`; PVC kept). Isolation probes PASS, rights
  matrix before/after PASS (843 lines).
- `make repair-positive-control` PASS: single-use grant, fault, detector
  evicted at the next due interval, witness NOT_SATISFIED then SATISFIED
  (≈3 s), operation VERIFIED, mandate EXHAUSTED, `verify-repair` PASS.
  Note: the pod was detected via `crash-loop`, not `fixture-exit-code`.
- `make single-use-drill` PASS.
- `make repair-boundary-drills`: PASS up to and including the stop drill; the
  expiry drill then FAILED because the store requires TTL ≥ 60 s. Fixed in
  code (grant TTL floor 60 s, drill uses TTL 60 and faults after expiry), but
  **the image has not been rebuilt/reinstalled and the drills not rerun**.
- The last `make hotl-install` + drills rerun was cancelled when the session
  ended. A background `make verify` started before the last edits was cut off;
  its result does not count.

## Remaining checklist for 9b

1. Module gate: in `research/ok-control-plane` run `make verify` (unit, parity,
   envtest if included, full mutation). Fix any survivor.
2. Lab offline gate (all rows of the workflow's gate table plus the new
   `make test-verify-repair`): `make test-executor test-executor-mutation
   test-repair-mutation test-hotl-json-mutation test-operator-ui-mutation
   test-model-eval-mutation test-cloud-model-mutation lint test test-mutation
   test-local-workflow test-local-workflow-mutation test-verify-repair`.
   Check that `test-operator-ui-mutation` and `executor/operatorui` tests still
   pass after the TTL floor change.
3. Live (lab only, check UID first): `make hotl-install` (rebuilds the engine
   image), make sure `repair-once` is healthy (`kubectl rollout restart
   deployment/repair-once -n kagent-lab` if faulted), then
   `make repair-boundary-drills` (≈4 min, ends with a positive control),
   `make single-use-drill` right after it (needs the exhausted single-use
   mandate with ≥100 s TTL left), and a console check (`make local-ui`:
   grant from the console, `/api/state`, proof_repair, revoke).
   Optional: one periodic agent report via `make hotl-tick` (NOT PROVEN so far).
4. Docs: README 9b section in `research/ok-control-plane/README.md`,
   `spec/engine.md` (lab HOTL tier like the 9a §9 text), lab README where it
   describes the agent executing repairs, and the workflow's 9b step log in the
   9a style (behavior changes: D11 items above, `mandate_grant` exit status,
   inspect scope to mandated deployments, `fault_exit_23` may be false when the
   detector saw a crash loop first).
5. NOT PROVEN items to list in the report: end-to-end periodic report through
   the native agent and model; restore mandate (`allow_restore`) live; reader
   and writer still share the `lab-repair-executor` identity; no envtest for
   labcompat.
6. Commit, tag `ok236-prod/step-09b`, mark 9b ✅ in the workflow, German
   report, stop and wait for the human.
