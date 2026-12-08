# Implemented authorization records and evidence

These are the current lab formats, distinct from the original illustrative
proposal in AUTHORIZATION-DESIGN.md. Use the operator Make commands; do not edit
ledger files. Fragments below use placeholders and are not issued authority.

> **Current-code note (2026-12-08).** Repair mandates are no longer limited to
> `repair-once`: `name_pattern` is `^<deployment>-[a-z0-9]+-[a-z0-9]+$`, and records
> also carry `deployment_name`, `allow_restore` and `revoked_at`. Operations have a
> `restore` variant and the statuses `REFUSED`, `NOT_SUBMITTED` and `DENIED`; HITL
> proposals can end `EXPIRED_BEFORE_SUBMIT`. The "UNKNOWN blocks later mutation" rule
> below applies to repair only: a HITL `UNKNOWN` blocks nothing (audit S2). See
> [ADR-AUDIT.md](ADR-AUDIT.md) L-9, L-11.

## Critical-change approval

The HITL ledger has schema `ok236.authorization/v1`, a cluster UID and maps of
`proposals`, `grants` and timestamped `events`. A proposal records client/risk,
exact `change`, `before` UID/resourceVersion/generation/value/spec digest, exact
JSON Patch, digest, creation/expiry and final status/reason. Scope lives in that
immutable proposal; an approval references it:

```yaml
id: <approval-id>
proposal_id: <exact-proposal-id>
digest: <exact-proposal-sha256>
issuer_key_id: local-operator
mode: one-time
issued_at: <UTC timestamp>
expires_at: <UTC timestamp; at most 120 seconds>
revoked: false
consumed: false
```

Rejection stores a final reason on the proposal. Approval consumption and an
authorized intent are durable before API submission. `APPLIED_NOT_VERIFIED`
means only acknowledgement; the independent verifier's before/after exports and
`verify-evidence` receipt establish the effect separately. The HITL ledger does
not automatically transition to the repair engine's `VERIFIED` state.

## Repair mandate and concrete operation

The separate repair ledger has schema `ok236.repair-authorization/v1`, cluster
UID, `stopped`, `current_mandate_id`, `last_submission_at`, mandate/operation maps
and timestamped events. The cluster binding is inherited by its records.

```yaml
id: <mandate-id>
mode: standing
action: evict_unhealthy_owned_pod
namespace: kagent-lab
name_pattern: '^repair-once-[a-z0-9]+-[a-z0-9]+$'
owner_deployment_uid: <pinned-owner-uid>
spec_digest: <desired-deployment-spec-sha256>
template_digest: <pod-template-sha256>
pdb_uid: <pinned-pdb-uid>
pdb_digest: <pdb-spec-sha256>
issuer_key_id: local-repair-operator
issued_at: <UTC timestamp>
expires_at: <same issuance instant plus at most one hour>
revoked: false
max_uses: 3
uses: 0
min_interval_seconds: 60
```

The action fixes verb `create`, resource `pods/eviction`, namespace and safe
fixture semantics in code. Those are not arbitrary user-supplied API options.
Single-use repair keeps `mode: standing` and sets `max_uses: 1`; it does not
authorize either critical-change tool. New grants supersede previous ones.
`hotl-stop` durably revokes every mandate before suspending the scheduler.

Inspection exposes `operation_id` and `digest`, concrete target, observed state
and expiry. It grants nothing. Internally each operation stores client/cluster,
action/namespace, mandate ID, immutable before-state/target, proposal digest and
status. At final execution, fresh ownership/health/version are checked again and
the exact submitted body is recorded:

```yaml
apiVersion: policy/v1
kind: Eviction
metadata: {name: <exact-pod-name>, namespace: kagent-lab}
deleteOptions:
  preconditions:
    uid: <exact-pod-uid>
    resourceVersion: <freshly-observed-resource-version>
```

`submission_target`, `eviction_request` and `request_digest` preserve the actual
request even if crash-loop status churn changed resourceVersion after proposal.
The request digest binds cluster, mandate, proposal digest and request body using
the implemented Go JSON serialization; it is not a claim of an interoperable
RFC canonicalization standard. Independently recomputing exported digests is an
additional consistency check, not a signature or proof against a compromised
executor.

Before submitting, the executor reserves a use and records `AUTHORIZED_INTENT`
with identity, IDs, timestamp and both digests. It then records `EXECUTION_RESULT`.
A separate read-only identity must observe the old UID absent, the other healthy
UID preserved, two Ready Pods and unchanged desired generation/spec/template/PDB
pins before an `INDEPENDENT_READBACK` event and `VERIFIED` status are recorded.
The witness includes identity, cluster, observation time and actual snapshot.

## Failure and trust limits

Healthy inspections and pre-submit denials consume no use. A durably reserved
use remains consumed after a refusal, cancellation, timeout or ambiguous result.
UNKNOWN, unfinished or unverified repair blocks later mutation, including under
a fresh grant. Restart turns an unfinished EXECUTING record into UNKNOWN.
Revocation cannot undo a Kubernetes call already submitted; it serializes with
final authorization/submission and can interrupt preparation before that check.

Each tier uses a single writer, OS file lock, atomic replacement and file/directory
fsync on its own PVC. Storage/capacity errors fail closed. HITL bounds are 256
proposals / 4096 events; repair bounds are 256 operations / 64 mandates / 4096
events. No retention or automatic recovery/pruning service is implemented.
Credentials are separate per role and unavailable to the model's admin surface.
Issuer identity is a local authenticated key ID, not production human IAM.

Raw ledger/session/task/observation files and screenshots remain outside Git,
located through `.runtime/evidence-dir`. Public STATUS.md contains sanitized
findings with version/source links. Neither the private JSON ledger nor its
export is tamper-proof or independently signed.
