# Engine contract (v1alpha1)

Normative for the implementation in Steps 4–9. Implements ADR-Platform-036; the
keywords MUST/MUST NOT follow RFC 2119.

## 1. Components and processes

| Process | Holds | Serves | Must not hold |
|---|---|---|---|
| `control-plane` (Policy Authority + Contract Executor) | store credentials; per-profile write ServiceAccount; witness **public** keys | normative HTTP API (`api.openapi.yaml`) | witness private key; OIDC client secret |
| `witness` | read-only ServiceAccount; witness **private** signing key | `POST /v1/observations` (mTLS, executor and console identities only) | any write RBAC; store write access |
| `diagnostics` (ADR-021 provider) | read-only ServiceAccount incl. `pods/log`, `events` | ADR-021 API | write RBAC; store access |
| `agent-adapter` | agent-facing MCP; a control-plane client credential limited to `proposer:agent` | MCP tools derived from the Candidate Proposal and diagnostics contracts | any Kubernetes RBAC; decision, mandate or reconciliation access |
| `console` (BFF) | OIDC client; user sessions | browser UI, SSE | Kubernetes RBAC; executor or witness keys |

One `control-plane` replica per execution profile is active at a time (store lease,
see `store.md`). The lab keeps two execution profiles (`hitl`, `hotl`) to preserve
its identity separation; production may run one profile per policy.

## 2. Canonicalization profile `ok-jcs-v1`

- All digests are `sha256` over RFC 8785 (JCS) canonical JSON, lowercase hex.
- JSON input is decoded strictly: unknown fields, duplicate keys, trailing data,
  non-integer or out-of-range (|n| > 2^53−1) numbers and invalid UTF-8 are rejected.
- YAML input (policies) is decoded strictly: duplicate keys, anchors, aliases, merge
  keys and explicit tags are rejected. It is then converted to JSON and canonicalized.
- Timestamps inside digested content are RFC 3339 UTC with microseconds.
- The profile identifier is recorded on every proposal and mandate. A record is never
  re-canonicalized under a different profile (INV-035-6).

## 3. Digested objects

```text
proposal.digest = sha256(JCS({
  schema: "ok.proposal/v1", canonicalizer, cluster_uid, policy_digest, rule_name,
  action, target: {namespace, kind, name, uid}, parameters, before, request,
  expected, origin, mandate_id, created_at, expires_at }))

review_artifact = renderer(proposal content)     // deterministic, versioned
review_digest   = sha256(JCS(review_artifact))

mandate.digest  = sha256(JCS({
  schema: "ok.mandate/v1", canonicalizer, cluster_uid, policy_digest, rule_name,
  action, target: {namespace, kind, name, uid}, pins, options, ttl_seconds,
  max_uses, min_interval_seconds, created_at }))

request_digest  = sha256(JCS(request))           // exact API body/bodies
transition_id   = "ok-tx-" + proposal.id         // also the correlation annotation value

reconciliation.binding_digest = sha256(JCS({
  schema: "ok.reconciliation/v1", operation_id, attestation_id,
  attestation_payload_digest, classification, note }))
```

The **review artifact** is what the human sees: target, before and after values of
every changed field, effective defaults, live safety facts used, rollback note,
expiry, and the RCA reference. It is structured JSON. The console renders it
without adding facts. A decision binds both `proposal.digest` and `review_digest`
(INV-035-5).

## 4. Action plugin interface

