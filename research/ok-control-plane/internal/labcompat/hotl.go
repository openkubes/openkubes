package labcompat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/jcs"
	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/remote"
	"openkubes.org/research/ok-control-plane/internal/store"
)

// RepairLedgerSchema is the old repair /state schema.
const RepairLedgerSchema = "ok236.repair-authorization/v1"

var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

// maxParallelMandates bounds the deployments holding a live mandate (old
// repair.go).
const maxParallelMandates = 10

// RepairOperatorPrincipal is the lab's fixed repair operator identity.
func RepairOperatorPrincipal() store.Principal {
	return store.Principal{ISS: "ok236-lab/repair-operator-key", SUB: "local-repair-operator", AuthMethod: "dev",
		Roles: []string{"approver", engine.RoleReconciler}}
}

// HOTL is the lab's repair tier on the engine (D11). The engine's detector
// loop alone decides and executes repairs under an ACTIVE mandate; the agent
// only reads (inspect_repair) and the operator grants, revokes and stops.
type HOTL struct {
	Engine    *engine.Engine
	Store     store.Store
	Observer  *RepairObserver // the executor's own read for grants and inspection
	Executor  string          // executor identity: the proposer of detector proposals
	Cluster   string
	Operator  store.Principal
	ViewLimit int
	Now       func() time.Time

	mu     sync.Mutex
	cursor string
}

func (h *HOTL) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// RepairMandate is the old mandate shape, plus the engine's status.
type RepairMandate struct {
	AllowRestore       bool      `json:"allow_restore,omitempty"`
	DeploymentName     string    `json:"deployment_name,omitempty"`
	ID                 string    `json:"id"`
	Mode               string    `json:"mode"`
	Action             string    `json:"action"`
	Namespace          string    `json:"namespace"`
	NamePattern        string    `json:"name_pattern"`
	OwnerUID           string    `json:"owner_deployment_uid"`
	SpecDigest         string    `json:"spec_digest"`
	TemplateDigest     string    `json:"template_digest"`
	PDBUID             string    `json:"pdb_uid"`
	PDBDigest          string    `json:"pdb_digest"`
	Issuer             string    `json:"issuer_key_id"`
	Issued             time.Time `json:"issued_at"`
	Expires            time.Time `json:"expires_at"`
	Revoked            bool      `json:"revoked"`
	MaxUses            int       `json:"max_uses"`
	Uses               int       `json:"uses"`
	MinIntervalSeconds int       `json:"min_interval_seconds"`
	Status             string    `json:"status"`
	StatusReason       string    `json:"status_reason,omitempty"`
	Digest             string    `json:"digest"`
	Binding            string    `json:"binding,omitempty"`
}

// RepairRestore is the restore detail of an operation.
type RepairRestore struct {
	Revision         string `json:"revision"`
	RestoredTemplate string `json:"restored_template_digest"`
}

// RepairOperation is one detector proposal and its operation in the old shape.
type RepairOperation struct {
	Restore       *RepairRestore `json:"restore,omitempty"`
	ID            string         `json:"id"`
	OperationID   string         `json:"engine_operation_id,omitempty"`
	Client        string         `json:"client"`
	Cluster       string         `json:"cluster_uid"`
	Action        string         `json:"action"`
	Namespace     string         `json:"namespace"`
	MandateID     string         `json:"mandate_id"`
	Before        RepairSnapshot `json:"before"`
	Pod           RepairPod      `json:"pod"`
	Digest        string         `json:"digest"`
	Created       time.Time      `json:"created_at"`
	Expires       time.Time      `json:"expires_at"`
	Status        string         `json:"status"`
	Reason        string         `json:"reason,omitempty"`
	Witness       *RepairWitness `json:"independent_readback,omitempty"`
	Submission    *RepairPod     `json:"submission_target,omitempty"`
	Request       map[string]any `json:"eviction_request,omitempty"`
	RequestDigest string         `json:"request_digest,omitempty"`
}

// RepairEvent is one old repair ledger event.
type RepairEvent struct {
	At            time.Time `json:"at"`
	Kind          string    `json:"kind"`
	Mandate       string    `json:"mandate_id,omitempty"`
	Operation     string    `json:"operation_id,omitempty"`
	Digest        string    `json:"digest,omitempty"`
	Identity      string    `json:"identity"`
	Result        string    `json:"result,omitempty"`
	RequestDigest string    `json:"request_digest,omitempty"`
}

