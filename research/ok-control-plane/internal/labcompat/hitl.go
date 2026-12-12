package labcompat

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/remote"
	"openkubes.org/research/ok-control-plane/internal/store"
)

// Ledger reads the store needs beyond store.Store.
type viewer interface {
	View(ctx context.Context, q store.ViewQuery) (store.View, error)
}

// Diagnoser answers inspect_deployment (read-only; no authority).
type Diagnoser interface {
	Inspect(ctx context.Context, name string) (json.RawMessage, error)
}

// HITL is the lab's HITL executor on the engine: the agent proposes and
// executes through /mcp, the local operator decides through the admin API.
type HITL struct {
	Engine         *engine.Engine
	Store          store.Store
	Diagnoser      Diagnoser
	ResourceReader engine.LiveReader
	Cluster        string
	// Agent is the principal of the /mcp client key; Operator that of the
	// admin key. Holding a key is the authentication (lab, D9: no OIDC).
	Agent, Operator store.Principal
	// ViewLimit bounds /state (default 256, the old proposal cap).
	ViewLimit int
	Now       func() time.Time
}

func (h *HITL) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// AgentPrincipal and OperatorPrincipal are the lab's fixed identities.
func AgentPrincipal() store.Principal {
	return store.Principal{ISS: "ok236-lab/client-key", SUB: "hitl-agent", AuthMethod: "service"}
}

func OperatorPrincipal() store.Principal {
	return store.Principal{ISS: "ok236-lab/operator-key", SUB: "local-operator", AuthMethod: "dev", Roles: []string{"approver", engine.RoleReconciler}}
}

// Handler serves :8080: /mcp (client key), /diagnose (diagnose key), /health.
func (h *HITL) Handler(clientKey, diagnoseKey string) http.Handler {
	mux := http.NewServeMux()
	withResources := func(tools []any) []any {
		if h.ResourceReader != nil {
			return append(tools, InspectResourceTool())
		}
		return tools
	}
	mux.Handle("/mcp", MCP(clientKey, func() []any { return withResources(ToolDefinitions()) }, h.Call, permissionHint))
	mux.Handle("/diagnose", MCP(diagnoseKey, func() []any { return withResources([]any{InspectDeploymentTool()}) },
		func(ctx context.Context, name string, args json.RawMessage) (any, error) {
			if name != "inspect_deployment" && !(name == "inspect_resource" && h.ResourceReader != nil) {
				return nil, fmt.Errorf("SCOPE_DENIED: diagnostic client is read-only")
			}
			return h.Call(ctx, name, args)
		}, ""))
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if _, bound, err := h.Store.Cluster(r.Context()); err != nil || !bound {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	})
	return mux
}

// Call runs one /mcp tool.
func (h *HITL) Call(ctx context.Context, name string, args json.RawMessage) (any, error) {
	switch name {
	case "inspect_resource":
		var in struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		}
		if err := remote.DecodeStrict(bytes.NewReader(args), &in); err != nil {
			return nil, err
		}
		if h.ResourceReader == nil {
			return nil, fmt.Errorf("inspection unavailable")
		}
		return InspectResource(ctx, h.ResourceReader, in.Kind, in.Name)
	case "inspect_deployment":
		var in struct {
			Name string `json:"name"`
		}
		if err := remote.DecodeStrict(bytes.NewReader(args), &in); err != nil {
			return nil, err
		}
		if h.Diagnoser == nil {
			return nil, fmt.Errorf("inspection unavailable")
		}
		return h.Diagnoser.Inspect(ctx, in.Name)
	case "propose_change":
		var in ToolChange
		if err := remote.DecodeStrict(bytes.NewReader(args), &in); err != nil {
			return nil, err
		}
		c, err := in.change()
		if err != nil {
			return nil, err
		}
		p, err := h.propose(ctx, c)
		if err != nil {
			return nil, err
		}
		return proposalView(p), nil
	case "execute_change":
		var in ExecuteArguments
		if err := remote.DecodeStrict(bytes.NewReader(args), &in); err != nil {
			return nil, err
		}
		c, err := in.ToolChange.change()
		if err != nil {
			return nil, err
		}
		p, err := h.execute(ctx, in.ID, in.Digest, c)
		if err != nil {
			return nil, err
		}
		return map[string]any{"proposal": p,
			"authorization": "The independent one-time CLI approval was validated and consumed BEFORE the API mutation. No further approval is needed or possible for this applied proposal.",
			"verification":  "APPLIED_NOT_VERIFIED means API acknowledgement only. The separate witness must confirm actual state; the executor records its signed observation and only then reports VERIFIED.",
			"next_step":     "Report the exact API result. Ask the operator to run make observe and make verify-evidence. Do not ask for another approval, retry execution, or invent APPLIED_VERIFIED/VERIFIED status."}, nil
	case "get_proposal":
		var in struct {
			ID string `json:"proposal_id"`
		}
		if err := remote.DecodeStrict(bytes.NewReader(args), &in); err != nil {
			return nil, err
		}
		ledger, err := h.Ledger(ctx)
		if err != nil {
			return nil, fmt.Errorf("PROPOSAL_NOT_FOUND")
		}
		p := ledger.Proposals[in.ID]
		if p == nil || p.Client != h.Agent.SUB {
			return nil, fmt.Errorf("PROPOSAL_NOT_FOUND")
		}
		return proposalStatusView(p, approvalCommand(ledger, p, h.now())), nil
	}
	return nil, fmt.Errorf("UNKNOWN_TOOL")
}

