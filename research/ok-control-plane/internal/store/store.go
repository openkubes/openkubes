// Package store is the transactional ledger of the control plane (spec/store.md).
//
// The v1 implementation is SQLite through modernc.org/sqlite (pure Go, decision
// D4); PostgreSQL follows in Step 18 behind the same Store interface.
//
// Every state change is one BEGIN IMMEDIATE transaction that re-reads and
// re-checks everything it depends on, so a check and the write it guards can
// never be separated by another writer (TOCTOU). The schema's triggers
// (spec/store/0001_init.sqlite.sql) are a second, independent line of defense.
// Every change appends a hash-chained audit event in the same transaction.
//
// There is no capacity cap anywhere in the store: growth is bounded by retention
// (ArchiveTerminal), never by an engine that disables itself (audit S8, L-10).
package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

// Status is an operation status (spec/reconciliation.md).
type Status string

// Operation statuses.
const (
	StatusExecuting         Status = "EXECUTING"
	StatusNotSubmitted      Status = "NOT_SUBMITTED"
	StatusRefused           Status = "REFUSED"
	StatusUnknown           Status = "UNKNOWN"
	StatusAppliedUnverified Status = "APPLIED_UNVERIFIED"
	StatusVerified          Status = "VERIFIED"
	StatusUnverified        Status = "UNVERIFIED"
	StatusReconciled        Status = "RECONCILED"
)

// Refusal codes. A *Refusal is returned when the ledger refuses a request because
// of its state; any other error is an infrastructure failure. Both fail closed.
const (
	CodeNotBound            = "CLUSTER_NOT_BOUND"
	CodeClusterMismatch     = "CLUSTER_MISMATCH"
	CodeAlreadyBound        = "ALREADY_BOUND"
	CodeLeaseNotHeld        = "LEASE_NOT_HELD"
	CodeNotFound            = "NOT_FOUND"
	CodeBadRequest          = "BAD_REQUEST"
	CodeDigestMismatch      = "DIGEST_MISMATCH"
	CodeNotCanonical        = "NOT_CANONICAL"
	CodeNoActivePolicy      = "NO_ACTIVE_POLICY"
	CodePolicyChanged       = "POLICY_CHANGED"
	CodeProposalState       = "PROPOSAL_STATE"
	CodeProposalExpired     = "PROPOSAL_EXPIRED"
	CodeAuthorizationState  = "AUTHORIZATION_STATE"
	CodeAuthorizationExpiry = "AUTHORIZATION_EXPIRED"
	CodeAuthorityMismatch   = "AUTHORITY_MISMATCH"
	CodeMandateState        = "MANDATE_STATE"
	CodeMandateExpired      = "MANDATE_EXPIRED"
	CodeMandateInterval     = "MANDATE_INTERVAL"
	CodeTargetBlocked       = "TARGET_BLOCKED"
	CodeOperationState      = "OPERATION_STATE"
	CodeAttestation         = "ATTESTATION_INVALID"
	CodeApprovalsMissing    = "APPROVALS_MISSING"
	CodeDecisionState       = "DECISION_STATE"
	CodeNoAuditKey          = "NO_AUDIT_KEY"
)

// Refusal is a request the ledger refused because of its state.
type Refusal struct {
	Code   string
	Detail string
}

func (r *Refusal) Error() string { return "store: " + r.Code + ": " + r.Detail }