// RepairLedger is the old repair /state document, projected from the store,
// plus the engine marker and the witness's signed verdicts per operation.
type RepairLedger struct {
	Schema              string                      `json:"schema"`
	Engine              string                      `json:"engine"`
	Cluster             string                      `json:"cluster_uid"`
	Stopped             bool                        `json:"stopped"`
	Active              string                      `json:"current_mandate_id"`
	LastSubmit          time.Time                   `json:"last_submission_at"`
	Mandates            map[string]*RepairMandate   `json:"mandates"`
	Operations          map[string]*RepairOperation `json:"operations"`
	Events              []RepairEvent               `json:"events"`
	Verifications       map[string][]Verification   `json:"verifications"`
	ReconciliationCases []ReconciliationCase        `json:"reconciliation_cases,omitempty"`
}

func oldRepairAction(a string) string {
	if a == string(policy.RestoreRollout) {
		return restoreAction
	}
	return repairAction
}

func repairMandate(m store.Mandate) *RepairMandate {
	var pins map[string]string
	_ = json.Unmarshal([]byte(m.Pins), &pins)
	issued := ts(m.ActivatedAt)
	if m.ActivatedAt == "" {
		issued = ts(m.CreatedAt)
	}
	r := &RepairMandate{ID: m.ID, Mode: "standing", Action: oldRepairAction(m.Action), Namespace: m.Target.Namespace,
		DeploymentName: m.Target.Name, NamePattern: repairPodPattern(m.Target.Name).String(), OwnerUID: m.Target.UID,
		SpecDigest: pins["spec_digest"], TemplateDigest: pins["template_digest"], PDBUID: pins["pdb_uid"], PDBDigest: pins["pdb_spec_digest"],
		Issuer: m.RequestedBy.SUB, Issued: issued, Expires: ts(m.ExpiresAt), MaxUses: m.MaxUses, Uses: m.Uses,
		MinIntervalSeconds: m.MinIntervalSeconds, Status: m.Status, StatusReason: m.StatusReason, Digest: m.Digest,
		AllowRestore: m.Action == string(policy.RestoreRollout)}
	r.Revoked = m.Status != "ACTIVE" && m.Status != "PENDING_APPROVAL"
	if m.ExpiresAt == "" {
		r.Expires = issued.Add(time.Duration(m.TTLSeconds) * time.Second)
	}
	if r.PDBUID != "" {
		r.Binding = Binding(r.OwnerUID, r.SpecDigest, r.PDBUID, r.PDBDigest)
	}
	return r
}

func decodeMap(s string) map[string]any {
	var m map[string]any
	_ = json.Unmarshal([]byte(s), &m)
	return m
}

func asString(v any) string { s, _ := v.(string); return s }

func asInt(v any) int {
	f, _ := v.(float64)
	return int(f)
}

// repairBefore maps a plan's before-state to the old snapshot.
func repairBefore(p store.Proposal) (RepairSnapshot, RepairPod) {
	b := decodeMap(p.Before)
	s := RepairSnapshot{DeploymentName: p.Target.Name, At: ts(p.CreatedAt), DeploymentUID: p.Target.UID, Generation: int64(asInt(b["generation"]))}
	var pod RepairPod
	if p.Action == string(policy.RestoreRollout) {
		s.SpecDigest, s.TemplateDigest = asString(b["spec_digest"]), asString(b["template_digest"])
		return s, pod
	}
	d, _ := b["deployment"].(map[string]any)
	s.SpecDigest, s.PDBUID, s.PDBDigest = asString(d["spec_digest"]), asString(d["pdb_uid"]), asString(d["pdb_spec_digest"])
	pdb, _ := b["pdb"].(map[string]any)
	s.CurrentHealthy, s.DesiredHealthy = asInt(pdb["currentHealthy"]), asInt(pdb["desiredHealthy"])
	c, _ := b["pod"].(map[string]any)
	pod = RepairPod{Name: asString(c["name"]), UID: asString(c["uid"]), Version: asString(c["resourceVersion"]),
		Ready: c["ready"] == true, Failure: asString(c["signal"]), Phase: "Running"}
	pod.Fault = pod.Failure == "fixture-exit-code"
	return s, pod
}

