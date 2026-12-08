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
  is 64 zeros.
- The chain is verified on startup (last 10 000 events) and fully by the audit
  export. A break makes the engine refuse writes (fail closed) and reports
  `AUDIT_CHAIN_BROKEN`.

## Audit export

`GET /v1/audit/export?from_seq=&to_seq=` (`policy_admin`) streams JSONL:

```text
{"type":"header","schema":"ok.audit-export/v1","cluster_uid":…,"from_seq":…,"to_seq":…,"first_prev_hash":…}
{"type":"event", …row…}
…
{"type":"trailer","last_hash":…,"count":…,"key_id":…,"signature":…}
```

The trailer signature (Ed25519, control-plane audit key) covers
`sha256(header line ‖ every event line)`. A verifier recomputes the chain and the
signature offline. The same events are emitted as OpenTelemetry log records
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
  `ARCHIVED` event naming the export digest.
- Events are **not** deleted in v1. Their growth is bounded only by operational
  volume (one event per state change); revisit when an installation exceeds a few
  million rows.
- There is no capacity cap that disables the engine (fixes audit S8).