const missingApproval = "PERMISSION_REQUIRED: fresh one-time approval of exact action/resource/namespace"

// ApprovalGrantCommand formats a terminal grant for an already matched proposal.
// A proposal that ever received an authorization cannot receive a second one.
func ApprovalGrantCommand(ledger Ledger, p *Proposal, now time.Time) string {
	if p == nil || !idPattern.MatchString(p.ID) || !payloadDigestPattern.MatchString(p.Digest) ||
		p.Status != "PENDING" || !now.Before(p.Expires) {
		return ""
	}
	for _, grant := range ledger.Grants {
		if grant.Proposal == p.ID {
			return ""
		}
	}
	return fmt.Sprintf("make approval-grant PROPOSAL=%s DIGEST=%s TTL_SECONDS=120", p.ID, p.Digest)
}

// For the agent, offer the command only after a matching attempt lacked approval.
func approvalCommand(ledger Ledger, p *Proposal, now time.Time) string {
	for i := len(ledger.Events) - 1; i >= 0; i-- {
		event := ledger.Events[i]
		if event.Proposal == p.ID && event.Kind == "DENIED" {
			if event.Result == missingApproval {
				return ApprovalGrantCommand(ledger, p, now)
			}
			break
		}
	}
	return ""
}

// request maps an old change to an engine request.
func (h *HITL) request(c Change) (engine.Request, error) {
	r := engine.Request{Namespace: c.Namespace, Name: c.Name, Origin: "agent", Proposer: h.Agent}
	var params any
	switch c.Action {
	case scaleAction:
		r.Action, params = policy.ScaleDeployment, map[string]any{"replicas": *c.Replicas}
	case ingressAction:
		r.Action, params = policy.SetIngressBackend, map[string]any{"backend": c.Backend}
	case imageAction:
		container, image, _ := strings.Cut(c.Parameter, "=")
		r.Action, params = policy.SetDeploymentImage, map[string]any{"container": container, "image": image}
	case restoreAction:
		r.Action, params = policy.RestoreRollout, map[string]any{"revision": c.Parameter}
	default:
		return r, fmt.Errorf("UNSUPPORTED_ACTION")
	}
	raw, err := json.Marshal(params)
	r.Parameters = string(raw)
	return r, err
}

// proposeError keeps the old error vocabulary: argument and policy refusals are
// SCOPE_DENIED (the agent's hint says no approval can widen them).
func proposeError(err error) error {
	switch code := engine.Code(err); code {
	case engine.CodeNoChange:
		return fmt.Errorf("NO_CHANGE_REQUIRED")
	case engine.CodeTargetMissing, engine.CodeEngineFailed, store.CodeTargetBlocked, store.CodeNoActivePolicy, store.CodePolicyChanged, "REFUSED", "":
		return fmt.Errorf("%s: %v", nonEmpty(code, "PROPOSAL_FAILED"), err)
	default:
		return fmt.Errorf("SCOPE_DENIED: %s: %v", code, err)
	}
}