// readback turns a signed observation into the old independent readback.
func readback(a store.Attestation, name string) *RepairWitness {
	var observed [][]map[string]any
	if json.Unmarshal([]byte(a.Observed), &observed) != nil {
		return nil
	}
	s := RepairSnapshot{DeploymentName: name, At: ts(a.ObservedAt)}
	for _, objects := range observed {
		for _, o := range objects {
			switch o["kind"] {
			case "Deployment", nil:
				if field(o, "spec", "template") != nil && str(o, "metadata", "name") == name {
					s.DeploymentUID = str(o, "metadata", "uid")
					s.Generation, s.SpecDigest, s.TemplateDigest = int64(integer(o, "metadata", "generation")), engine.SpecDigest(o), engine.TemplateDigest(o)
					s.DeploymentReplicas = integer(o, "spec", "replicas")
					continue
				}
				if field(o, "spec", "containers") == nil {
					continue
				}
				fallthrough
			case "Pod":
				pod := RepairPod{Name: str(o, "metadata", "name"), UID: str(o, "metadata", "uid"), Version: str(o, "metadata", "resourceVersion"),
					Deleting: field(o, "metadata", "deletionTimestamp") != nil, Phase: str(o, "status", "phase")}
				conditions, _ := field(o, "status", "conditions").([]any)
				for _, item := range conditions {
					if c, _ := item.(map[string]any); c["type"] == "Ready" {
						pod.Ready = c["status"] == "True"
					}
				}
				_, pod.Owner = controller(o, "ReplicaSet")
				s.Pods = append(s.Pods, pod)
			}
		}
	}
	return &RepairWitness{Identity: a.WitnessIdentity, Cluster: a.ClusterUID, At: ts(a.ObservedAt), Observed: s}
}

var repairEventKinds = map[string]string{
	"MANDATE_ACTIVATED": "ISSUED", "MANDATE_REVOKED": "REVOKED", "EXECUTING": "AUTHORIZED_INTENT",
	"RESULT": "EXECUTION_RESULT", "VERIFIED": "INDEPENDENT_READBACK", "UNVERIFIED": "INDEPENDENT_READBACK",
	"DETECTOR_REFUSED": "DENIED",
}

func (h *HOTL) view(ctx context.Context) (store.View, error) {
	limit := h.ViewLimit
	if limit == 0 {
		limit = 200
	}
	return h.Store.View(ctx, store.ViewQuery{ProposerSUB: h.Executor, Limit: limit, Mandates: true})
}

// Ledger projects the store into the old repair /state document.
func (h *HOTL) Ledger(ctx context.Context) (RepairLedger, error) {
	v, err := h.view(ctx)
	if err != nil {
		return RepairLedger{}, err
	}
	return projectRepair(v, h.Cluster), nil
}

