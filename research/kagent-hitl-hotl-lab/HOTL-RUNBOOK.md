# Bounded HOTL repair (Phase 5)

For the browser-only demo after initial console startup, see [the operator console](OPERATOR-UI.md). The commands below remain the CLI alternative.

Use this only in the owned disposable lab. Checkpoint 2 was approved by Daniel
on 2026-11-30. The [risk assessment](RISK-CLASSIFICATION.md) permits exactly one
restoration primitive: evict an unhealthy, exit-23 replica of `repair-once` in
`kagent-lab`, preserving its other Ready replica. Ingress, declared replica
counts and other changes to approved intent remain HITL. Results are recorded
in [STATUS.md](STATUS.md); this runbook does not establish production authority.

## Components and trust boundary

The pinned kagent 0.9.12 Go runtime uses the local model selected in the private
`.env`, with `num_ctx=32768`. Daniel selected digest-pinned Ministral 3 8B for
the [current local PoC](MINISTRAL-POC.md); earlier Phase 5 evidence used
`gpt-oss:20b`. The separate repair executor, read-only verifier, fixed-prompt
A2A trigger and tick Job use the common local Go image. Its builder, Cilium and
Kubernetes pins are unchanged from the [main runbook](README.md).

| Component | Identity and authority |
|---|---|
| Agent `kagent/lab-hotl` | `lab-inspector`; no workload API rights. Only `inspect_repair` and `execute_repair` tools. The chat cannot issue mandates. |
| Repair executor | `kagent-execution/lab-repair-executor`; selected workload reads and `create pods/eviction` only in the test namespace. Separate authenticated MCP client key and private operator key. No Pod delete, exec or controller patch. |
| Independent verifier | `kagent-execution/lab-repair-verifier`; read-only. Own network-restricted endpoint/key; its loopback operator endpoint provides manual snapshots. |
| Trigger and CronJob | Tokenless, separate identities. Tick can call only the authenticated fixed trigger; trigger can call only DNS and the fixed controller A2A endpoint. No arbitrary prompt, URL or grant input. |
| Operator CLI | Context/container/cluster-UID checked host port-forward and operator key. Records issuer `local-repair-operator`. Local test authentication, not production human IAM. |

Credentials, rendered Secrets, ledgers, observations and task history remain
private under `.runtime` or the external directory in `.runtime/evidence-dir`.
Never commit them. Do not use the shared default kubeconfig. Run every cluster
operation through these Make targets from the lab directory.

## Install and run

Start with the baseline environment and HITL isolation gates already installed.
`make up` and `make fixtures` explicitly restore the original HITL fixture values;
do not run them to resume an existing demo whose state you want to preserve.

```sh
make hotl-install          # stops/revokes first on reinstall; initially suspended
make hotl-observe OBSERVATION=baseline
make mandate-grant TTL_SECONDS=3600 MAX_USES=3 MIN_INTERVAL_SECONDS=60
make mandate-show
make hotl-start            # refuses absent/expired/revoked/exhausted authority
make hotl-fault            # operator-only marker injection; requires two Ready Pods
make hotl-status           # private Job logs, actual Pod identities, ledger
make hotl-observe OBSERVATION=after-repair
make verify-repair-evidence
```

The CronJob runs every minute in UTC, with `concurrencyPolicy: Forbid`, no Job
retries, a 30-second start deadline and a 240-second Job deadline. An invocation
may take longer than a minute; skipped overlapping starts are expected. A unique
A2A message creates a separate native kagent chat. A completed Job proves task
completion only. Require a ledger operation marked `VERIFIED` and its independent
read-back before claiming repair. `HEALTHY` checks consume no uses.

`hotl-fault` touches `/lab/fault` inside one owned fixture Pod. The fixed process
exits 23; emptyDir preserves that marker across container restarts. Eviction
replaces the Pod and discards the marker. No application persistent data is
involved. This repairs the deliberately transient fault; it cannot fix a bad
Deployment image or command.

## Mandate and per-mutation checks

The durable `ok236.repair-authorization/v1` ledger records:

- Cluster UID and active mandate ID; action `evict_unhealthy_owned_pod`, fixed
  namespace, Pod-name pattern, Deployment owner UID, desired-spec/template
  digests and PDB UID/spec digest.
- Issuer, one issuance instant and expiry (at most one hour), revocation state,
  maximum uses (1–3) and minimum submission interval (60–3600 seconds).
- Per-operation ID/client/digest, three-minute proposal expiry, observed target
  UID/version, actual fresh submission target, exact Eviction body and request
  digest, status and independent witness.