func nonEmpty(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func (h *HITL) propose(ctx context.Context, c Change) (*Proposal, error) {
	if err := validateChange(c); err != nil {
		return nil, err
	}
	req, err := h.request(c)
	if err != nil {
		return nil, err
	}
	p, err := h.Engine.Propose(ctx, req)
	if err != nil {
		return nil, proposeError(err)
	}
	return h.proposal(ctx, p.ID)
}

// deny records the old DENIED event and returns the reason as the error.
func (h *HITL) deny(ctx context.Context, proposalID, reason string) error {
	_, _ = h.Store.AppendEvent(ctx, store.Event{Kind: "DENIED", Actor: h.Agent.SUB, ProposalID: proposalID,
		Payload: map[string]any{"reason": reason}})
	return fmt.Errorf("%s", reason)
}

// execute keeps the old order of checks and error strings, then lets the
// engine claim, revalidate and submit. The engine decides; these checks only
// name the refusal the way the agents and drills expect.
func (h *HITL) execute(ctx context.Context, id, digest string, displayed Change) (*Proposal, error) {
	p, err := h.proposal(ctx, id)
	if err != nil || p.Client != h.Agent.SUB {
		return nil, fmt.Errorf("DISPLAYED_CHANGE_MISMATCH")
	}
	if !sameChange(p.Change, displayed) {
		return nil, fmt.Errorf("DISPLAYED_CHANGE_MISMATCH")
	}
	if digest != p.Digest {
		return nil, h.deny(ctx, id, "DIGEST_MISMATCH")
	}
	if err := validateChange(p.Change); err != nil {
		return nil, h.deny(ctx, id, err.Error())
	}
	if p.Status != "PENDING" {
		return nil, h.deny(ctx, id, "PROPOSAL_"+p.Status+": "+p.Reason)
	}
	if !h.now().Before(p.Expires) {
		return nil, h.deny(ctx, id, "PROPOSAL_EXPIRED")
	}
	auth, ok, err := h.Store.ProposalAuthorization(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, h.deny(ctx, id, missingApproval)
	}
	if auth.Status != "ISSUED" || auth.ProposalDigest != p.Digest {
		return nil, h.deny(ctx, id, "APPROVAL_INVALID_EXPIRED_REVOKED_OR_CONSUMED")
	}
	op, err := h.Engine.ExecuteAuthorized(ctx, id, auth.ID)
	if err != nil {
		switch code := engine.Code(err); code {
		case engine.CodeStateChanged, engine.CodeTargetMissing:
			return nil, h.deny(ctx, id, "TARGET_CHANGED")
		case store.CodeProposalExpired:
			return nil, h.deny(ctx, id, "PROPOSAL_EXPIRED")
		case store.CodeAuthorizationState, store.CodeAuthorizationExpiry:
			return nil, h.deny(ctx, id, "APPROVAL_INVALID_EXPIRED_REVOKED_OR_CONSUMED")
		default:
			return nil, h.deny(ctx, id, nonEmpty(code, "EXECUTION_REFUSED")+": "+err.Error())
		}
	}
	switch op.Status {
	case store.StatusAppliedUnverified, store.StatusVerified:
		return h.proposal(ctx, id)
	case store.StatusUnknown:
		return nil, fmt.Errorf("EXECUTION_UNKNOWN: %s", op.Reason)
	case store.StatusNotSubmitted:
		return nil, fmt.Errorf("EXECUTION_NOT_SUBMITTED: %s", op.Reason)
	default:
		return nil, fmt.Errorf("EXECUTION_%s: %s", op.Status, op.Reason)
	}
}

// proposal projects one proposal from a fresh view.
func (h *HITL) proposal(ctx context.Context, id string) (*Proposal, error) {
	l, err := h.Ledger(ctx)
	if err != nil {
		return nil, err
	}
	p, ok := l.Proposals[id]
	if !ok {
		return nil, fmt.Errorf("PROPOSAL_NOT_FOUND")
	}
	return p, nil
}

// Ledger projects the store into the old /state document.
func (h *HITL) Ledger(ctx context.Context) (Ledger, error) {
	v, ok := h.Store.(viewer)
	if !ok {
		return Ledger{}, fmt.Errorf("LEDGER_UNAVAILABLE: store has no view")
	}
	limit := h.ViewLimit
	if limit == 0 {
		limit = 256
	}
	view, err := v.View(ctx, store.ViewQuery{ProposerSUB: h.Agent.SUB, Limit: limit})
	if err != nil {
		return Ledger{}, fmt.Errorf("LEDGER_UNAVAILABLE: %w", err)
	}
	return project(view, h.Cluster)
}

// Admin serves the operator API on 127.0.0.1:9090: GET /state, POST /decision.
func (h *HITL) Admin(operatorKey string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !remote.Authorized(r, operatorKey) {
			respond(w, 401, map[string]string{"error": "OPERATOR_AUTH_REQUIRED"})
			return
		}
		if r.URL.Path == ReconciliationPath {
			serveReconciliation(w, r, h.Engine, h.Operator)
			return
		}
		if r.URL.Path == "/state" && r.Method == http.MethodGet {
			l, err := h.Ledger(r.Context())
			if err != nil {
				respond(w, 503, map[string]string{"error": err.Error()})
				return
			}
			l.ReconciliationCases, err = reconciliationCases(r.Context(), h.Store)
			if err != nil {
				respond(w, http.StatusServiceUnavailable, map[string]string{"error": "RECONCILIATION_UNAVAILABLE"})
				return
			}
			respond(w, 200, l)
			return
		}
		if r.URL.Path != "/decision" || r.Method != http.MethodPost {
			w.WriteHeader(404)
			return
		}
		var v DecisionRequest
		if err := remote.DecodeStrict(r.Body, &v); err != nil {
			respond(w, 400, map[string]string{"error": err.Error()})
			return
		}
		out, err := h.Decide(r.Context(), v)
		if err != nil {
			respond(w, 409, map[string]string{"error": err.Error()})
			return
		}
		respond(w, 200, out)
	})
}