func projectRepair(v store.View, cluster string) RepairLedger {
	l := RepairLedger{Schema: RepairLedgerSchema, Engine: "ok-control-plane", Cluster: cluster, Stopped: true,
		Mandates: map[string]*RepairMandate{}, Operations: map[string]*RepairOperation{}, Events: []RepairEvent{},
		Verifications: map[string][]Verification{}}
	var latest *store.Mandate
	for i, m := range v.Mandates {
		l.Mandates[m.ID] = repairMandate(m)
		if m.Status == "ACTIVE" {
			l.Stopped = false
		}
		// current: the newest ACTIVE mandate, else the newest one ever activated.
		newer := latest == nil || (m.Status == "ACTIVE") != (latest.Status == "ACTIVE") && m.Status == "ACTIVE" ||
			(m.Status == "ACTIVE") == (latest.Status == "ACTIVE") && m.ActivatedAt > latest.ActivatedAt
		if m.ActivatedAt != "" && newer {
			latest = &v.Mandates[i]
		}
		if t := ts(m.LastSubmissionAt); t.After(l.LastSubmit) {
			l.LastSubmit = t
		}
	}
	if latest != nil {
		l.Active = latest.ID
	}
	ops := map[string]store.Operation{}
	opProposal := map[string]string{}
	for _, op := range v.Operations {
		ops[op.ProposalID], opProposal[op.ID] = op, op.ProposalID
	}
	digests := map[string]string{}
	for _, p := range v.Proposals {
		if p.MandateID == "" {
			continue
		}
		before, pod := repairBefore(p.Proposal)
		r := &RepairOperation{ID: p.ID, Client: p.Origin, Cluster: p.ClusterUID, Action: oldRepairAction(p.Action), Namespace: p.Target.Namespace,
			MandateID: p.MandateID, Before: before, Pod: pod, Digest: p.Digest, Created: ts(p.CreatedAt), Expires: ts(p.ExpiresAt),
			Status: p.Status, Reason: p.StatusReason}
		if p.Action == string(policy.RestoreRollout) {
			r.Restore = &RepairRestore{Revision: asString(decodeMap(p.Parameters)["revision"]),
				RestoredTemplate: asString(decodeMap(p.Expected)["template_digest"])}
		}
		if op, ok := ops[p.ID]; ok {
			r.OperationID, r.Status, r.Reason, r.RequestDigest = op.ID, string(op.Status), op.Reason, op.RequestDigest
			r.Request = decodeMap(op.Request)
			if r.Restore == nil {
				target := pod
				r.Submission = &target
			}
		}
		l.Operations[p.ID] = r
		digests[p.ID] = p.Digest
	}
	for _, a := range v.Attestations {
		pid := opProposal[a.OperationID]
		r := l.Operations[pid]
		if r == nil {
			continue
		}
		l.Verifications[pid] = append(l.Verifications[pid], Verification{AttestationID: a.ID, Purpose: a.Purpose, Witness: a.WitnessIdentity,
			KeyID: a.KeyID, ObservedAt: ts(a.ObservedAt), PayloadDigest: a.PayloadDigest, Verdict: a.Verdict})
		if a.Verdict == "SATISFIED" || r.Witness == nil {
			if w := readback(a, r.Before.DeploymentName); w != nil && (a.Verdict == "SATISFIED" || r.Status != string(store.StatusVerified)) {
				r.Witness = w
			}
		}
	}
	for _, r := range l.Operations {
		if r.Status != string(store.StatusVerified) && r.Status != string(store.StatusUnverified) {
			r.Witness = nil // a NOT_SATISFIED read of an operation still converging proves nothing yet
		}
	}
	events := slices.Clone(v.Events)
	slices.SortFunc(events, func(a, b store.EventRecord) int { return int(a.Seq - b.Seq) })
	seen := map[int64]bool{}
	for _, e := range events {
		if seen[e.Seq] || e.Event.Kind == "CHECK_HEALTHY" || e.Event.Kind == "ATTESTED" {
			continue
		}
		seen[e.Seq] = true
		pid := e.Event.ProposalID
		if pid == "" {
			pid = opProposal[e.Event.OperationID]
		}
		if pid != "" && l.Operations[pid] == nil {
			continue // a HITL proposal of the same store
		}
		ev := RepairEvent{At: ts(e.At), Kind: e.Event.Kind, Mandate: e.Event.MandateID, Operation: pid, Digest: digests[pid], Identity: e.Event.Actor}
		if k, ok := repairEventKinds[e.Event.Kind]; ok {
			ev.Kind = k
		}
		pl := e.Event.Payload
		switch e.Event.Kind {
		case "DETECTOR_REFUSED":
			ev.Result = asString(pl["code"])
		case "RESULT":
			ev.Result = asString(pl["status"])
		case "VERIFIED", "UNVERIFIED":
			ev.Result = e.Event.Kind
		case "MANDATE_REVOKED":
			ev.Result = asString(pl["reason"])
		}
		if e.Event.Kind == "EXECUTING" || e.Event.Kind == "RESULT" {
			if r := l.Operations[pid]; r != nil {
				ev.RequestDigest = r.RequestDigest
			}
		}
		if ev.Mandate == "" && pid != "" {
			ev.Mandate = l.Operations[pid].MandateID
		}
		l.Events = append(l.Events, ev)
	}
	return l
}

// GrantRequest is the old POST /grant body.
type GrantRequest struct {
	Deployment   string `json:"deployment,omitempty"`
	Binding      string `json:"binding,omitempty"`
	AllowRestore bool   `json:"allow_restore,omitempty"`
	TTL          int    `json:"ttl_seconds"`
	Uses         int    `json:"max_uses"`
	Interval     int    `json:"min_interval_seconds"`
}

