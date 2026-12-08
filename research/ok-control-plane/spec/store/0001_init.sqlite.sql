-- Ledger schema v1 for the human-authorized workload mutation control plane
-- (ADR-Platform-036 §10). SQLite dialect; see spec/store.md for the PostgreSQL
-- mapping. Application code enforces the full state machines; the constraints and
-- triggers here are defense in depth that must hold even against buggy code.
--
-- Conventions
--   * IDs: 32 lowercase hex chars (128-bit random).
--   * Digests: 64 lowercase hex chars, SHA-256 over RFC 8785 canonical JSON.
--   * Timestamps: UTC text 'YYYY-MM-DDTHH:MM:SS.ffffffZ' (fixed width, sortable).
--   * JSON columns hold canonical JSON text.
--   * Every connection must run: PRAGMA foreign_keys = ON; PRAGMA journal_mode = WAL;

CREATE TABLE schema_migrations (
  version     INTEGER PRIMARY KEY,
  checksum    TEXT NOT NULL CHECK (length(checksum) = 64),
  applied_at  TEXT NOT NULL
);

-- Archival (retention) is the only path allowed to delete immutable rows. It sets
-- this flag inside its own transaction, exports first, and clears it before commit.
CREATE TABLE maintenance (
  singleton            INTEGER PRIMARY KEY CHECK (singleton = 1),
  archive_in_progress  INTEGER NOT NULL DEFAULT 0 CHECK (archive_in_progress IN (0, 1))
);
INSERT INTO maintenance (singleton, archive_in_progress) VALUES (1, 0);

CREATE TABLE cluster_binding (
  singleton     INTEGER PRIMARY KEY CHECK (singleton = 1),
  cluster_name  TEXT NOT NULL,
  cluster_uid   TEXT NOT NULL,
  bound_at      TEXT NOT NULL
);
CREATE TRIGGER cluster_binding_immutable BEFORE UPDATE ON cluster_binding
BEGIN SELECT RAISE(ABORT, 'cluster binding is immutable'); END;

-- Single active executor per execution profile (HA with PostgreSQL).
CREATE TABLE executor_lease (
  profile      TEXT PRIMARY KEY,
  holder       TEXT NOT NULL,
  acquired_at  TEXT NOT NULL,
  renewed_at   TEXT NOT NULL,
  expires_at   TEXT NOT NULL
);

CREATE TABLE policies (
  digest      TEXT PRIMARY KEY CHECK (length(digest) = 64),
  name        TEXT NOT NULL,
  document    TEXT NOT NULL,
  loaded_at   TEXT NOT NULL,
  loaded_by   TEXT NOT NULL
);
CREATE TRIGGER policies_immutable BEFORE UPDATE ON policies
BEGIN SELECT RAISE(ABORT, 'policies are immutable'); END;

CREATE TABLE active_policy (
  singleton      INTEGER PRIMARY KEY CHECK (singleton = 1),
  digest         TEXT NOT NULL REFERENCES policies (digest),
  activated_at   TEXT NOT NULL
);

-- Standing mandates (HOTL). TTL starts at activation, so expires_at is set then.
CREATE TABLE mandates (
  id                    TEXT PRIMARY KEY CHECK (length(id) = 32),
  cluster_uid           TEXT NOT NULL,
  policy_digest         TEXT NOT NULL REFERENCES policies (digest),
  rule_name             TEXT NOT NULL,
  action                TEXT NOT NULL CHECK (action IN ('evict_unhealthy_pod', 'restore_rollout')),
  namespace             TEXT NOT NULL,
  target_kind           TEXT NOT NULL,
  target_name           TEXT NOT NULL,
  target_uid            TEXT NOT NULL,
  pins                  TEXT NOT NULL,
  options               TEXT NOT NULL,
  digest                TEXT NOT NULL UNIQUE CHECK (length(digest) = 64),
  requested_by_iss      TEXT NOT NULL,
  requested_by_sub      TEXT NOT NULL,
  auth_method           TEXT NOT NULL CHECK (auth_method IN ('oidc', 'dev')),
  created_at            TEXT NOT NULL,
  ttl_seconds           INTEGER NOT NULL CHECK (ttl_seconds BETWEEN 60 AND 3600),
  activated_at          TEXT,
  expires_at            TEXT,
  max_uses              INTEGER NOT NULL CHECK (max_uses BETWEEN 1 AND 10),
  uses                  INTEGER NOT NULL DEFAULT 0 CHECK (uses >= 0 AND uses <= max_uses),
  min_interval_seconds  INTEGER NOT NULL CHECK (min_interval_seconds BETWEEN 60 AND 3600),
  last_submission_at    TEXT,
  status                TEXT NOT NULL CHECK (status IN
                          ('PENDING_APPROVAL', 'ACTIVE', 'REJECTED', 'REVOKED', 'SUSPENDED', 'EXPIRED', 'EXHAUSTED')),
  status_reason         TEXT,
  status_changed_at     TEXT NOT NULL,
  CHECK ((status = 'PENDING_APPROVAL' OR status = 'REJECTED') OR (activated_at IS NOT NULL AND expires_at IS NOT NULL))
);
CREATE UNIQUE INDEX mandates_one_active_per_target
  ON mandates (cluster_uid, namespace, target_kind, target_name) WHERE status = 'ACTIVE';