```go
package engine

type Tier string // READ_ONLY, HOTL_ELIGIBLE, HITL_REQUIRED, DENIED

type Plugin interface {
	Action() string
	TierFloor() Tier   // HITL_REQUIRED, or HOTL_ELIGIBLE for HOTL-capable plugins
	HOTLCapable() bool

	// ValidateRule checks rule parameters beyond JSON Schema (policy.md P-rules).
	ValidateRule(rule policy.Rule, p *policy.Policy) error

	// Plan reads live state (read identity only) and returns the canonical
	// proposal content, or a refusal. It never mutates. Untrusted input
	// (agent intents) enters only through req.
	Plan(ctx context.Context, live LiveReader, rule policy.Rule, req Request) (Plan, error)

	// Detect runs only under an active mandate (deterministic HOTL origin).
	// It returns nil when nothing needs to be done.
	Detect(ctx context.Context, live LiveReader, rule policy.Rule, m Mandate) (*Request, error)

	// Revalidate re-reads live state at execution time and fails on any
	// difference from plan.Before or the mandate pins.
	Revalidate(ctx context.Context, live LiveReader, plan Plan, m *Mandate) error

	// Submit performs exactly one Kubernetes API call carrying server-enforced
	// preconditions and, where supported, the transition annotation.
	Submit(ctx context.Context, w Writer, plan Plan, transitionID string) error

	// ObservationSpec names the read-only objects the witness must observe.
	ObservationSpec(plan Plan) ObservationSpec

	// Satisfied decides VERIFIED from an attested observation.
	Satisfied(plan Plan, obs Observation) bool

	// Suggest classifies an attested observation for reconciliation.
	Suggest(plan Plan, obs Observation, transitionID string) Classification
}
```

Plugins are registered at compile time. There is no generic patch plugin, no
runtime plugin loading, and no plugin parameter that names an arbitrary JSON path.

## 5. Execution sequence

`T(...)` marks one store transaction.

```text
execute(op_source):                  // op_source = authorization | mandate
  T( load proposal, authority; check digests, status, expiry, revocation, uses,
     interval, open block on target, active policy digest == proposal policy digest )
  plugin.Revalidate(live)            // outside the transaction, read identity
  check expiry again
  T( re-check authority and block (state may have changed during the read);
     consume authority (authorization CONSUMED | mandate uses+1, last_submission_at);
     proposal EXECUTED; insert operation EXECUTING; open block; append events )
  check expiry again
     -> expired: T( operation NOT_SUBMITTED; clear block (cleared_by='outcome') ); stop
  err := plugin.Submit(writer, transition_id)
  T( operation REFUSED | UNKNOWN | APPLIED_UNVERIFIED (+ api_result);
     REFUSED clears the block (cleared_by='outcome'): the API server answered
       that nothing was applied;
     UNKNOWN under a mandate -> mandate SUSPENDED )
  if APPLIED_UNVERIFIED: schedule verification (asynchronous)

verify(op):                           // repeated until satisfied or deadline
  attestation := witness.Observe(plugin.ObservationSpec(plan))   // signed
  check signature, key id, witness identity, cluster, freshness > op.claimed_at
  T( insert attestation (verdict); if plugin.Satisfied -> operation VERIFIED,
     clear block (cleared_by='verification', clearing_ref=attestation.id) )
  deadline passed -> T( operation UNVERIFIED; mandate SUSPENDED if any )
```

Rules:

- Revocation and `stop` take the same store lock as the claim transaction, so a
  revocation committed before the claim always wins.
- A crash between claim and result leaves `EXECUTING`. On start, the engine converts
  every `EXECUTING` operation to `UNKNOWN` (block stays open; mandate suspended)
  before it serves requests.
- `APPLIED_UNVERIFIED` operations resume verification after restart until their
  deadline (`policy.witness.verifyTimeoutSeconds` from `result_at`).
- Nothing in this sequence ever calls `Submit` twice for one operation.

## 6. API error classification

| Observation | Status | Reason |
|---|---|---|
| connection could not be established (dial error before any byte was sent) | `NOT_SUBMITTED` | definitively not sent |
| HTTP 400, 403, 404, 409, 410, 422 | `REFUSED` | the API server answered and did not apply the request; 422 includes failed JSON Patch `test` preconditions |
| HTTP 429 from the Eviction API | `REFUSED` | disruption budget refused the eviction |
| any other 4xx | `REFUSED` | answered, not applied |
| HTTP 2xx | `APPLIED_UNVERIFIED` | acknowledged only |
| HTTP 5xx, timeout, reset, EOF after sending, context cancellation after sending | `UNKNOWN` | the request may have been applied |