func refusal(err error) error {
	var r *engine.Refusal
	if errors.As(err, &r) {
		return fmt.Errorf("%s: %s", r.Code, r.Detail)
	}
	var sr *store.Refusal
	if errors.As(err, &sr) {
		return fmt.Errorf("%s: %s", sr.Code, sr.Detail)
	}
	return err
}

// Grant issues a standing mandate for one deployment: the operator's review
// (binding) must still match, the engine records the mandate bound to its own
// live pins, the operator's approval is recorded and the mandate activated.
// Eviction is the default; allow_restore grants the pinned restore instead
// (one ACTIVE mandate per target).
func (h *HOTL) Grant(ctx context.Context, g GrantRequest) (*RepairMandate, error) {
	if g.TTL < 60 || g.TTL > 3600 || // the store keeps mandates between 60 s and 1 h
		g.Uses < 1 || g.Uses > 10 || g.Interval < 60 || g.Interval > 3600 {
		return nil, fmt.Errorf("MANDATE_LIMITS_DENIED")
	}
	name := repairDeployment(g.Deployment)
	s, err := h.Observer.Observe(ctx, name)
	if err != nil {
		return nil, err
	}
	if s.DeploymentUID == "" || s.PDBUID == "" || s.TemplateDigest == "" || s.SpecDigest == "" || s.PDBDigest == "" ||
		len(s.Pods) < 2 || len(s.Pods) != s.DeploymentReplicas {
		return nil, fmt.Errorf("MANDATE_BASELINE_NOT_PROVEN")
	}
	if g.Binding != "" && g.Binding != s.Binding {
		return nil, fmt.Errorf("MANDATE_REVIEW_CHANGED: review the current deployment again")
	}
	if name != repairName {
		for _, p := range s.Pods {
			if !p.Ready || p.Deleting || p.Phase != "Running" {
				return nil, fmt.Errorf("MANDATE_BASELINE_NOT_HEALTHY: establish a healthy rollout before granting")
			}
		}
	}
	active, err := h.Store.ActiveMandates(ctx)
	if err != nil {
		return nil, err
	}
	parallel := 0
	for _, m := range active {
		if m.Target.Name != name {
			parallel++
		}
	}
	if parallel >= maxParallelMandates {
		return nil, fmt.Errorf("MANDATE_PARALLEL_LIMIT: at most %d deployments can hold a standing mandate; revoke one first", maxParallelMandates)
	}
	action := policy.EvictUnhealthyPod
	if g.AllowRestore {
		action = policy.RestoreRollout
	}
	m, err := h.Engine.RequestMandate(ctx, engine.MandateRequest{Action: action, Namespace: labNamespace, Name: name,
		TTLSeconds: g.TTL, MaxUses: g.Uses, MinIntervalSeconds: g.Interval, RequestedBy: h.Operator})
	if err != nil {
		return nil, refusal(err)
	}
	// The engine pinned what it read itself; the review must describe the same
	// deployment and budget, or the human approved something else.
	after, err := h.Observer.Observe(ctx, name)
	if err == nil && after.Binding != s.Binding {
		err = fmt.Errorf("MANDATE_REVIEW_CHANGED: review the current deployment again")
	}
	if err == nil && action == policy.EvictUnhealthyPod {
		if d, derr := jcs.Digest([]byte(m.Pins)); derr != nil || d != s.Binding {
			err = fmt.Errorf("MANDATE_REVIEW_CHANGED: review the current deployment again")
		}
	}
	verdict, reason := "approve", ""
	if err != nil {
		verdict, reason = "reject", err.Error()
	}
	if derr := h.Engine.Decide(ctx, store.Decision{ID: store.NewID(), SubjectType: "mandate", SubjectID: m.ID, SubjectDigest: m.Digest,
		Verdict: verdict, Reason: reason, Actor: h.Operator}); derr != nil {
		return nil, refusal(derr)
	}
	if err != nil {
		return nil, err
	}
	// Supersede the deployment's previous mandate only once the new one is
	// approved: one ACTIVE mandate per target.
	for _, old := range active {
		if old.Target.Name == name {
			if err := h.Store.RevokeMandate(ctx, old.ID, h.Operator, "superseded"); err != nil {
				return nil, refusal(err)
			}
		}
	}
	m, err = h.Engine.ActivateMandate(ctx, m.ID)
	if err != nil {
		return nil, refusal(err)
	}
	return repairMandate(m), nil
}