CREATE TRIGGER mandates_binding_immutable
BEFORE UPDATE OF id, cluster_uid, policy_digest, rule_name, action, namespace, target_kind, target_name,
                 target_uid, pins, options, digest, requested_by_iss, requested_by_sub, ttl_seconds,
                 max_uses, min_interval_seconds, created_at ON mandates
BEGIN SELECT RAISE(ABORT, 'mandate binding is immutable'); END;
CREATE TRIGGER mandates_uses_monotonic BEFORE UPDATE OF uses ON mandates WHEN NEW.uses < OLD.uses
BEGIN SELECT RAISE(ABORT, 'mandate uses never decrease'); END;
CREATE TRIGGER mandates_terminal BEFORE UPDATE OF status ON mandates
WHEN OLD.status IN ('REJECTED', 'REVOKED', 'SUSPENDED', 'EXPIRED', 'EXHAUSTED') AND NEW.status <> OLD.status
BEGIN SELECT RAISE(ABORT, 'mandate status is terminal; issue a new mandate'); END;

CREATE TABLE proposals (
  id                     TEXT PRIMARY KEY CHECK (length(id) = 32),
  cluster_uid            TEXT NOT NULL,
  policy_digest          TEXT NOT NULL REFERENCES policies (digest),
  rule_name              TEXT NOT NULL,
  action                 TEXT NOT NULL CHECK (action IN ('scale_deployment', 'set_deployment_image', 'restore_rollout',
                                                         'evict_unhealthy_pod', 'set_ingress_backend', 'propose_git_pr')),
  namespace              TEXT NOT NULL,
  target_kind            TEXT NOT NULL,
  target_name            TEXT NOT NULL,
  target_uid             TEXT NOT NULL,
  tier                   TEXT NOT NULL CHECK (tier IN ('HOTL_ELIGIBLE', 'HITL_REQUIRED')),
  origin                 TEXT NOT NULL CHECK (origin IN ('human', 'agent', 'detector')),
  proposer_iss           TEXT NOT NULL,
  proposer_sub           TEXT NOT NULL,
  auth_method            TEXT NOT NULL CHECK (auth_method IN ('oidc', 'dev', 'service')),
  mandate_id             TEXT REFERENCES mandates (id),
  intent_ref             TEXT,
  parameters             TEXT NOT NULL,
  before_state           TEXT NOT NULL,
  request                TEXT NOT NULL,
  expected               TEXT NOT NULL,
  review_artifact        TEXT NOT NULL,
  canonicalizer_version  TEXT NOT NULL,
  renderer_version       TEXT NOT NULL,
  review_digest          TEXT NOT NULL CHECK (length(review_digest) = 64),
  digest                 TEXT NOT NULL UNIQUE CHECK (length(digest) = 64),
  created_at             TEXT NOT NULL,
  expires_at             TEXT NOT NULL,
  status                 TEXT NOT NULL CHECK (status IN
                           ('PENDING', 'AUTHORIZED', 'REJECTED', 'EXPIRED', 'SUPERSEDED', 'EXECUTED')),
  status_reason          TEXT,
  -- INV-036-6: only deterministic detectors act under a mandate, and only for HOTL-eligible rules.
  CHECK ((origin = 'detector') = (mandate_id IS NOT NULL)),
  CHECK (origin <> 'detector' OR tier = 'HOTL_ELIGIBLE'),
  CHECK (expires_at > created_at)
);
CREATE INDEX proposals_target ON proposals (cluster_uid, namespace, target_kind, target_name, status);
CREATE TRIGGER proposals_canonical_immutable
BEFORE UPDATE OF id, cluster_uid, policy_digest, rule_name, action, namespace, target_kind, target_name, target_uid,
                 tier, origin, proposer_iss, proposer_sub, auth_method, mandate_id, parameters, before_state, request,
                 expected, review_artifact, canonicalizer_version, renderer_version, review_digest, digest,
                 created_at, expires_at ON proposals
