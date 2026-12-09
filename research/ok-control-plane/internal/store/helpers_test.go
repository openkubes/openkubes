package store

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"openkubes.org/research/ok-control-plane/internal/jcs"
)

var ctx = context.Background()

const clusterUID = "cluster-uid-1"

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// fx is a bound ledger with an active policy and both executor leases.
type fx struct {
	t      *testing.T
	s      *SQLite
	clk    *fakeClock
	path   string
	key    ed25519.PrivateKey
	policy string
}

var testKey = ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))

func open(t *testing.T, path string, clk *fakeClock) *SQLite {
	t.Helper()
	s, err := Open(ctx, Options{Path: path, AuditKey: testKey, AuditKeyID: "audit-test", Now: clk.Now})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func newFx(t *testing.T) *fx {
	t.Helper()
	clk := &fakeClock{t: time.Now().UTC().Truncate(time.Microsecond)}
	path := filepath.Join(t.TempDir(), "ledger.db")
	f := &fx{t: t, s: open(t, path, clk), clk: clk, path: path, key: testKey}
	f.must(f.s.BindCluster(ctx, "lab", clusterUID))
	f.policy = f.loadPolicy(`{"name":"lab","rev":1}`)
	f.must(f.s.ActivatePolicy(ctx, f.policy, "admin"))
	for _, p := range []string{"hitl", "hotl"} {
		if ok, err := f.s.AcquireLease(ctx, p, "exec-1", time.Hour); err != nil || !ok {
			t.Fatalf("lease %s: %v %v", p, ok, err)
		}
	}
	return f
}

func (f *fx) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) loadPolicy(doc string) string {
	f.t.Helper()
	d, err := jcs.Digest([]byte(doc))
	f.must(err)
	f.must(f.s.InsertPolicy(ctx, PolicyRow{Digest: d, Name: "lab", Document: doc, LoadedBy: "admin"}))
	return d
}

// q returns one scalar as a string ("" for NULL).
func (f *fx) q(query string, args ...any) string {
	f.t.Helper()
	var v sql.NullString
	if err := f.s.db.QueryRowContext(ctx, query, args...).Scan(&v); err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
	return v.String
}

func web() Target {
	return Target{Namespace: "kagent-lab", Kind: "Deployment", Name: "web", UID: "uid-web"}
}
func tgt(name string) Target {
	return Target{Namespace: "kagent-lab", Kind: "Deployment", Name: name, UID: "uid-" + name}
}

func (f *fx) newProposal(target Target, mutate ...func(*Proposal)) Proposal {
	f.t.Helper()
	f.clk.Advance(time.Microsecond) // identical content at one instant has one digest
	now := f.clk.Now()
	p := Proposal{ID: NewID(), ClusterUID: clusterUID, PolicyDigest: f.policy, RuleName: "lab-scale", Action: "scale_deployment",
		Target: target, Tier: "HITL_REQUIRED", Origin: "agent",
		Proposer:   Principal{ISS: "https://issuer", SUB: "agent-hitl", AuthMethod: "service"},
		Parameters: `{"replicas":3}`, Before: `{"replicas":1}`,
		Request:  `{"patch":[{"op":"replace","path":"/spec/replicas","value":3}]}`,
		Expected: `{"replicas":3}`, ReviewArtifact: `{"summary":"scale web to 3"}`,
		CanonicalizerVersion: jcs.Profile, RendererVersion: "review-v1",
		CreatedAt: Timestamp(now), ExpiresAt: Timestamp(now.Add(time.Hour))}
	for _, m := range mutate {
		m(&p)
	}
	var err error
	p.Digest, err = ProposalDigest(p)
	f.must(err)
	p.ReviewDigest, err = ReviewDigest(p.ReviewArtifact)
	f.must(err)
	return p
}

func (f *fx) proposal(target Target, mutate ...func(*Proposal)) Proposal {
	f.t.Helper()
	p := f.newProposal(target, mutate...)
	f.must(f.s.InsertProposal(ctx, p))
	return p
}