// Revoke revokes one mandate.
func (h *HOTL) Revoke(ctx context.Context, id string) (*RepairMandate, error) {
	if err := h.Store.RevokeMandate(ctx, id, h.Operator, "revoked by the operator"); err != nil {
		return nil, refusal(err)
	}
	m, err := h.Store.Mandate(ctx, id)
	if err != nil {
		return nil, refusal(err)
	}
	return repairMandate(m), nil
}

// Stop revokes every ACTIVE mandate. The detector loop then has nothing to act on.
func (h *HOTL) Stop(ctx context.Context) error {
	active, err := h.Store.ActiveMandates(ctx)
	if err != nil {
		return err
	}
	for _, m := range active {
		if err := h.Store.RevokeMandate(ctx, m.ID, h.Operator, "MANDATE_REVOKED_OR_STOPPED"); err != nil {
			return refusal(err)
		}
	}
	return nil
}

// Admin serves the operator API on the loopback listener: GET /state, POST
// /grant, /revoke and /stop.
func (h *HOTL) Admin(operatorKey string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !remote.Authorized(r, operatorKey) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == ReconciliationPath:
			serveReconciliation(w, r, h.Engine, h.Operator)
		case r.Method == http.MethodGet && r.URL.Path == "/state":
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
		case r.Method == http.MethodPost && r.URL.Path == "/stop":
			if err := h.Stop(r.Context()); err != nil {
				respond(w, 409, map[string]string{"error": err.Error()})
				return
			}
			respond(w, 200, map[string]bool{"stopped": true})
		case r.Method == http.MethodPost && r.URL.Path == "/revoke":
			var v struct {
				ID string `json:"mandate_id"`
			}
			if err := remote.DecodeStrict(r.Body, &v); err != nil || !idPattern.MatchString(v.ID) {
				respond(w, 400, map[string]string{"error": "invalid mandate_id"})
				return
			}
			m, err := h.Revoke(r.Context(), v.ID)
			if err != nil {
				respond(w, 409, map[string]string{"error": err.Error()})
				return
			}
			respond(w, 200, m)
		case r.Method == http.MethodPost && r.URL.Path == "/grant":
			var v GrantRequest
			if err := remote.DecodeStrict(r.Body, &v); err != nil {
				respond(w, 400, map[string]string{"error": err.Error()})
				return
			}
			m, err := h.Grant(r.Context(), v)
			if err != nil {
				respond(w, 409, map[string]string{"error": err.Error()})
				return
			}
			respond(w, 200, m)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

// RepairToolDefinitions is the agent's only repair tool after D11: a read.
func RepairToolDefinitions() []any {
	return []any{map[string]any{"name": "inspect_repair",
		"description": "Read the selected deployment in kagent-lab and the repair tier's recorded outcome. Pass name selected for the deployment of the current mandate. " +
			"This tool only reads. Repairs are decided and executed by the control plane's deterministic detector under a human-issued standing mandate, " +
			"and verified by a separate witness; no agent call can start, retry or authorize one. Copy final_response verbatim.",
		"inputSchema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"namespace", "name"},
			"properties": map[string]any{"namespace": map[string]string{"type": "string"}, "name": map[string]string{"type": "string"}}}}}
}

const repairHint = "A human must issue a narrow revocable repair mandate through make mandate-grant. The agent cannot repair, grant rights, retry or ask for standing authority."

// Handler serves :8080: /mcp (client key) and /health.
func (h *HOTL) Handler(clientKey string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/mcp", MCP(clientKey, RepairToolDefinitions, h.Call, repairHint))
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	return mux
}

// Call runs one agent tool call. Every former write tool is refused.
func (h *HOTL) Call(ctx context.Context, name string, args json.RawMessage) (any, error) {
	if name != "inspect_repair" {
		return nil, fmt.Errorf("UNSUPPORTED_REPAIR_TOOL: repairs run only under the control plane's detector")
	}
	var v struct {
		Namespace string `json:"namespace"`
		Name      string `json:"name"`
	}
	if err := remote.DecodeStrict(bytes.NewReader(args), &v); err != nil {
		return nil, err
	}
	if v.Namespace != labNamespace {
		return nil, fmt.Errorf("SCOPE_DENIED: namespace")
	}
	return h.Inspect(ctx, v.Name)
}