BEGIN SELECT RAISE(ABORT, 'proposal canonical content is immutable'); END;
CREATE TRIGGER proposals_status_transition BEFORE UPDATE OF status ON proposals
WHEN NOT (OLD.status = NEW.status
       OR (OLD.status = 'PENDING' AND NEW.status IN ('AUTHORIZED', 'REJECTED', 'EXPIRED', 'SUPERSEDED', 'EXECUTED'))
       OR (OLD.status = 'AUTHORIZED' AND NEW.status IN ('EXECUTED', 'EXPIRED', 'SUPERSEDED')))
BEGIN SELECT RAISE(ABORT, 'illegal proposal status transition'); END;

-- Human decisions on proposals, mandates and reconciliations. Immutable.
CREATE TABLE decisions (
  id              TEXT PRIMARY KEY CHECK (length(id) = 32),
  subject_type    TEXT NOT NULL CHECK (subject_type IN ('proposal', 'mandate', 'reconciliation')),
  subject_id      TEXT NOT NULL,
  subject_digest  TEXT NOT NULL CHECK (length(subject_digest) = 64),
  review_digest   TEXT,
  verdict         TEXT NOT NULL CHECK (verdict IN ('approve', 'reject')),
  reason          TEXT,
  actor_iss       TEXT NOT NULL,
  actor_sub       TEXT NOT NULL,
  actor_display   TEXT,
  actor_groups    TEXT NOT NULL,
  actor_roles     TEXT NOT NULL,
  auth_method     TEXT NOT NULL CHECK (auth_method IN ('oidc', 'dev')),
  created_at      TEXT NOT NULL,
  UNIQUE (subject_type, subject_id, actor_iss, actor_sub),
  CHECK (verdict <> 'reject' OR length(coalesce(reason, '')) > 0),
  CHECK (subject_type <> 'proposal' OR length(coalesce(review_digest, '')) = 64)
);
CREATE TRIGGER decisions_no_update BEFORE UPDATE ON decisions
BEGIN SELECT RAISE(ABORT, 'decisions are immutable'); END;
CREATE TRIGGER decisions_no_delete BEFORE DELETE ON decisions
WHEN (SELECT archive_in_progress FROM maintenance) = 0
BEGIN SELECT RAISE(ABORT, 'decisions are immutable'); END;

-- One-time authorization (HITL), at most one per proposal, single use.
CREATE TABLE authorizations (
  id               TEXT PRIMARY KEY CHECK (length(id) = 32),
  proposal_id      TEXT NOT NULL UNIQUE REFERENCES proposals (id),
  proposal_digest  TEXT NOT NULL CHECK (length(proposal_digest) = 64),
  review_digest    TEXT NOT NULL CHECK (length(review_digest) = 64),
  issued_at        TEXT NOT NULL,
  expires_at       TEXT NOT NULL,
  status           TEXT NOT NULL CHECK (status IN ('ISSUED', 'CONSUMED', 'REVOKED', 'EXPIRED')),
  status_changed_at TEXT NOT NULL,
  revoked_by_iss   TEXT,
  revoked_by_sub   TEXT,
  CHECK (expires_at > issued_at)
);
CREATE TRIGGER authorizations_binding_immutable
BEFORE UPDATE OF id, proposal_id, proposal_digest, review_digest, issued_at, expires_at ON authorizations
BEGIN SELECT RAISE(ABORT, 'authorization binding is immutable'); END;
CREATE TRIGGER authorizations_terminal BEFORE UPDATE OF status ON authorizations
WHEN OLD.status <> 'ISSUED' AND NEW.status <> OLD.status
BEGIN SELECT RAISE(ABORT, 'authorization status is terminal; consumed authority is never restored'); END;

