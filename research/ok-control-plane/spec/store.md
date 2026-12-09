# Store, audit export and retention (v1alpha1)

Implements ADR-Platform-036 §10. Schema: [`store/0001_init.sqlite.sql`](store/0001_init.sqlite.sql).
Checks: [`store/smoke-test.sh`](store/smoke-test.sh) (guards refuse violating writes)
and [`store/mutation-test.sh`](store/mutation-test.sh) (removing a guard turns the
matching check red).

## Drivers

| Profile | Driver | Use |
|---|---|---|
| SQLite | `modernc.org/sqlite` (pure Go, no cgo; decision D4) | lab, single node |
| PostgreSQL | `github.com/jackc/pgx/v5` | HA |

Both implement one Go `Store` interface. Each state change in `engine.md` §5 is one
transaction at `SERIALIZABLE` (PostgreSQL) or `BEGIN IMMEDIATE` (SQLite).

SQLite connections set `foreign_keys = ON`, `journal_mode = WAL`,
`synchronous = FULL` and `busy_timeout`. The database file lives on the executor's
private volume with mode 0600.

**Implementation (Step 5):** [`internal/store`](../internal/store/). The settings
and `_txlock=immediate` are passed in the DSN, so every pooled connection has
them (a `PRAGMA` run once on `*sql.DB` reaches only one connection). Every guarded
`UPDATE` names the expected current state in its `WHERE` clause and must change
exactly one row, otherwise the store refuses; the schema triggers stay as a
second line of defense.

## PostgreSQL mapping (Step 18)

| SQLite | PostgreSQL |
|---|---|
| `INTEGER PRIMARY KEY AUTOINCREMENT` | `BIGINT GENERATED ALWAYS AS IDENTITY` |
| `TEXT` timestamps | `timestamptz` |
| JSON `TEXT` | `jsonb` for queries; the canonical text is stored as `text` alongside it, so digests are never recomputed from re-serialized `jsonb` |
| `BEFORE UPDATE … RAISE(ABORT)` triggers | `plpgsql` trigger functions raising `EXCEPTION` with the same messages |
| partial unique indexes | identical syntax |

The PostgreSQL migration must pass the same smoke and mutation cases (Step 18).
**NOT PROVEN** today: no PostgreSQL image is available offline here.

## Executor lease

`executor_lease(profile)` holds one row per execution profile. A control-plane
replica serves mutating requests only while it holds an unexpired lease
(renewed every 5 s, TTL 15 s). Losing the lease stops new claims immediately;
operations already claimed finish their result transaction. SQLite additionally
keeps an OS file lock, as in the lab.

## Event chain

- `events.hash = sha256(prev_hash ‖ JCS(row without hash))`; the first `prev_hash`
  is 64 zeros. The row includes `seq` (written explicitly as the previous `seq`
  + 1), so reordering or renumbering breaks the chain. `payload` is canonical JSON
  and enters the row as a JSON value, not as a string.
- The chain is verified on startup (last 10 000 events) and fully by the audit
  export. A break makes the store refuse to open, and the export refuse to run
  (fail closed), with `AUDIT_CHAIN_BROKEN`.
- The startup window is anchored: its first event must link to the stored hash
  of the event before it. Verification also requires contiguous `seq` and
  `max(seq)` equal to the `sqlite_sequence` high-water mark, so removing events
  from the middle or the tail is detected too.
- Limit: someone who can write the database file can drop the triggers and
  rewrite the whole chain consistently. The signed export is the evidence that
  survives that; ship exports off the node.

## Audit export

`GET /v1/audit/export?from_seq=&to_seq=` (`policy_admin`) streams JSONL:

```text
{"type":"header","schema":"ok.audit-export/v1","cluster_uid":…,"from_seq":…,"to_seq":…,"first_prev_hash":…}
{"type":"event", …row…}
…
{"type":"trailer","last_hash":…,"count":…,"key_id":…,"signature":…}
```

Every line is ok-jcs-v1 canonical JSON followed by `\n`. Event lines are the
hashed row plus `type` and `hash`. The header also carries `key_id` and
`exported_at`; `first_prev_hash` is the hash of the event before `from_seq` (64
zeros from the start), so a partial range verifies on its own. The trailer
signature (Ed25519, base64) covers `sha256` of every byte before the trailer line;
`count` and `last_hash` close the range. The audit key is configured
(`Options.AuditKey`); without one, export and archival refuse with `NO_AUDIT_KEY`.
`store.VerifyAuditExport` recomputes the signature, `seq` continuity, every link
and every hash offline. The same events are emitted as OpenTelemetry log records
(`event.name = ok.controlplane.<kind>`) when an OTLP endpoint is configured.