func refuse(code, format string, args ...any) error {
	return &Refusal{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// RefusalCode returns the code of a *Refusal in err's chain, or "".
func RefusalCode(err error) string {
	var r *Refusal
	if errors.As(err, &r) {
		return r.Code
	}
	return ""
}

// ErrChainBroken means the audit event chain failed verification. The store
// refuses to open, and the export refuses to run, while it is broken.
var ErrChainBroken = errors.New("store: AUDIT_CHAIN_BROKEN")

// Target identifies a Kubernetes object. Blocks are keyed by name, not UID.
type Target struct {
	Namespace string
	Kind      string
	Name      string
	UID       string
}

// Principal is an authenticated actor.
type Principal struct {
	ISS        string
	SUB        string
	Display    string
	Groups     []string
	Roles      []string
	AuthMethod string // oidc | dev for decisions; oidc | dev | service for proposals
}

// Proposal is a candidate change (spec/engine.md §3). InsertProposal recomputes
// Digest and ReviewDigest and refuses a mismatch.
type Proposal struct {
	ID                   string
	ClusterUID           string
	PolicyDigest         string
	RuleName             string
	Action               string
	Target               Target
	Tier                 string // HOTL_ELIGIBLE | HITL_REQUIRED
	Origin               string // human | agent | detector
	Proposer             Principal
	MandateID            string // set exactly when Origin == detector
	IntentRef            string
	Parameters           string // canonical JSON
	Before               string // canonical JSON
	Request              string // canonical JSON
	Expected             string // canonical JSON
	ReviewArtifact       string // canonical JSON
	CanonicalizerVersion string
	RendererVersion      string
	ReviewDigest         string
	Digest               string
	CreatedAt            string
	ExpiresAt            string
	Status               string // set by the store
}

// Mandate is a standing HOTL grant. Its TTL starts at activation.
// InsertMandate recomputes Digest and refuses a mismatch.
type Mandate struct {
	ID                   string
	ClusterUID           string
	PolicyDigest         string
	RuleName             string
	Action               string
	Target               Target
	Pins                 string // canonical JSON
	Options              string // canonical JSON
	CanonicalizerVersion string
	Digest               string
	RequestedBy          Principal
	CreatedAt            string
	TTLSeconds           int
	MaxUses              int
	MinIntervalSeconds   int
	ActivatedAt          string // set by the store
	ExpiresAt            string // set by the store
	Uses                 int    // set by the store
	LastSubmissionAt     string // set by the store
	Status               string // set by the store
	StatusReason         string // set by the store
}

// Decision is a human verdict bound to a subject digest.
type Decision struct {
	ID            string
	SubjectType   string // proposal | mandate | reconciliation
	SubjectID     string
	SubjectDigest string
	ReviewDigest  string // proposals only
	Verdict       string // approve | reject
	Reason        string
	Actor         Principal
}

// Authorization is one-time HITL authority for one proposal.
type Authorization struct {
	ID             string
	ProposalID     string
	ProposalDigest string
	ReviewDigest   string
	IssuedAt       string
	ExpiresAt      string
	Status         string
}

// ClaimRequest asks to consume authority and start one operation. Exactly one of
// AuthorizationID and MandateID is set.
type ClaimRequest struct {
	ProposalID       string
	AuthorizationID  string
	MandateID        string
	ExecutorIdentity string
	Profile          string // executor lease profile
	Holder           string // executor lease holder
}

// Operation is one execution attempt. It is never retried.
type Operation struct {
	ID               string
	ProposalID       string
	AuthorizationID  string
	MandateID        string
	TransitionID     string
	ExecutorIdentity string
	ClusterUID       string
	Target           Target
	Request          string
	RequestDigest    string
	ClaimedAt        string
	SubmittedAt      string
	ResultAt         string
	Status           Status
	APIResult        string
	Reason           string
}

// Result is the outcome of one Submit (spec/engine.md §6).
type Result struct {
	Status    Status // NOT_SUBMITTED | REFUSED | UNKNOWN | APPLIED_UNVERIFIED
	APIResult string // canonical JSON, or empty
	Reason    string
}

// Attestation is a witness observation. The engine verifies the signature, key
// and witness identity before handing it over (spec/engine.md §5); the store
// binds it to the operation, its cluster and target, and to time after the claim.
type Attestation struct {
	ID              string
	OperationID     string
	Purpose         string // verification | reconciliation
	WitnessIdentity string
	KeyID           string
	ClusterUID      string
	Target          Target // Namespace, Kind, Name; UID is what the witness found
	ObservedAt      string
	Observed        string // canonical JSON
	PayloadDigest   string
	Signature       string
	Verdict         string // SATISFIED | NOT_SATISFIED | NOT_EVALUATED
}

// ReconciliationRequest opens a reconciliation of an UNKNOWN or UNVERIFIED operation.
type ReconciliationRequest struct {
	OperationID       string
	AttestationID     string
	Suggested         string
	Classification    string
	Note              string
	RequestedBy       Principal
	MaxAttestationAge time.Duration // policy.witness.reconciliationMaxAgeSeconds; 0 = no limit
}

// Reconciliation is an opened reconciliation; deciders sign BindingDigest.
// OpenReconciliation returns ID, OperationID, BindingDigest and Status; the
// Reconciliation getter fills every field.
type Reconciliation struct {
	ID             string
	OperationID    string
	AttestationID  string
	Suggested      string
	Classification string
	Note           string
	RequestedBy    Principal // ISS and SUB
	CreatedAt      string
	BindingDigest  string
	Status         string // PENDING_APPROVAL | COMPLETED | REJECTED | EXPIRED
}

// Block is a fail-closed per-target block.
type Block struct {
	ID          string
	ClusterUID  string
	Target      Target
	OperationID string
	OpenedAt    string
}

// ClusterBinding is the cluster this ledger serves.
type ClusterBinding struct {
	Name    string
	UID     string
	BoundAt string
}

// PolicyRow is a loaded capability policy; Document is its canonical JSON.
type PolicyRow struct {
	Digest   string
	Name     string
	Document string
	LoadedBy string
}

// Event is an audit event to append.
type Event struct {
	Kind            string
	Actor           string
	ProposalID      string
	MandateID       string
	AuthorizationID string
	OperationID     string
	Payload         map[string]any
}

// ArchiveResult describes one archival run.
type ArchiveResult struct {
	Rows         map[string]int // per table
	ExportDigest string         // sha256 of the export bytes written
}

// Store is the ledger interface shared by the SQLite and (Step 18) PostgreSQL
// implementations.
type Store interface {
	Close() error

	BindCluster(ctx context.Context, name, uid string) error
	Cluster(ctx context.Context) (ClusterBinding, bool, error)

	AcquireLease(ctx context.Context, profile, holder string, ttl time.Duration) (bool, error)
	RenewLease(ctx context.Context, profile, holder string, ttl time.Duration) (bool, error)
	ReleaseLease(ctx context.Context, profile, holder string) error

	InsertPolicy(ctx context.Context, p PolicyRow) error
	ActivatePolicy(ctx context.Context, digest, actor string) error
	ActivePolicy(ctx context.Context) (string, bool, error)

	InsertProposal(ctx context.Context, p Proposal) error
	RecordDecision(ctx context.Context, d Decision) error
	Proposal(ctx context.Context, id string) (Proposal, error)
	IssueAuthorization(ctx context.Context, proposalID string, approvalsRequired int, ttl time.Duration) (Authorization, error)
	RevokeAuthorization(ctx context.Context, id string, by Principal) error
	Authorization(ctx context.Context, id string) (Authorization, error)
	ProposalAuthorization(ctx context.Context, proposalID string) (Authorization, bool, error)

	InsertMandate(ctx context.Context, m Mandate) error
	ActivateMandate(ctx context.Context, id string, approvalsRequired int) (Mandate, error)
	RevokeMandate(ctx context.Context, id string, by Principal, reason string) error
	Mandate(ctx context.Context, id string) (Mandate, error)
	ActiveMandates(ctx context.Context) ([]Mandate, error)

	Preflight(ctx context.Context, req ClaimRequest) error
	Claim(ctx context.Context, req ClaimRequest) (Operation, error)
	RecordResult(ctx context.Context, operationID string, r Result) error
	RecoverCrash(ctx context.Context) ([]Operation, error)
	Operation(ctx context.Context, id string) (Operation, error)

	RecordAttestation(ctx context.Context, a Attestation) error
	MarkVerified(ctx context.Context, operationID, attestationID string) error
	MarkUnverified(ctx context.Context, operationID string) error
	OpenBlocks(ctx context.Context) ([]Block, error)
	Attestation(ctx context.Context, id string) (Attestation, error)
	OpenReconciliation(ctx context.Context, r ReconciliationRequest) (Reconciliation, error)
	Reconciliation(ctx context.Context, id string) (Reconciliation, error)
	CompleteReconciliation(ctx context.Context, id string, approvalsRequired int) error

	SweepExpired(ctx context.Context) (int, error)
	View(ctx context.Context, q ViewQuery) (View, error)

	AppendEvent(ctx context.Context, e Event) (int64, error)
	VerifyChain(ctx context.Context, lastN int) error
	ExportAudit(ctx context.Context, w io.Writer, fromSeq, toSeq int64) error
	ArchiveTerminal(ctx context.Context, w io.Writer, cutoff time.Time) (ArchiveResult, error)
}