A `REFUSED` or `NOT_SUBMITTED` outcome consumed its authority (one-time
authorization stays `CONSUMED`; a mandate use stays counted), because the claim
happened first. This preserves "never restore consumed authority".

## 7. HOTL detector loop

For each `ACTIVE` mandate, at most once per `min_interval_seconds`:

1. `plugin.Detect` against live state; nothing to do → record `CHECK_HEALTHY` event.
2. A request → `plugin.Plan` → proposal with `origin=detector`, `mandate_id` set,
   tier `HOTL_ELIGIBLE` → `execute(mandate)`.
3. Any refusal from Plan or Revalidate is recorded as an event and does not consume
   a use.

The loop is deterministic Go. An LLM may later summarize what happened for the
operator; that summary is never shown as status.

## 8. Agent-facing surface

The agent adapter exposes only:

- `propose_change(action, target, parameters, intent_ref?)` → proposal ID, tier,
  review summary. No digest is returned to the agent.
- `get_proposal(id)` → status rendered from the ledger.
- ADR-021 diagnostics tools.

There is no execute, approve, mandate, reconcile or stop tool. Agent credentials
addressing those control-plane endpoints receive 403 (ADR-036 acceptance criterion 2).

## 9. Lab compatibility (until Step 19)

The lab compatibility adapter serves the existing HITL MCP tools
`inspect_deployment`, `propose_change`, `execute_change` and `get_proposal`.
`execute_change` requires an existing one-time authorization. Lab action names
map to v1 names: `set_deployment_replicas` →
`scale_deployment`, `restore_deployment_rollout` → `restore_rollout`,
`evict_unhealthy_owned_pod` → `evict_unhealthy_pod`.

Implemented for the HITL tools in Step 9a (`internal/labcompat`): the lab's
`value` argument maps to the v1 parameters (`{"replicas"}`, `{"backend"}`,
`{"container","image"}` from `container=image`, `{"revision"}`); proposals by
the agent key are principal `hitl-agent` (kind `service`), decisions by the
operator key are `local-operator` (`dev`, approver and reconciler, lab policy
only). Plugin before-states carry `spec_digest` (ok-jcs-v1 digest of `.spec`)
and `generation`, so the lab's before/after observations compare against them.
`AuthorizeWithin` lets an approver shorten, never extend, the policy TTL.
After an execution attempt is refused with `PERMISSION_REQUIRED`, the status
report includes `make approval-grant` with the proposal ID and digest while
the proposal remains pending, unexpired and without an issued authorization.

Implemented for the HOTL tier in Step 9b (D11). `lab hotl-executor` runs
`RunDetectors` and verifies pending operations on a five-second loop under the
`hotl` lease. A detector can write only under a due, active mandate and the
engine execution sequence in §5. The repair witness signs using a separate
read-only Kubernetes identity. The executor keeps the SQLite ledger on the
`repair-ledger` PVC. Authenticated loopback operator routes issue, revoke and
stop mandates and expose their projected state.

The HOTL MCP surface offers only `inspect_repair`. The value `selected`
rotates across deployments with active mandates, and an explicit name must
also be covered by an active mandate. `execute_repair` and
`propose_rollout_restore` return `UNSUPPORTED_REPAIR_TOOL`. The agent and its
scheduled trigger report observed state and recorded outcomes. One active
mandate per deployment allows eviction or, with `allow_restore=true`, restore
of the pinned template. Mandates last 60 to 3,600 seconds. A consumed single-use
mandate has status `EXHAUSTED` and is projected as revoked for older clients.

## 10. Implementation notes (Step 6)

`internal/engine` implements §3–§7 with these deviations from the §4 sketch. Each
keeps or tightens the contract.

