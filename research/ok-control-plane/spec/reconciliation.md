# `UNKNOWN` / `UNVERIFIED` reconciliation (v1alpha1)

Implements ADR-Platform-036 §8–§9 and ADR-Platform-034 §12 recovery semantics.

## State machines

```mermaid
stateDiagram-v2
    [*] --> EXECUTING: claim (authority consumed, block opened)
    EXECUTING --> NOT_SUBMITTED: expired after claim / dial error
    EXECUTING --> REFUSED: definitive 4xx
    EXECUTING --> APPLIED_UNVERIFIED: 2xx
    EXECUTING --> UNKNOWN: 5xx, timeout, crash
    APPLIED_UNVERIFIED --> VERIFIED: signed attestation satisfies expectation
    APPLIED_UNVERIFIED --> UNVERIFIED: verification deadline
    UNKNOWN --> RECONCILED: human acknowledgement with fresh attestation
    UNVERIFIED --> RECONCILED: human acknowledgement with fresh attestation
    NOT_SUBMITTED --> [*]
    REFUSED --> [*]
    VERIFIED --> [*]
    RECONCILED --> [*]
```

| Operation status | Block on target | Mandate (if any) |
|---|---|---|
| `EXECUTING` | open | use counted |
| `NOT_SUBMITTED`, `REFUSED` | cleared (`outcome`) | use stays counted |
| `APPLIED_UNVERIFIED` | open | unchanged |
| `VERIFIED` | cleared (`verification`) | unchanged |
| `UNKNOWN`, `UNVERIFIED` | open | **SUSPENDED** |
| `RECONCILED` | cleared (`reconciliation`) | stays SUSPENDED; a new mandate is needed |

The store enforces the transitions (`store/0001_init.sqlite.sql`, trigger
`operations_status_transition`); `store/smoke-test.sh` proves illegal ones are refused.

## Workflow

1. **Inspect.** The console lists open blocks with their operation, proposal and
   review artifact. Anyone with `viewer` can see them.
2. **Collect evidence.** A principal with `reconciler` calls
   `POST /v1/operations/{id}/reconciliation/evidence`. The control plane asks the
   witness to observe `plugin.ObservationSpec(plan)` and stores the signed
   attestation (`purpose = reconciliation`). Nothing is mutated.
3. **Compare.** The response and the console show side by side:
   - **before**: the proposal's pinned before-state;
   - **intended**: the plan's expected post-state;
   - **actual**: the attested observation, with its witness identity, key ID and
     time;
   - **suggested classification** from `plugin.Suggest`:

   | Suggestion | Evidence rule |
   |---|---|
   | `MATCHES_INTENDED` | the `ops.openkubes.io/transition-id` annotation equals this operation's transition ID, or (objects without annotation support) the expected post-state holds and the before-state does not |
   | `MATCHES_BEFORE` | the target's UID and pinned fields equal the before-state and the annotation is absent or older |
   | `DIVERGED` | neither; another writer changed the target |
   | `TARGET_GONE` | the target object no longer exists (or has a different UID) |

4. **Acknowledge.** The reconciler submits
   `POST /v1/operations/{id}/reconciliation` with `attestation_id`, the
   attestation's `payload_digest`, a `classification` (any of the four; it may
   differ from the suggestion) and a non-empty `note`. The control plane requires:
   - the attestation belongs to this operation, has a valid signature, and was
     observed after `operations.claimed_at` and within
     `policy.witness.reconciliationMaxAgeSeconds` of the acknowledgement;
   - the caller holds `reconciler`, and is authenticated by OIDC (or dev mode in a
     lab policy);
   - in production, a second distinct reconciler approves the same
     `binding_digest` (`POST /v1/reconciliations/{id}/decisions`).
5. **Close.** In one transaction: the reconciliation becomes `COMPLETED`, the
   operation becomes `RECONCILED`, the block is cleared
   (`cleared_by = reconciliation`), and events are appended.

