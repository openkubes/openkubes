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