-- One execution attempt per proposal. Never retried (INV-036-5).
CREATE TABLE operations (
  id                 TEXT PRIMARY KEY CHECK (length(id) = 32),
  proposal_id        TEXT NOT NULL UNIQUE REFERENCES proposals (id),
  authorization_id   TEXT UNIQUE REFERENCES authorizations (id),
  mandate_id         TEXT REFERENCES mandates (id),
  transition_id      TEXT NOT NULL UNIQUE,
  executor_identity  TEXT NOT NULL,
  cluster_uid        TEXT NOT NULL,
  namespace          TEXT NOT NULL,
  target_kind        TEXT NOT NULL,
  target_name        TEXT NOT NULL,
  target_uid         TEXT NOT NULL,
  request            TEXT NOT NULL,
  request_digest     TEXT NOT NULL CHECK (length(request_digest) = 64),
  claimed_at         TEXT NOT NULL,
  submitted_at       TEXT,
  result_at          TEXT,
  status             TEXT NOT NULL CHECK (status IN ('EXECUTING', 'NOT_SUBMITTED', 'REFUSED', 'UNKNOWN',
                                                     'APPLIED_UNVERIFIED', 'VERIFIED', 'UNVERIFIED', 'RECONCILED')),
  api_result         TEXT,
  reason             TEXT,
  CHECK ((authorization_id IS NULL) <> (mandate_id IS NULL))
);
CREATE INDEX operations_status ON operations (status);
CREATE TRIGGER operations_binding_immutable
BEFORE UPDATE OF id, proposal_id, authorization_id, mandate_id, transition_id, executor_identity, cluster_uid,
                 namespace, target_kind, target_name, target_uid, request, request_digest, claimed_at ON operations
BEGIN SELECT RAISE(ABORT, 'operation binding is immutable'); END;
CREATE TRIGGER operations_status_transition BEFORE UPDATE OF status ON operations
WHEN NOT (OLD.status = NEW.status
       OR (OLD.status = 'EXECUTING' AND NEW.status IN ('NOT_SUBMITTED', 'REFUSED', 'UNKNOWN', 'APPLIED_UNVERIFIED'))
       OR (OLD.status = 'APPLIED_UNVERIFIED' AND NEW.status IN ('VERIFIED', 'UNVERIFIED'))
       OR (OLD.status IN ('UNKNOWN', 'UNVERIFIED') AND NEW.status = 'RECONCILED'))
BEGIN SELECT RAISE(ABORT, 'illegal operation status transition'); END;

-- Signed witness observations. Immutable.
CREATE TABLE attestations (
  id                TEXT PRIMARY KEY CHECK (length(id) = 32),
  operation_id      TEXT NOT NULL REFERENCES operations (id),
  purpose           TEXT NOT NULL CHECK (purpose IN ('verification', 'reconciliation')),
  witness_identity  TEXT NOT NULL,
  key_id            TEXT NOT NULL,
  cluster_uid       TEXT NOT NULL,
  namespace         TEXT NOT NULL,
  target_kind       TEXT NOT NULL,
  target_name       TEXT NOT NULL,
  observed_at       TEXT NOT NULL,
  observed          TEXT NOT NULL,
  payload_digest    TEXT NOT NULL CHECK (length(payload_digest) = 64),
  signature         TEXT NOT NULL,
  received_at       TEXT NOT NULL,
  verdict           TEXT NOT NULL CHECK (verdict IN ('SATISFIED', 'NOT_SATISFIED', 'NOT_EVALUATED'))
);
CREATE TRIGGER attestations_no_update BEFORE UPDATE ON attestations
BEGIN SELECT RAISE(ABORT, 'attestations are immutable'); END;
CREATE TRIGGER attestations_no_delete BEFORE DELETE ON attestations
WHEN (SELECT archive_in_progress FROM maintenance) = 0
BEGIN SELECT RAISE(ABORT, 'attestations are immutable'); END;