ADR-021 data separation: events contain IDs, digests, statuses and principals,
never raw logs, Secret values or full object payloads beyond the canonical
before/after fields of the target.

## Retention and archival

- Configurable `retention.terminalDays` (default 90).
- Eligible: proposals in a terminal status whose operation (if any) is
  `VERIFIED`, `REFUSED`, `NOT_SUBMITTED` or `RECONCILED`, with no open block, and
  mandates that are terminal. Never eligible: anything referenced by an open block,
  an unreconciled operation or an `ACTIVE` mandate.
- Archival runs in one transaction: export the rows (signed, as above), set
  `maintenance.archive_in_progress = 1`, delete them, reset the flag, append an
  `ARCHIVED` event naming the export digest. The export (`ok.archive-export/v1`)
  has one `{"type":"row","table":…,"row":{…}}` line per row; it is written and,
  if the writer can, synced before anything is deleted, and a failed write rolls
  the whole run back. `store.VerifyArchiveExport` checks it offline.
- A proposal carries its authorization, decisions, operation, block,
  attestations and reconciliations (and their decisions) with it. A terminal
  mandate is eligible only when no remaining proposal refers to it. Deletion runs
  children first, so foreign keys hold throughout.
- Events are **not** deleted in v1. Their growth is bounded only by operational
  volume (one event per state change); revisit when an installation exceeds a few
  million rows.
- There is no capacity cap that disables the engine (fixes audit S8).

## Implementation notes (Step 5)

What the store checks itself, inside the transaction that writes:

| Operation | Checks |
|---|---|
| `InsertProposal` / `InsertMandate` | JSON fields are canonical; `digest` and `review_digest` recomputed per `engine.md` §3 and must match; cluster binding |
| `RecordDecision` | `oidc` or `dev` principal; subject still open; binds the subject's current digest (and, for proposals, the review digest); a reject closes the subject |
| `IssueAuthorization` / `ActivateMandate` / `CompleteReconciliation` | the required number of distinct approving principals on the current digest, no reject; mandate under the active policy; mandate TTL starts at activation |
| `Preflight` / `Claim` | executor lease held and unexpired; cluster bound and matching; active policy equals the proposal's (and mandate's); proposal unexpired and in the right state; authorization ISSUED, unexpired and bound to this proposal's digests, or mandate ACTIVE, unexpired, under its use limit and interval, and covering this target, action and rule; no open block on the target name |
| `RecordResult` | only from `EXECUTING`, once; `NOT_SUBMITTED`/`REFUSED` clear the block; `UNKNOWN` suspends the mandate |
| `RecordAttestation` / `MarkVerified` | same cluster and target as the operation, observed after the claim; only a `SATISFIED` verification attestation of this operation turns `APPLIED_UNVERIFIED` into `VERIFIED` |
| `OpenReconciliation` | operation `UNKNOWN` or `UNVERIFIED`; reconciliation-purpose attestation of this operation, within the maximum age; the store computes `binding_digest` |

Left to the engine (Step 6, 8): witness signature, key and identity
verification before `RecordAttestation`; policy evaluation and parameter bounds
before `InsertProposal`; the required approval counts, which come from the
policy.

Other choices:

- A mandate's last use sets it `EXHAUSTED` in the claim transaction. `SUSPENDED`
  is terminal, as the schema says: a new mandate is needed.
- `RenewLease` never revives an expired lease; the holder must acquire it again,
  because another replica may have held it in between.
- The v1 schema has no canonicalizer column on `mandates`. The store accepts only
  `ok-jcs-v1` for proposals and mandates; a second profile needs a migration that
  adds the column.
- `SweepExpired` marks expired proposals, authorizations and mandates so that
  retention can archive them. `Claim` checks expiry itself and never depends on it.

## Additions (Step 6)

- `Proposal(id)`, `Authorization(id)` and `ActiveMandates()` read back what the
  engine needs for revalidation, the post-claim expiry check and the detector
  loop.
- `IssueAuthorization(proposalID, approvalsRequired, ttl)`: the authorization
  expires after `policy.approvals.oneTime.ttlSeconds` or with its proposal,
  whichever is sooner (lab: 120 s, `core.go:361`).

## Additions (Step 8)

- `Attestation(id)` and `Reconciliation(id)` read back reconciliation evidence and
  state. The target UID is not stored with an attestation; it is in the signed
  `observed` payload.
- `RecordDecision` refuses a second decision by the same principal on the same
  subject (`DECISION_STATE`) instead of surfacing the unique-index violation.
- `OpenReconciliation` refuses a reconciliation whose binding digest already
  exists (`DECISION_STATE`), for the same reason.