## What reconciliation never does

- It never re-submits, retries or compensates the original request.
- It never restores consumed authority or resumes a suspended mandate.
- It never accepts an attestation older than the claim, an unsigned one, or one from
  an unknown key.
- It never clears a block without a recorded human decision.

When the classification is `MATCHES_BEFORE` and the change is still wanted, the
operator creates a **new** proposal from current live state.

## Implementation notes (Step 8)

Step 8 implements the workflow in the engine (`internal/engine/reconcile.go`,
`suggest.go`). Step 12 uses the lab executors' existing authenticated loopback
operator listener. Each executor calls `CollectEvidence` and `Acknowledge`
in-process against its own ledger. This lab bridge serves the static dev
reconciler and the existing one-person lab quorum. The endpoints above remain
the contract for a future public API, including further reconciler decisions.

- **Caller.** All three require an issuer and subject, `auth_method` `oidc` (or
  `dev` only when the policy's `environment` is `lab`) and the `reconciler` role
  (`ROLE_REQUIRED`, `UNAUTHENTICATED`). Roles are set by whoever authenticated
  the caller; without OIDC (D9) that is the console's static configuration.
  `Decide` refuses `subject_type = reconciliation`, so the role check cannot be
  bypassed through the generic decision path.
- **Evidence** is signed by the witness and checked by the same rules as
  verification (signature with a configured key, cluster, target, purpose
  `reconciliation`, observed after the claim and not older than 60 s) before it
  is recorded. A rejected observation is recorded only as a `WITNESS_REJECTED`
  event. The response carries the comparison rows (`field`, `before`,
  `intended`, `actual`) and `expires_at` (observation time plus
  `reconciliationMaxAgeSeconds`).
- **Suggestion.** `MATCHES_INTENDED` needs this operation's transition
  annotation *and* the intended value; the annotation with another value is
  `DIVERGED` (changed afterwards). `MATCHES_BEFORE` needs the before value and,
  for Deployments, the pinned `metadata.generation`. The same change made by
  another writer (no annotation) is `DIVERGED`. Eviction has no annotation: the
  Deployment's UID and spec digest must equal the pins, then the evicted Pod's
  UID absent is `MATCHES_INTENDED`, present is `MATCHES_BEFORE`.
- **Acknowledgement** names the attestation and its payload digest
  (`DIGEST_MISMATCH` otherwise); the attestation must be reconciliation evidence
  for this operation (`ATTESTATION_INVALID`), and the note is 1–2000 bytes. The
  suggestion stored with the reconciliation is recomputed from the recorded
  attestation, never taken from the caller. The request is recorded as the
  requester's approval of the binding digest; with
  `approvals.reconciliation.required` 1 (lab) it completes at once, otherwise it
  stays `PENDING_APPROVAL` for further distinct reconcilers. An identical
  acknowledgement (same binding digest) is refused.
- **Decisions.** Each principal decides a subject once (`DECISION_STATE`). A
  `reject` needs a reason and closes the reconciliation as `REJECTED`; the block
  stays, and a new acknowledgement on fresh or still-valid evidence can complete.
- Nothing in this path writes to the cluster: the tests assert that the write
  count does not change, the authorization stays `CONSUMED` and a suspended
  mandate stays `SUSPENDED`.

## Local operator workflow (Step 12)

The console lists `UNKNOWN` and `UNVERIFIED` operations with open blocks from
both lab executors. The operator selects the operation, collects signed
evidence and compares the plugin's **Before**, **Intended** and **Actual**
values. The comparison displays the witness, verification key ID, and
observation and expiry times. Its suggestion is advisory.

The operator selects a classification and supplies a note, then confirms the
review dialog. The browser action is authenticated and CSRF-checked. The
console sends the operation ID, attestation ID, payload digest, classification
and note to the selected executor's private operator listener. The engine
rechecks the binding and freshness in the store. The console displays a
cleared block after a `COMPLETED` receipt and refreshes the ledger state.