func human(sub string) Principal {
	return Principal{ISS: "https://issuer", SUB: sub, AuthMethod: "oidc", Roles: []string{"approver"}}
}

func (f *fx) decide(typ, id, digest, review, verdict, sub string) error {
	reason := ""
	if verdict == "reject" {
		reason = "not now"
	}
	return f.s.RecordDecision(ctx, Decision{ID: NewID(), SubjectType: typ, SubjectID: id, SubjectDigest: digest,
		ReviewDigest: review, Verdict: verdict, Reason: reason, Actor: human(sub)})
}

func (f *fx) authorized(target Target) (Proposal, Authorization) {
	f.t.Helper()
	p := f.proposal(target)
	f.must(f.decide("proposal", p.ID, p.Digest, p.ReviewDigest, "approve", "alice"))
	a, err := f.s.IssueAuthorization(ctx, p.ID, 1, time.Hour)
	f.must(err)
	return p, a
}

func hitlReq(p Proposal, a Authorization) ClaimRequest {
	return ClaimRequest{ProposalID: p.ID, AuthorizationID: a.ID, ExecutorIdentity: "sa:executor-hitl", Profile: "hitl", Holder: "exec-1"}
}

func hotlReq(p Proposal, m Mandate) ClaimRequest {
	return ClaimRequest{ProposalID: p.ID, MandateID: m.ID, ExecutorIdentity: "sa:executor-hotl", Profile: "hotl", Holder: "exec-1"}
}

func (f *fx) claimed(target Target) Operation {
	f.t.Helper()
	p, a := f.authorized(target)
	op, err := f.s.Claim(ctx, hitlReq(p, a))
	f.must(err)
	return op
}

func (f *fx) newMandate(target Target, maxUses, interval int) Mandate {
	f.t.Helper()
	f.clk.Advance(time.Microsecond)
	m := Mandate{ID: NewID(), ClusterUID: clusterUID, PolicyDigest: f.policy, RuleName: "lab-restore", Action: "restore_rollout",
		Target: target, Pins: `{"template_hash":"abc"}`, Options: `{}`, CanonicalizerVersion: jcs.Profile,
		RequestedBy: human("bob"), CreatedAt: Timestamp(f.clk.Now()), TTLSeconds: 600, MaxUses: maxUses, MinIntervalSeconds: interval}
	var err error
	m.Digest, err = MandateDigest(m)
	f.must(err)
	return m
}

func (f *fx) activeMandate(target Target, maxUses, interval int) Mandate {
	f.t.Helper()
	m := f.newMandate(target, maxUses, interval)
	f.must(f.s.InsertMandate(ctx, m))
	f.must(f.decide("mandate", m.ID, m.Digest, "", "approve", "alice"))
	m, err := f.s.ActivateMandate(ctx, m.ID, 1)
	f.must(err)
	return m
}

func (f *fx) detector(m Mandate) Proposal {
	f.t.Helper()
	return f.proposal(m.Target, func(p *Proposal) {
		p.Origin, p.Tier, p.MandateID, p.RuleName, p.Action = "detector", "HOTL_ELIGIBLE", m.ID, m.RuleName, m.Action
		p.Proposer = Principal{ISS: "https://issuer", SUB: "detector", AuthMethod: "service"}
	})
}

func (f *fx) attestation(op Operation, purpose, verdict string, observedAt time.Time) Attestation {
	return Attestation{ID: NewID(), OperationID: op.ID, Purpose: purpose, WitnessIdentity: "sa:witness", KeyID: "witness-1",
		ClusterUID: op.ClusterUID, Target: op.Target, ObservedAt: Timestamp(observedAt), Observed: `{"replicas":3}`,
		PayloadDigest: "ab" + zeroHash[2:], Signature: "sig", Verdict: verdict}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if got := RefusalCode(err); got != code {
		t.Fatalf("want refusal %s, got %v", code, err)
	}
}