// DecisionRequest is the old /decision body.
type DecisionRequest struct {
	Proposal string `json:"proposal_id"`
	Digest   string `json:"digest"`
	Mode     string `json:"mode"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
	TTL      int    `json:"ttl_seconds"`
	Grant    string `json:"approval_id"`
}

// Decide records the operator's decision through the engine. An approval
// issues a one-time authorization for ttl_seconds, capped by the policy (lab:
// 120 s) and by the proposal's expiry.
func (h *HITL) Decide(ctx context.Context, v DecisionRequest) (any, error) {
	if v.Decision == "revoke" {
		if err := h.Store.RevokeAuthorization(ctx, v.Grant, h.Operator); err != nil {
			if engine.Code(err) == store.CodeNotFound {
				return nil, fmt.Errorf("APPROVAL_NOT_FOUND")
			}
			return nil, fmt.Errorf("%s: %v", engine.Code(err), err)
		}
		return map[string]bool{"revoked": true}, nil
	}
	p, err := h.Store.Proposal(ctx, v.Proposal)
	if err != nil || p.Digest != v.Digest || p.Proposer.SUB != h.Agent.SUB {
		return nil, fmt.Errorf("PROPOSAL_MISMATCH")
	}
	expires, err := store.ParseTimestamp(p.ExpiresAt)
	if err != nil {
		return nil, err
	}
	if v.Decision == "approve" && p.Status == "AUTHORIZED" {
		return nil, fmt.Errorf("APPROVAL_ALREADY_EXISTS")
	}
	if p.Status != "PENDING" || !h.now().Before(expires) {
		return nil, fmt.Errorf("PROPOSAL_NOT_PENDING")
	}
	d := store.Decision{ID: store.NewID(), SubjectType: "proposal", SubjectID: p.ID, SubjectDigest: p.Digest, ReviewDigest: p.ReviewDigest, Actor: h.Operator}
	if v.Decision == "reject" {
		if v.Reason == "" {
			return nil, fmt.Errorf("REJECTION_REASON_REQUIRED")
		}
		d.Verdict, d.Reason = "reject", v.Reason
		if err := h.Engine.Decide(ctx, d); err != nil {
			return nil, fmt.Errorf("%s: %v", engine.Code(err), err)
		}
		return map[string]any{"decision": "reject", "approval": nil}, nil
	}
	if v.Decision != "approve" || v.Mode != "one-time" {
		return nil, fmt.Errorf("FRESH_ONE_TIME_APPROVAL_REQUIRED")
	}
	if v.TTL <= 0 || v.TTL > 120 {
		return nil, fmt.Errorf("APPROVAL_TTL_DENIED")
	}
	d.Verdict = "approve"
	if err := h.Engine.Decide(ctx, d); err != nil {
		return nil, fmt.Errorf("%s: %v", engine.Code(err), err)
	}
	a, err := h.Engine.AuthorizeWithin(ctx, p.ID, time.Duration(v.TTL)*time.Second)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", engine.Code(err), err)
	}
	g, err := grant(a, h.Operator.SUB)
	if err != nil {
		return nil, err
	}
	return map[string]any{"decision": "approve", "approval": g}, nil
}

// VerifyOnce makes one verification attempt for every applied operation and
// expires stale proposals and authorizations.
func (h *HITL) VerifyOnce(ctx context.Context, logf func(string, ...any)) {
	VerifyPending(ctx, h.Engine, h.Store, logf)
}

// Verifier runs VerifyOnce every interval until ctx ends.
func (h *HITL) Verifier(ctx context.Context, every time.Duration, logf func(string, ...any)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		h.VerifyOnce(ctx, logf)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
