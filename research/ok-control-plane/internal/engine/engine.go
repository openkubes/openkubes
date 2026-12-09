package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"openkubes.org/research/ok-control-plane/internal/jcs"
	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

// RendererVersion versions the review artifact renderer (spec/engine.md §3).
const RendererVersion = "ok-review/v1"

// Plugins returns the compile-time plugin set. propose_git_pr has no plugin
// until Step 15, so it is refused as PLUGIN_UNAVAILABLE.
func Plugins() []Plugin { return []Plugin{Scale{}, Image{}, Restore{}, Evict{}, Ingress{}} }

// Config wires an engine. Store, Policy, Live, Writer and ClusterUID are required.
type Config struct {
	Store       store.Store
	Policy      *policy.Policy // must be the store's active policy
	Plugins     []Plugin       // default Plugins()
	Live        LiveReader     // read identity
	Writer      Writer         // write identity
	Witness     Witness        // separate identity; nil means nothing can be verified
	WitnessKeys map[string]WitnessKey
	ClusterUID  string
	Executor    string // the executor identity recorded on operations
	Profile     string // execution profile: hitl | hotl
	Holder      string // lease holder
	Now         func() time.Time
	// SubmitTimeout bounds the one write call. A timeout after sending is UNKNOWN.
	SubmitTimeout time.Duration
}

// Engine is the unified authorization engine.
type Engine struct {
	cfg     Config
	plugins map[policy.Action]Plugin

	mu      sync.Mutex
	checked map[string]time.Time // mandate ID -> last detector check
}