-- Fail-closed per-target blocks (INV-036-7). Keyed by name, not UID, so that
-- deleting and recreating the object does not silently clear a block.
CREATE TABLE blocks (
  id            TEXT PRIMARY KEY CHECK (length(id) = 32),
  cluster_uid   TEXT NOT NULL,
  namespace     TEXT NOT NULL,
  target_kind   TEXT NOT NULL,
  target_name   TEXT NOT NULL,
  target_uid    TEXT NOT NULL,
  operation_id  TEXT NOT NULL UNIQUE REFERENCES operations (id),
  opened_at     TEXT NOT NULL,
  cleared_at    TEXT,
  cleared_by    TEXT CHECK (cleared_by IN ('outcome', 'verification', 'reconciliation')),
  clearing_ref  TEXT,
  CHECK ((cleared_at IS NULL) = (cleared_by IS NULL)),
  CHECK ((cleared_at IS NULL) = (clearing_ref IS NULL))
);
CREATE UNIQUE INDEX blocks_one_open_per_target
  ON blocks (cluster_uid, namespace, target_kind, target_name) WHERE cleared_at IS NULL;
CREATE TRIGGER blocks_clear_once BEFORE UPDATE ON blocks
WHEN OLD.cleared_at IS NOT NULL
  OR NEW.id <> OLD.id OR NEW.cluster_uid <> OLD.cluster_uid OR NEW.namespace <> OLD.namespace
  OR NEW.target_kind <> OLD.target_kind OR NEW.target_name <> OLD.target_name OR NEW.target_uid <> OLD.target_uid
  OR NEW.operation_id <> OLD.operation_id OR NEW.opened_at <> OLD.opened_at
BEGIN SELECT RAISE(ABORT, 'a block can only be cleared, once'); END;
CREATE TRIGGER blocks_no_delete BEFORE DELETE ON blocks
WHEN OLD.cleared_at IS NULL OR (SELECT archive_in_progress FROM maintenance) = 0
BEGIN SELECT RAISE(ABORT, 'blocks are never deleted while open or outside archival'); END;

CREATE TABLE reconciliations (
  id                TEXT PRIMARY KEY CHECK (length(id) = 32),
  operation_id      TEXT NOT NULL REFERENCES operations (id),
  attestation_id    TEXT NOT NULL REFERENCES attestations (id),
  suggested         TEXT NOT NULL CHECK (suggested IN ('MATCHES_INTENDED', 'MATCHES_BEFORE', 'DIVERGED', 'TARGET_GONE')),
  classification    TEXT NOT NULL CHECK (classification IN ('MATCHES_INTENDED', 'MATCHES_BEFORE', 'DIVERGED', 'TARGET_GONE')),
  note              TEXT NOT NULL CHECK (length(note) > 0),
  binding_digest    TEXT NOT NULL UNIQUE CHECK (length(binding_digest) = 64),
  requested_by_iss  TEXT NOT NULL,
  requested_by_sub  TEXT NOT NULL,
  created_at        TEXT NOT NULL,
  status            TEXT NOT NULL CHECK (status IN ('PENDING_APPROVAL', 'COMPLETED', 'REJECTED', 'EXPIRED')),
  status_changed_at TEXT NOT NULL
);
CREATE UNIQUE INDEX reconciliations_one_completed
  ON reconciliations (operation_id) WHERE status = 'COMPLETED';

-- Append-only, hash-chained audit events. Never deleted in v1.
-- hash = sha256(prev_hash || canonical JSON of the row without hash).
CREATE TABLE events (
  seq              INTEGER PRIMARY KEY AUTOINCREMENT,
  at               TEXT NOT NULL,
  kind             TEXT NOT NULL,
  actor            TEXT NOT NULL,
  proposal_id      TEXT,
  mandate_id       TEXT,
  authorization_id TEXT,
  operation_id     TEXT,
  payload          TEXT NOT NULL,
  prev_hash        TEXT NOT NULL CHECK (length(prev_hash) = 64),
  hash             TEXT NOT NULL UNIQUE CHECK (length(hash) = 64)
);
CREATE TRIGGER events_no_update BEFORE UPDATE ON events
BEGIN SELECT RAISE(ABORT, 'events are append-only'); END;
CREATE TRIGGER events_no_delete BEFORE DELETE ON events
BEGIN SELECT RAISE(ABORT, 'events are append-only'); END;

-- The migration runner records (version, sha256 of this file, time) in schema_migrations.