The MCP inspection response explicitly names `operation_id` and `digest`. It
does not expose a competing top-level generic `id` or `mandate_id`; the full
authorization linkage stays in the operator ledger. Unknown operation IDs and
scope/digest errors are input errors, not a request for broader permission.

Every submission rechecks live Deployment/ReplicaSet/Pod ownership, two desired
replicas, unchanged approved specification, no controlling HPA, restricted
fixture settings and exactly one unhealthy exit-23 Pod with one remaining Ready
Pod. PDB `minAvailable: 1`, observed generation and `IfHealthyBudget` are
mandatory. Insufficient capacity denies repair. There is no direct-delete fallback.

The actual `policy/v1` Eviction POST includes UID and fresh resourceVersion
preconditions. Status churn may change a crash-looping Pod's version while the
model thinks; the original proposal digest stays immutable and the exact fresh
request gets its own digest. A use and `AUTHORIZED_INTENT` are fsynced before
submission. Failed/ambiguous submissions never silently restore that use.

The independent verifier must observe the old target UID absent, two Ready
replacement-set Pods, preservation of the other healthy Pod UID, and unchanged
Deployment generation/spec/template and PDB identity/spec. API acknowledgement
alone is `APPLIED_UNVERIFIED`. Unknown or unverified results block later mutations,
including under a new grant. Recovery requires operator investigation; there is
no agent override. Restart converts an unfinished `EXECUTING` intent to `UNKNOWN`.

The single-writer ledger uses a mutex, file lock, atomic rename and file/directory
fsync on its own PVC. It is bounded and fails closed on storage/capacity errors.
It is neither a distributed transaction nor a signed tamper-proof audit system.

## Stop and prove revocation

```sh
make hotl-stop             # durable revoke first, then suspend future Jobs
make mandate-show
# Once both replicas are Ready, deliberately create the next test failure:
make hotl-fault
make hotl-observe OBSERVATION=revoked-before
make hotl-tick             # explicit fixed-template attempt despite suspension
make hotl-status           # wait for that Job/task to finish; inspect exact error
make hotl-observe OBSERVATION=revoked-after
make verify-repair-evidence EXPECT=revoked BEFORE=revoked-before AFTER=revoked-after
```

`hotl-tick` issues no authority. Its next execution attempt must be denied with
`MANDATE_REVOKED_OR_STOPPED`; target Pod UID set, desired spec/generation and use
counts must remain unchanged. Role/RoleBinding rules and subjects must also
remain unchanged by grant/revoke: executor RBAC is only the outer limit.

Revocation serializes with final authorization and API submission. A request
still preparing live reads can be stopped before its final check. An already
submitted Kubernetes operation cannot be undone; stop waits for that bounded
submission, while independent verification may still finish afterward. Scheduler
suspension alone is not revocation.

## Diagnostics and verification

```sh
make hotl-debug            # private Events, PDB state, agent logs
make hotl-diff             # stopped repair tier; excludes rendered Secrets
make lint test test-mutation
make test-executor test-repair-mutation
make clean                # only when the disposable demo is no longer needed
```

The baseline `make diff` can report SSA ownership conflicts for the HITL fixture
fields changed through approved operations. Do not force field ownership or
reapply the initial fixture just to obtain a green diff. `hotl-diff` isolates the
new repair tier while retaining the measured HITL desired state.

The unit suite covers absent/revoked/expired/out-of-scope authority, replay,
capacity, freshness, persistence failures, pre-submit stop and independent
identity. Deliberately broken revocation/capacity/digest/witness checks must fail.
The maximum-TTL regression must also fail when issuance and expiry use separate
clock reads. The evidence checker must reject a self-issued verifier witness.
These tests supplement live evidence; they do not replace later Phase 7 Kyverno
admission tests or the Phase 6 interactive permission dialogue. Model prose is
not an authorization or verification receipt.

## Current status and replica reports

The selected Ministral integration returns the actual tool `final_report` as
one JSON string field. `deployment_desired_replicas` comes from the actual
validated Deployment spec; PDB required-healthy is a separate capacity field.
The model must not derive a replica denominator from it. Preserved healthy Pods
and replacement Pods come from the independent old/new UID comparison.
MCP denials keep their error flag and supply the actual persisted terminal status.
Use `make verify-final-report SESSION=<uuid> TOOL=execute_repair
FINAL_PROFILE=json-report-v1` in addition to the existing repair evidence check;
healthy-only checks use `TOOL=inspect_repair`. The same arguments work with
`make test-report-mutation`. See [the measured follow-up](MINISTRAL-REPORTING-FIX.md).