// New validates the configuration. It does not touch the store; call Start.
func New(cfg Config) (*Engine, error) {
	if cfg.Store == nil || cfg.Policy == nil || cfg.Live == nil || cfg.Writer == nil || cfg.ClusterUID == "" || cfg.Executor == "" {
		return nil, errors.New("engine: store, policy, live reader, writer, cluster UID and executor identity are required")
	}
	if cfg.Plugins == nil {
		cfg.Plugins = Plugins()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.SubmitTimeout <= 0 {
		cfg.SubmitTimeout = 30 * time.Second
	}
	e := &Engine{cfg: cfg, plugins: map[policy.Action]Plugin{}, checked: map[string]time.Time{}}
	for _, p := range cfg.Plugins {
		if _, dup := e.plugins[p.Action()]; dup {
			return nil, fmt.Errorf("engine: two plugins for %s", p.Action())
		}
		e.plugins[p.Action()] = p
	}
	return e, nil
}

func (e *Engine) now() time.Time { return e.cfg.Now().UTC() }

// Start checks the ledger binding and active policy, then turns every operation
// a crash left EXECUTING into UNKNOWN (spec/engine.md §5). Call it before
// serving requests.
func (e *Engine) Start(ctx context.Context) ([]store.Operation, error) {
	b, ok, err := e.cfg.Store.Cluster(ctx)
	if err != nil {
		return nil, err
	}
	if !ok || b.UID != e.cfg.ClusterUID {
		return nil, refuse(store.CodeClusterMismatch, "the ledger is not bound to cluster %s", e.cfg.ClusterUID)
	}
	if err := e.activePolicy(ctx); err != nil {
		return nil, err
	}
	return e.cfg.Store.RecoverCrash(ctx)
}

// activePolicy refuses when the configured policy is not the active one.
func (e *Engine) activePolicy(ctx context.Context) error {
	d, ok, err := e.cfg.Store.ActivePolicy(ctx)
	if err != nil {
		return err
	}
	if !ok || d != e.cfg.Policy.Digest() {
		return refuse(store.CodePolicyChanged, "the engine's policy %s is not the active policy", e.cfg.Policy.Digest())
	}
	return nil
}

// ActivatePolicy stores the engine's policy, if not yet stored, and makes it
// the active one.
func (e *Engine) ActivatePolicy(ctx context.Context, actor string) error {
	p := e.cfg.Policy
	err := e.cfg.Store.ActivatePolicy(ctx, p.Digest(), actor)
	if store.RefusalCode(err) != store.CodeNotFound {
		return err
	}
	err = e.cfg.Store.InsertPolicy(ctx, store.PolicyRow{Digest: p.Digest(), Name: p.Metadata.Name, Document: p.Document(), LoadedBy: actor})
	if err != nil {
		return err
	}
	return e.cfg.Store.ActivatePolicy(ctx, p.Digest(), actor)
}

func (e *Engine) plugin(action string) (Plugin, error) {
	p, ok := e.plugins[policy.Action(action)]
	if !ok {
		return nil, refuse(CodeNoPlugin, "no plugin executes %s", action)
	}
	return p, nil
}

// evaluate applies the policy to the live target (labels and annotations from
// the read identity, never from the request).
func (e *Engine) evaluate(ctx context.Context, pl Plugin, ns, name string) (policy.Decision, error) {
	o, err := e.cfg.Live.Get(ctx, pl.Kind(), ns, name)
	if errors.Is(err, ErrNotFound) {
		return policy.Decision{}, refuse(CodeTargetMissing, "%s %s/%s does not exist", pl.Kind(), ns, name)
	}
	if err != nil {
		return policy.Decision{}, err
	}
	d := e.cfg.Policy.Evaluate(pl.Action(), policy.Object{Namespace: ns, Name: name,
		Labels: stringMap(o, "metadata", "labels"), Annotations: stringMap(o, "metadata", "annotations")})
	if !d.Allowed {
		detail := fmt.Sprintf("%s on %s/%s", pl.Action(), ns, name)
		if d.Suggest != "" {
			detail += "; use rule " + d.Suggest
		}
		return d, refuse(d.Reason, "%s", detail)
	}
	return d, nil
}

// Propose plans a change against live state and records it as a PENDING
// proposal. Nothing is executed.
func (e *Engine) Propose(ctx context.Context, req Request) (store.Proposal, error) {
	if req.Origin != "human" && req.Origin != "agent" {
		return store.Proposal{}, refuse(store.CodeBadRequest, "origin %q may not propose; detector proposals come from mandates", req.Origin)
	}
	if req.Proposer.ISS == "" || req.Proposer.SUB == "" || !slices.Contains([]string{"oidc", "dev", "service"}, req.Proposer.AuthMethod) {
		return store.Proposal{}, refuse(store.CodeBadRequest, "the proposer is not an authenticated principal")
	}
	req.MandateID = ""
	return e.propose(ctx, req, nil)
}

func (e *Engine) propose(ctx context.Context, req Request, m *store.Mandate) (store.Proposal, error) {
	if err := e.activePolicy(ctx); err != nil {
		return store.Proposal{}, err
	}
	pl, err := e.plugin(string(req.Action))
	if err != nil {
		return store.Proposal{}, err
	}
	d, err := e.evaluate(ctx, pl, req.Namespace, req.Name)
	if err != nil {
		return store.Proposal{}, err
	}
	if m != nil && (d.Tier != policy.HOTLEligible || d.Rule.Name != m.RuleName || !pl.HOTLCapable()) {
		return store.Proposal{}, refuse("HITL_REQUIRED", "rule %s no longer delegates %s to mandate %s", d.Rule.Name, req.Action, m.ID)
	}
	id := store.NewID()
	env := Env{Live: e.cfg.Live, Policy: e.cfg.Policy, Rule: d.Rule, Now: e.now(), TransitionID: TransitionID(id), Mandate: m}
	plan, err := pl.Plan(ctx, env, store.Target{Namespace: req.Namespace, Kind: pl.Kind(), Name: req.Name}, req.Parameters)
	if err != nil {
		return store.Proposal{}, err
	}
	if m != nil && plan.Target.UID != m.Target.UID {
		return store.Proposal{}, refuse(CodeStateChanged, "%s was recreated since mandate %s was granted", req.Name, m.ID)
	}
	created := e.now()
	p := store.Proposal{
		ID: id, ClusterUID: e.cfg.ClusterUID, PolicyDigest: e.cfg.Policy.Digest(), RuleName: d.Rule.Name, Action: string(req.Action),
		Target: plan.Target, Tier: string(d.Tier), Origin: req.Origin, Proposer: req.Proposer, IntentRef: req.IntentRef,
		CanonicalizerVersion: jcs.Profile, RendererVersion: RendererVersion,
		CreatedAt: store.Timestamp(created),
		ExpiresAt: store.Timestamp(created.Add(time.Duration(e.cfg.Policy.Spec.Approvals.OneTime.ProposalTTLSeconds) * time.Second)),
	}
	if m != nil {
		p.MandateID, p.Tier = m.ID, string(policy.HOTLEligible)
	}
	if err := e.encode(&p, plan); err != nil {
		return store.Proposal{}, err
	}
	if err := e.cfg.Store.InsertProposal(ctx, p); err != nil {
		return store.Proposal{}, err
	}
	p.Status = "PENDING"
	return p, nil
}

// TransitionID is the correlation value written to the changed object.
func TransitionID(proposalID string) string { return "ok-tx-" + proposalID }

// encode stores the plan canonically and computes the review artifact and digests.
func (e *Engine) encode(p *store.Proposal, plan Plan) error {
	var err error
	field := func(v any) string {
		if err != nil {
			return ""
		}
		var s string
		s, err = canonicalJSON(v)
		return s
	}
	p.Parameters, p.Before, p.Expected, p.Request = field(plan.Parameters), field(plan.Before), field(plan.Expected), field(plan.Call)
	review := Object{
		"schema":     RendererVersion,
		"action":     p.Action,
		"rule":       p.RuleName,
		"tier":       p.Tier,
		"origin":     p.Origin,
		"target":     map[string]any{"namespace": p.Target.Namespace, "kind": p.Target.Kind, "name": p.Target.Name, "uid": p.Target.UID},
		"parameters": plan.Parameters,
		"expires_at": p.ExpiresAt,
		"intent_ref": p.IntentRef,
		"mandate_id": p.MandateID,
		"request":    plan.Call,
	}
	for k, v := range plan.Review {
		review[k] = v
	}
	p.ReviewArtifact = field(review)
	if err != nil {
		return err
	}
	if p.Digest, err = store.ProposalDigest(*p); err != nil {
		return err
	}
	p.ReviewDigest, err = store.ReviewDigest(p.ReviewArtifact)
	return err
}

// Decide records a human decision on a proposal, mandate or reconciliation.
// Principals are authenticated by the caller (Step 16); the store accepts only
// oidc and dev decisions and binds them to the subject's current digests.
// Reconciliation decisions go through DecideReconciliation, which checks the
// reconciler role.
func (e *Engine) Decide(ctx context.Context, d store.Decision) error {
	if d.SubjectType == "reconciliation" {
		return refuse(store.CodeBadRequest, "reconciliation decisions go through DecideReconciliation")
	}
	return e.cfg.Store.RecordDecision(ctx, d)
}

// Authorize turns the policy's required approvals into one-time authority.
func (e *Engine) Authorize(ctx context.Context, proposalID string) (store.Authorization, error) {
	return e.AuthorizeWithin(ctx, proposalID, 0)
}

// AuthorizeWithin is Authorize with a shorter lifetime when the approver asked
// for one: the authorization lasts min(maxTTL, policy TTL); maxTTL <= 0 means
// the policy TTL. An approver can shorten authority, never extend it.
func (e *Engine) AuthorizeWithin(ctx context.Context, proposalID string, maxTTL time.Duration) (store.Authorization, error) {
	if err := e.activePolicy(ctx); err != nil {
		return store.Authorization{}, err
	}
	a := e.cfg.Policy.Spec.Approvals.OneTime
	ttl := time.Duration(a.TTLSeconds) * time.Second
	if maxTTL > 0 && maxTTL < ttl {
		ttl = maxTTL
	}
	return e.cfg.Store.IssueAuthorization(ctx, proposalID, a.Required, ttl)
}

// MandateRequest asks for standing authority on one target.
type MandateRequest struct {
	Action             policy.Action
	Namespace, Name    string
	TTLSeconds         int
	MaxUses            int
	MinIntervalSeconds int
	RequestedBy        store.Principal
}

// RequestMandate records a PENDING_APPROVAL mandate bound to the target's
// current live state (pins). It is refused unless the rule is HOTL_ELIGIBLE,
// the limits are within policy, and the target is in a state a mandate may be
// granted for. A human approval and ActivateMandate make it ACTIVE.
func (e *Engine) RequestMandate(ctx context.Context, r MandateRequest) (store.Mandate, error) {
	if err := e.activePolicy(ctx); err != nil {
		return store.Mandate{}, err
	}
	pl, err := e.plugin(string(r.Action))
	if err != nil {
		return store.Mandate{}, err
	}
	if !pl.HOTLCapable() {
		return store.Mandate{}, refuse(policy.ReasonMandateNotAllowed, "%s is never delegated to a mandate", r.Action)
	}
	o, err := e.cfg.Live.Get(ctx, pl.Kind(), r.Namespace, r.Name)
	if errors.Is(err, ErrNotFound) {
		return store.Mandate{}, refuse(CodeTargetMissing, "%s %s/%s does not exist", pl.Kind(), r.Namespace, r.Name)
	}
	if err != nil {
		return store.Mandate{}, err
	}
	d := e.cfg.Policy.EvaluateMandate(r.Action, policy.Object{Namespace: r.Namespace, Name: r.Name,
		Labels: stringMap(o, "metadata", "labels"), Annotations: stringMap(o, "metadata", "annotations")},
		policy.MandateRequest{TTLSeconds: r.TTLSeconds, MaxUses: r.MaxUses, MinIntervalSeconds: r.MinIntervalSeconds})
	if !d.Allowed || d.Tier != policy.HOTLEligible {
		return store.Mandate{}, refuse(d.Reason, "mandate for %s on %s/%s", r.Action, r.Namespace, r.Name)
	}
	t := store.Target{Namespace: r.Namespace, Kind: pl.Kind(), Name: r.Name, UID: str(o, "metadata", "uid")}
	env := Env{Live: e.cfg.Live, Policy: e.cfg.Policy, Rule: d.Rule, Now: e.now()}
	pins, err := pl.Pins(ctx, env, t)
	if err != nil {
		return store.Mandate{}, err
	}
	m := store.Mandate{
		ID: store.NewID(), ClusterUID: e.cfg.ClusterUID, PolicyDigest: e.cfg.Policy.Digest(), RuleName: d.Rule.Name,
		Action: string(r.Action), Target: t, Pins: pins, Options: "{}", CanonicalizerVersion: jcs.Profile,
		RequestedBy: r.RequestedBy, CreatedAt: store.Timestamp(e.now()),
		TTLSeconds: r.TTLSeconds, MaxUses: r.MaxUses, MinIntervalSeconds: r.MinIntervalSeconds,
	}
	if m.Digest, err = store.MandateDigest(m); err != nil {
		return store.Mandate{}, err
	}
	if err := e.cfg.Store.InsertMandate(ctx, m); err != nil {
		return store.Mandate{}, err
	}
	m.Status = "PENDING_APPROVAL"
	return m, nil
}

// ActivateMandate activates an approved mandate; its TTL starts now.
func (e *Engine) ActivateMandate(ctx context.Context, id string) (store.Mandate, error) {
	if err := e.activePolicy(ctx); err != nil {
		return store.Mandate{}, err
	}
	return e.cfg.Store.ActivateMandate(ctx, id, e.cfg.Policy.Spec.Approvals.Mandate.Required)
}

// ExecuteAuthorized runs a proposal under its one-time authorization.
func (e *Engine) ExecuteAuthorized(ctx context.Context, proposalID, authorizationID string) (store.Operation, error) {
	return e.execute(ctx, store.ClaimRequest{ProposalID: proposalID, AuthorizationID: authorizationID})
}

// execute is spec/engine.md §5. It returns the operation once its submit result
// is recorded, or a refusal when nothing was claimed. It never submits twice.
func (e *Engine) execute(ctx context.Context, req store.ClaimRequest) (store.Operation, error) {
	req.ExecutorIdentity, req.Profile, req.Holder = e.cfg.Executor, e.cfg.Profile, e.cfg.Holder
	st := e.cfg.Store
	// T1: authority, digests, expiry, uses, interval, block, policy.
	if err := st.Preflight(ctx, req); err != nil {
		return store.Operation{}, err
	}
	p, err := st.Proposal(ctx, req.ProposalID)
	if err != nil {
		return store.Operation{}, err
	}
	if p.PolicyDigest != e.cfg.Policy.Digest() {
		return store.Operation{}, refuse(store.CodePolicyChanged, "proposal %s was made under another policy", p.ID)
	}
	var m *store.Mandate
	if req.MandateID != "" {
		mm, err := st.Mandate(ctx, req.MandateID)
		if err != nil {
			return store.Operation{}, err
		}
		m = &mm
	}
	// Revalidate outside any transaction, with the read identity.
	if err := e.revalidate(ctx, p, m); err != nil {
		e.event(ctx, "REVALIDATION_REFUSED", p, req, err)
		return store.Operation{}, err
	}
	// T2: the claim re-checks everything under the store lock and consumes the authority.
	op, err := st.Claim(ctx, req)
	if err != nil {
		return store.Operation{}, err
	}
	// From here the operation exists: its outcome is recorded even if ctx ends.
	ctx = context.WithoutCancel(ctx)
	deadline, err := e.authorityDeadline(ctx, p, req, m)
	if err != nil || !e.now().Before(deadline) {
		reason := "authority expired between claim and submission"
		if err != nil {
			reason = "authority unreadable after claim: " + err.Error()
		}
		return e.record(ctx, op, store.Result{Status: store.StatusNotSubmitted, Reason: reason})
	}
	var call APICall
	if err := strictJSON(p.Request, &call); err != nil {
		return e.record(ctx, op, store.Result{Status: store.StatusNotSubmitted, Reason: "stored request unreadable: " + err.Error()})
	}
	submitCtx, cancel := context.WithTimeout(ctx, e.cfg.SubmitTimeout)
	err = e.cfg.Writer.Do(submitCtx, call)
	cancel()
	return e.record(ctx, op, result(err))
}

// result turns the writer's answer into a recorded result.
func result(err error) store.Result {
	r := store.Result{Status: Classify(err)}
	var api *APIError
	switch {
	case err == nil:
		r.APIResult = `{"code":200}`
	case errors.As(err, &api):
		r.APIResult, _ = canonicalJSON(map[string]any{"code": api.Code, "message": api.Message})
		r.Reason = err.Error()
	default:
		r.Reason = err.Error()
	}
	return r
}

func (e *Engine) record(ctx context.Context, op store.Operation, r store.Result) (store.Operation, error) {
	if err := e.cfg.Store.RecordResult(ctx, op.ID, r); err != nil {
		// The operation stays EXECUTING: the block stays open and the next
		// start turns it into UNKNOWN. Nothing is retried.
		return op, fmt.Errorf("engine: recording the result of operation %s: %w", op.ID, err)
	}
	return e.cfg.Store.Operation(ctx, op.ID)
}

// authorityDeadline is the earliest expiry of the proposal and its authority.
func (e *Engine) authorityDeadline(ctx context.Context, p store.Proposal, req store.ClaimRequest, m *store.Mandate) (time.Time, error) {
	expires := []string{p.ExpiresAt}
	if req.AuthorizationID != "" {
		a, err := e.cfg.Store.Authorization(ctx, req.AuthorizationID)
		if err != nil {
			return time.Time{}, err
		}
		expires = append(expires, a.ExpiresAt)
	}
	if m != nil {
		expires = append(expires, m.ExpiresAt)
	}
	var deadline time.Time
	for i, s := range expires {
		t, err := store.ParseTimestamp(s)
		if err != nil {
			return time.Time{}, err
		}
		if i == 0 || t.Before(deadline) {
			deadline = t
		}
	}
	return deadline, nil
}

// revalidate re-evaluates the policy on the live target and re-plans: the
// fresh plan must be identical to the stored one (same object, same version,
// same request), and under a mandate it must still hold the pins.
func (e *Engine) revalidate(ctx context.Context, p store.Proposal, m *store.Mandate) error {
	pl, err := e.plugin(p.Action)
	if err != nil {
		return err
	}
	d, err := e.evaluate(ctx, pl, p.Target.Namespace, p.Target.Name)
	if err != nil {
		return err
	}
	if d.Rule.Name != p.RuleName || (m != nil && d.Tier != policy.HOTLEligible) {
		return refuse(store.CodePolicyChanged, "the target now matches rule %s at tier %s", d.Rule.Name, d.Tier)
	}
	env := Env{Live: e.cfg.Live, Policy: e.cfg.Policy, Rule: d.Rule, Now: e.now(), TransitionID: TransitionID(p.ID), Mandate: m}
	plan, err := pl.Plan(ctx, env, p.Target, p.Parameters)
	if err != nil {
		return err
	}
	fresh := p
	if err := e.encode(&fresh, plan); err != nil {
		return err
	}
	if fresh.Target != p.Target || fresh.Before != p.Before || fresh.Request != p.Request || fresh.Expected != p.Expected || fresh.Parameters != p.Parameters {
		return refuse(CodeStateChanged, "live state of %s/%s changed since proposal %s was made", p.Target.Namespace, p.Target.Name, p.ID)
	}
	return nil
}

func (e *Engine) event(ctx context.Context, kind string, p store.Proposal, req store.ClaimRequest, cause error) {
	payload := map[string]any{"code": Code(cause), "detail": cause.Error()}
	_, _ = e.cfg.Store.AppendEvent(ctx, store.Event{Kind: kind, Actor: e.cfg.Executor, ProposalID: p.ID,
		MandateID: req.MandateID, AuthorizationID: req.AuthorizationID, Payload: payload})
}

func strictJSON(s string, v any) error {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// planOf rebuilds a plan from a stored proposal, for verification.
func planOf(p store.Proposal) (Plan, error) {
	plan := Plan{Target: p.Target}
	for _, f := range []struct {
		raw string
		dst *any
	}{{p.Parameters, &plan.Parameters}, {p.Before, &plan.Before}, {p.Expected, &plan.Expected}} {
		if err := json.Unmarshal([]byte(f.raw), f.dst); err != nil {
			return plan, err
		}
	}
	return plan, strictJSON(p.Request, &plan.Call)
}

// Verify makes one verification attempt for an APPLIED_UNVERIFIED operation and
// returns its status afterwards: VERIFIED, still APPLIED_UNVERIFIED (try again
// later), or UNVERIFIED once policy.witness.verifyTimeoutSeconds have passed
// since the result (the block stays open; a mandate is suspended).
func (e *Engine) Verify(ctx context.Context, operationID string) (store.Status, error) {
	st := e.cfg.Store
	op, err := st.Operation(ctx, operationID)
	if err != nil {
		return "", err
	}
	if op.Status != store.StatusAppliedUnverified {
		return op.Status, nil
	}
	resultAt, err := store.ParseTimestamp(op.ResultAt)
	if err != nil {
		return op.Status, err
	}
	if !e.now().Before(resultAt.Add(time.Duration(e.cfg.Policy.Spec.Witness.VerifyTimeoutSeconds) * time.Second)) {
		if err := st.MarkUnverified(ctx, op.ID); err != nil {
			return op.Status, err
		}
		return store.StatusUnverified, nil
	}
	if e.cfg.Witness == nil {
		return op.Status, refuse(CodeNotVerifiable, "no witness configured")
	}
	p, err := st.Proposal(ctx, op.ProposalID)
	if err != nil {
		return op.Status, err
	}
	pl, err := e.plugin(p.Action)
	if err != nil {
		return op.Status, err
	}
	plan, err := planOf(p)
	if err != nil {
		return op.Status, err
	}
	req := ObservationRequest{OperationID: op.ID, Purpose: "verification", ClusterUID: op.ClusterUID,
		Target: TargetRef{Namespace: op.Target.Namespace, Kind: op.Target.Kind, Name: op.Target.Name}, Objects: pl.Observe(plan)}
	signed, err := e.cfg.Witness.Observe(ctx, req)
	if err != nil {
		return op.Status, fmt.Errorf("engine: witness: %w", err)
	}
	att, obs, err := e.accept(signed, req, op)
	if err != nil {
		_, _ = st.AppendEvent(ctx, store.Event{Kind: "WITNESS_REJECTED", Actor: e.cfg.Executor, OperationID: op.ID,
			Payload: map[string]any{"code": Code(err), "detail": err.Error()}})
		return op.Status, err
	}
	att.Verdict = "NOT_SATISFIED"
	if obs.TargetUID == op.Target.UID && pl.Satisfied(plan, op.TransitionID, obs.Observed) {
		att.Verdict = "SATISFIED"
	}
	if err := st.RecordAttestation(ctx, att); err != nil {
		return op.Status, err
	}
	if att.Verdict != "SATISFIED" {
		return op.Status, nil
	}
	if err := st.MarkVerified(ctx, op.ID, att.ID); err != nil {
		return op.Status, err
	}
	return store.StatusVerified, nil
}

// Pending lists the operations still awaiting verification (APPLIED_UNVERIFIED),
// so verification resumes after a restart.
func (e *Engine) Pending(ctx context.Context) ([]store.Operation, error) {
	blocks, err := e.cfg.Store.OpenBlocks(ctx)
	if err != nil {
		return nil, err
	}
	var out []store.Operation
	for _, b := range blocks {
		op, err := e.cfg.Store.Operation(ctx, b.OperationID)
		if err != nil {
			return nil, err
		}
		if op.Status == store.StatusAppliedUnverified {
			out = append(out, op)
		}
	}
	return out, nil
}

// DetectorOutcome reports what one detector pass did for one mandate.
type DetectorOutcome struct {
	MandateID string
	Healthy   bool
	Proposal  string
	Operation *store.Operation
	Refusal   error
}

// RunDetectors is one pass of the HOTL detector loop (spec/engine.md §7): each
// ACTIVE mandate is checked at most once per min_interval_seconds. Refusals
// are recorded as events and consume no use.
func (e *Engine) RunDetectors(ctx context.Context) ([]DetectorOutcome, error) {
	if err := e.activePolicy(ctx); err != nil {
		return nil, err
	}
	mandates, err := e.cfg.Store.ActiveMandates(ctx)
	if err != nil {
		return nil, err
	}
	var out []DetectorOutcome
	for _, m := range mandates {
		now := e.now()
		e.mu.Lock()
		last, seen := e.checked[m.ID]
		due := !seen || !now.Before(last.Add(time.Duration(m.MinIntervalSeconds)*time.Second))
		if due {
			e.checked[m.ID] = now
		}
		e.mu.Unlock()
		if !due {
			continue
		}
		o := e.detect(ctx, m)
		if o.Refusal != nil {
			_, _ = e.cfg.Store.AppendEvent(ctx, store.Event{Kind: "DETECTOR_REFUSED", Actor: e.cfg.Executor, MandateID: m.ID,
				ProposalID: o.Proposal, Payload: map[string]any{"code": Code(o.Refusal), "detail": o.Refusal.Error()}})
		}
		out = append(out, o)
	}
	return out, nil
}

func (e *Engine) detect(ctx context.Context, m store.Mandate) DetectorOutcome {
	o := DetectorOutcome{MandateID: m.ID}
	if m.PolicyDigest != e.cfg.Policy.Digest() {
		o.Refusal = refuse(store.CodePolicyChanged, "mandate %s was granted under another policy", m.ID)
		return o
	}
	pl, err := e.plugin(m.Action)
	if err != nil {
		o.Refusal = err
		return o
	}
	d, err := e.evaluate(ctx, pl, m.Target.Namespace, m.Target.Name)
	if err != nil {
		o.Refusal = err
		return o
	}
	if d.Rule.Name != m.RuleName || d.Tier != policy.HOTLEligible {
		o.Refusal = refuse("HITL_REQUIRED", "rule %s no longer delegates %s", d.Rule.Name, m.Action)
		return o
	}
	env := Env{Live: e.cfg.Live, Policy: e.cfg.Policy, Rule: d.Rule, Now: e.now(), Mandate: &m}
	params, err := pl.Detect(ctx, env, m)
	if err != nil {
		o.Refusal = err
		return o
	}
	if params == "" {
		o.Healthy = true
		_, _ = e.cfg.Store.AppendEvent(ctx, store.Event{Kind: "CHECK_HEALTHY", Actor: e.cfg.Executor, MandateID: m.ID,
			Payload: map[string]any{"action": m.Action, "target": m.Target.Namespace + "/" + m.Target.Name}})
		return o
	}
	p, err := e.propose(ctx, Request{Action: policy.Action(m.Action), Namespace: m.Target.Namespace, Name: m.Target.Name,
		Parameters: params, Origin: "detector", MandateID: m.ID,
		Proposer: store.Principal{ISS: "ok-control-plane", SUB: e.cfg.Executor, AuthMethod: "service"}}, &m)
	if err != nil {
		o.Refusal = err
		return o
	}
	o.Proposal = p.ID
	op, err := e.execute(ctx, store.ClaimRequest{ProposalID: p.ID, MandateID: m.ID})
	if err != nil && op.ID == "" {
		o.Refusal = err
		return o
	}
	o.Operation = &op
	if err != nil {
		o.Refusal = err
	}
	return o
}