// selected resolves "selected" to the deployments of the ACTIVE mandates in
// rotation, like the old cursor.
// mandated lists the deployments under an ACTIVE mandate, sorted.
func (h *HOTL) mandated(ctx context.Context) ([]string, error) {
	active, err := h.Store.ActiveMandates(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, m := range active {
		if !slices.Contains(names, m.Target.Name) {
			names = append(names, m.Target.Name)
		}
	}
	slices.Sort(names)
	if len(names) == 0 {
		return nil, fmt.Errorf("NO_ACTIVE_MANDATE: %s", repairHint)
	}
	return names, nil
}

func (h *HOTL) selected(ctx context.Context) (string, []string, error) {
	names, err := h.mandated(ctx)
	if err != nil {
		return "", nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	next := names[0]
	for i, n := range names {
		if n == h.cursor {
			next = names[(i+1)%len(names)]
		}
	}
	h.cursor = next
	return next, names, nil
}

// Inspect reports the deployment's live state and the latest recorded repair
// under its mandates. It reads only; the report is never status input.
func (h *HOTL) Inspect(ctx context.Context, name string) (map[string]any, error) {
	var checked []string
	var err error
	if name == "selected" {
		if name, checked, err = h.selected(ctx); err != nil {
			return nil, err
		}
	} else {
		// Least privilege: the agent reads only deployments a human mandated.
		names, err := h.mandated(ctx)
		if err != nil {
			return nil, err
		}
		if name = repairDeployment(name); !slices.Contains(names, name) {
			return nil, fmt.Errorf("SCOPE_DENIED: deployment")
		}
	}
	s, err := h.Observer.Observe(ctx, name)
	if err != nil {
		return nil, err
	}
	l, err := h.Ledger(ctx)
	if err != nil {
		return nil, err
	}
	var last *RepairOperation
	for _, op := range l.Operations {
		if l.Mandates[op.MandateID] != nil && l.Mandates[op.MandateID].DeploymentName == name && (last == nil || op.Created.After(last.Created)) {
			last = op
		}
	}
	var refused *RepairEvent
	for i := len(l.Events) - 1; i >= 0; i-- {
		e := l.Events[i]
		if e.Kind == "DENIED" && e.Operation == "" && l.Mandates[e.Mandate] != nil && l.Mandates[e.Mandate].DeploymentName == name {
			refused = &l.Events[i]
			break
		}
	}
	healthy := len(s.Pods) > 0 && len(s.Pods) == s.DeploymentReplicas
	for _, p := range s.Pods {
		healthy = healthy && p.Ready && !p.Deleting && p.Phase == "Running"
	}
	status, requestError := "HEALTHY", ""
	switch {
	case last != nil && last.Status == string(store.StatusAppliedUnverified):
		status = last.Status // applied, the witness has not confirmed it yet
	case healthy:
	case refused != nil && (last == nil || refused.At.After(last.Created)):
		status, requestError = "DENIED", refused.Result
	default:
		status = "REPAIR_PENDING"
	}
	report := repairModelReport(status, last, s, requestError)
	if len(checked) > 1 {
		line := "\nChecked mandated deployments: " + strings.Join(checked, ", ") + "."
		report.FinalReport += line
		report.FinalResponse.FinalReport += line
	}
	out := map[string]any{"status": status, "namespace": labNamespace, "deployment": name,
		"observed": map[string]any{"deployment_name": name, "deployment_desired_replicas": s.DeploymentReplicas, "pdb_required_healthy": s.DesiredHealthy},
		"outcome":  report.Outcome, "final_report": report.FinalReport, "final_response": report.FinalResponse,
		"next_step": "Copy final_response verbatim. The detector repairs under the mandate; never ask for approval or retry."}
	if last != nil {
		out["last_operation"] = map[string]any{"id": last.ID, "status": last.Status, "action": last.Action, "created_at": last.Created,
			"verified_by_witness": last.Status == string(store.StatusVerified) && last.Witness != nil}
	}
	if requestError != "" {
		out["request_error"] = requestError
	}
	return out, nil
}

// FinalResponse is the one-field object the agent copies.
type FinalResponse struct {
	FinalReport string `json:"final_report"`
}

// RepairOutcome is the old structured outcome (schema ok236.model-outcome/v1).
type RepairOutcome struct {
	Schema             string    `json:"schema"`
	Status             string    `json:"operation_status"`
	RequestError       string    `json:"request_error,omitempty"`
	Verified           bool      `json:"verified"`
	ObservationSource  string    `json:"observation_source"`
	ObservedAt         time.Time `json:"observed_at"`
	DeploymentReplicas *int      `json:"deployment_desired_replicas"`
	ReadyPods          int       `json:"ready_pods"`
	ObservedPods       int       `json:"observed_pods"`
	PDBRequiredHealthy int       `json:"pdb_required_healthy"`
	LastOperation      string    `json:"last_operation_status,omitempty"`
}

// ModelReport is the report the agent copies (old reporting.go shape).
type ModelReport struct {
	FinalResponse FinalResponse `json:"final_response"`
	FinalReport   string        `json:"final_report"`
	Outcome       RepairOutcome `json:"outcome"`
}

func repairModelReport(status string, last *RepairOperation, s RepairSnapshot, requestError string) ModelReport {
	o := RepairOutcome{Schema: "ok236.model-outcome/v1", Status: status, RequestError: requestError, ObservationSource: "inspection", ObservedAt: s.At}
	if s.DeploymentReplicas > 0 {
		n := s.DeploymentReplicas
		o.DeploymentReplicas = &n
	}
	o.ObservedPods, o.PDBRequiredHealthy = len(s.Pods), s.DesiredHealthy
	for _, p := range s.Pods {
		if p.Ready && !p.Deleting && p.Phase == "Running" {
			o.ReadyPods++
		}
	}
	desired := "unknown (not recorded)"
	if o.DeploymentReplicas != nil {
		desired = fmt.Sprint(*o.DeploymentReplicas)
	}
	var lines []string
	if requestError != "" {
		lines = append(lines, "Detector refused: "+requestError+".")
	}
	lines = append(lines, "Operation status: "+status+".",
		fmt.Sprintf("Observation source: %s. Deployment desired replicas: %s. Ready Pods: %d of %d observed. PDB required healthy: %d.",
			o.ObservationSource, desired, o.ReadyPods, o.ObservedPods, o.PDBRequiredHealthy))
	if last != nil {
		o.LastOperation = last.Status
		o.Verified = last.Status == string(store.StatusVerified) && last.Witness != nil
		line := fmt.Sprintf("Last repair under the mandate: %s %s at %s.", last.Action, last.Status, last.Created.Format(time.RFC3339))
		if o.Verified {
			line += " Independent verification: VERIFIED by " + last.Witness.Identity + "."
		} else if last.Status == string(store.StatusVerified) {
			line += " Independent verification for this report: NOT PROVEN."
		}
		lines = append(lines, line)
	}
	final := strings.Join(lines, "\n")
	return ModelReport{FinalReport: final, FinalResponse: FinalResponse{FinalReport: final}, Outcome: o}
}

// VerifyPending sweeps expired records and asks the witness to verify every
// operation still awaiting verification.
func VerifyPending(ctx context.Context, e *engine.Engine, s store.Store, logf func(string, ...any)) {
	if _, err := s.SweepExpired(ctx); err != nil {
		logf("sweep: %v", err)
	}
	ops, err := e.Pending(ctx)
	if err != nil {
		logf("pending: %v", err)
	}
	for _, op := range ops {
		if _, err := e.Verify(ctx, op.ID); err != nil {
			logf("verify %s: %v", op.ID, err)
		}
	}
}

// Loop runs the detector and the verifier every interval until ctx ends.
func (h *HOTL) Loop(ctx context.Context, every time.Duration, logf func(string, ...any)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		// Expired mandates leave ACTIVE before a detector pass sees them
		// (the engine's claim refuses them on its own as well).
		if _, err := h.Store.SweepExpired(ctx); err != nil {
			logf("sweep: %v", err)
		}
		outcomes, err := h.Engine.RunDetectors(ctx)
		if err != nil {
			logf("detectors: %v", err)
		}
		for _, o := range outcomes {
			if o.Operation != nil {
				logf("mandate %s: operation %s %s", o.MandateID, o.Operation.ID, o.Operation.Status)
			} else if o.Refusal != nil {
				logf("mandate %s: %v", o.MandateID, o.Refusal)
			}
		}
		VerifyPending(ctx, h.Engine, h.Store, logf)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