- **Revalidate is re-planning.** The engine re-evaluates the policy against the
  live target (labels and annotations from the read identity) and re-runs
  `Plan` with the stored parameters; the canonical `before`, `request`,
  `expected`, `parameters` and target must equal the approved proposal. Any
  difference is `STATE_CHANGED` (or the policy's refusal), recorded as a
  `REVALIDATION_REFUSED` event; nothing is consumed. Under a mandate, `Plan`
  also checks the mandate's pins.
- **Submit is in the engine.** Plugins produce an `APICall` (a JSON Patch with
  `test` preconditions on `metadata.uid` and `metadata.resourceVersion`, or an
  Eviction with `deleteOptions.preconditions`); it is stored canonically as the
  proposal's `request` and covered by its digest. After the claim, the engine
  sends exactly that stored request, once. Patches also add the transition
  annotation; an Eviction has none (the evicted Pod is gone).
- **`ValidateRule` and `TierFloor`** live in `internal/policy` (loader rules
  P1–P10, `actions` floors); the engine re-checks the tier at execution.
- **`Pins`** is a plugin method: what a mandate binds (evict: Deployment UID,
  spec digest, PDB UID and spec digest; restore: Deployment UID and the
  normalized template digest of the healthy current revision).
- **`Suggest`** (reconciliation classification) is Step 8.
- **Writer contract (for Step 7).** `nil` is 2xx; `*APIError` carries an HTTP
  status; `*NotSentError` is only for failures before any byte was sent. Any
  other error is `UNKNOWN`. The outcome is recorded with a context that the
  caller cannot cancel.
- **Expiry after the claim** is the earliest of the proposal, the authorization
  and the mandate expiry; past it, the operation is `NOT_SUBMITTED`.
- **Witness observation** (`ok.attestation/v1`): canonical JSON
  `{schema, witness, operation_id, purpose, cluster_uid, target, target_uid,
  observed_at, objects, observed}`, signed with Ed25519 over the payload bytes;
  `payload_digest = sha256(payload)`. The engine refuses an unknown key, a bad
  signature, a non-canonical or non-strict payload, a witness identity that does
  not match the key, an observation of another operation, cluster, target or
  object set, and an observation not after the claim, more than 5 s in the
  future or older than 60 s. Refusals are recorded as `WITNESS_REJECTED`.
- **Detector loop.** Each `ACTIVE` mandate is checked at most once per
  `min_interval_seconds` per process; the store independently refuses a
  submission inside the interval (`MANDATE_INTERVAL`), so a restart cannot
  shorten it.
- **Eviction precondition (found in Step 7).** kube-apiserver replaces the
  `resourceVersion` precondition of an Eviction for a Pod that is not Ready under
  a healthy budget with the version it read itself. For that case the server
  enforces the Pod UID, that the Pod is not Ready and that the budget is healthy,
  not the pinned `resourceVersion`. A Ready Pod's `resourceVersion` is enforced.
- **Proposers** must be authenticated principals (`oidc`, `dev` or `service`);
  `origin` is `human` or `agent` through `Propose`, `detector` only from the
  loop.

## 11. Implementation notes (Step 7)

`internal/kube` implements `LiveReader`, `Writer` and `Witness` with `client-go`.

- **One HTTP request per submission.** `MaxRetries(0)` disables client-go's
  Retry-After retries (default 10) and redirects are not followed. Go's transport
  retries a non-idempotent request only when nothing was written.
- **§6 at the transport.** An HTTP status is an `APIError` (2xx is `nil`); a
  failed TCP dial is `NotSentError`; TLS failures, resets, timeouts and
  cancellation are returned as they are, which the engine classifies `UNKNOWN`.
  With a custom `rest.Config.Transport` no dial is observed, so nothing is ever
  reported "not sent".
- **The writer is an independent check.** It refuses, before sending, any call
  that is not a guarded JSON Patch on a Deployment or Ingress or a preconditioned
  Eviction of a Pod, and any invalid namespace or name.
- **Witness identity** comes from SelfSubjectReview and the cluster UID from the
  `kube-system` namespace, both with the witness's own credentials.
- **Separation check** (`CheckSeparation`) runs access reviews for the three
  identities; see the README for the forbidden permissions.
