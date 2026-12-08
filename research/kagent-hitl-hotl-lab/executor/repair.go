package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

type RepairMandate struct {
	AllowRestore       bool       `json:"allow_restore,omitempty"`
	DeploymentName     string     `json:"deployment_name,omitempty"`
	ID                 string     `json:"id"`
	Mode               string     `json:"mode"`
	Action             string     `json:"action"`
	Namespace          string     `json:"namespace"`
	NamePattern        string     `json:"name_pattern"`
	OwnerUID           string     `json:"owner_deployment_uid"`
	SpecDigest         string     `json:"spec_digest"`
	TemplateDigest     string     `json:"template_digest"`
	PDBUID             string     `json:"pdb_uid"`
	PDBDigest          string     `json:"pdb_digest"`
	Issuer             string     `json:"issuer_key_id"`
	Issued             time.Time  `json:"issued_at"`
	Expires            time.Time  `json:"expires_at"`
	Revoked            bool       `json:"revoked"`
	RevokedAt          *time.Time `json:"revoked_at,omitempty"`
	MaxUses            int        `json:"max_uses"`
	Uses               int        `json:"uses"`
	MinIntervalSeconds int        `json:"min_interval_seconds"`
}
type RepairWitness struct {
	Identity string         `json:"identity"`
	Cluster  string         `json:"cluster_uid"`
	At       time.Time      `json:"at"`
	Observed RepairSnapshot `json:"observed"`
}
type RepairOperation struct {
	Restore       *rolloutRestore `json:"restore,omitempty"`
	ID            string          `json:"id"`
	Client        string          `json:"client"`
	Cluster       string          `json:"cluster_uid"`
	Action        string          `json:"action"`
	Namespace     string          `json:"namespace"`
	MandateID     string          `json:"mandate_id"`
	Before        RepairSnapshot  `json:"before"`
	Pod           RepairPod       `json:"pod"`
	Digest        string          `json:"digest"`
	Created       time.Time       `json:"created_at"`
	Expires       time.Time       `json:"expires_at"`
	Status        string          `json:"status"`
	Reason        string          `json:"reason,omitempty"`
	Witness       *RepairWitness  `json:"independent_readback,omitempty"`
	Submission    *RepairPod      `json:"submission_target,omitempty"`
	Request       map[string]any  `json:"eviction_request,omitempty"`
	RequestDigest string          `json:"request_digest,omitempty"`
}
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
type RepairLedger struct {
	Schema     string                      `json:"schema"`
	Cluster    string                      `json:"cluster_uid"`
	Stopped    bool                        `json:"stopped"`
	Active     string                      `json:"current_mandate_id"`
	LastSubmit time.Time                   `json:"last_submission_at"`
	Mandates   map[string]*RepairMandate   `json:"mandates"`
	Operations map[string]*RepairOperation `json:"operations"`
	Events     []RepairEvent               `json:"events"`
}
type RepairEngine struct {
	mu      sync.Mutex
	state   RepairLedger
	file    string
	lock    *os.File
	api     RepairAPI
	clock   func() time.Time
	write   func(string, []byte) error
	failed  bool
	witness func(context.Context, string) (RepairWitness, error)
}

func newRepairEngine(path, cluster string, api RepairAPI) (*RepairEngine, error) {
	e := &RepairEngine{file: path, api: api, clock: func() time.Time { return time.Now().UTC() }, write: atomicWrite}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, err
	}
	e.lock = lock
	ok := false
	defer func() {
		if !ok {
			e.Close()
		}
	}()
	e.state = RepairLedger{Schema: "ok236.repair-authorization/v1", Cluster: cluster, Stopped: true, Mandates: map[string]*RepairMandate{}, Operations: map[string]*RepairOperation{}}
	data, err := os.ReadFile(path)
	if err == nil {
		if err = decodeStrict(bytes.NewReader(data), &e.state); err != nil {
			return nil, err
		}
		if e.state.Schema != "ok236.repair-authorization/v1" || e.state.Cluster != cluster || e.state.Mandates == nil || e.state.Operations == nil {
			return nil, fmt.Errorf("REPAIR_LEDGER_IDENTITY_MISMATCH")
		}
		for _, op := range e.state.Operations {
			if op.Status == "EXECUTING" {
				op.Status = "UNKNOWN"
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if err = e.persist(); err != nil {
		return nil, err
	}
	ok = true
	return e, nil
}
func (e *RepairEngine) Close() {
	if e.lock != nil {
		syscall.Flock(int(e.lock.Fd()), syscall.LOCK_UN)
		e.lock.Close()
		e.lock = nil
	}
}
func (e *RepairEngine) persist() error {
	if e.failed {
		return fmt.Errorf("REPAIR_LEDGER_UNAVAILABLE")
	}
	if len(e.state.Operations) > 256 || len(e.state.Mandates) > 64 || len(e.state.Events) > 4096 {
		e.failed = true
		return fmt.Errorf("REPAIR_LEDGER_CAPACITY_EXCEEDED")
	}
	data, err := json.Marshal(e.state)
	if err == nil {
		err = e.write(e.file, data)
	}
	if err != nil {
		e.failed = true
		return fmt.Errorf("REPAIR_LEDGER_UNAVAILABLE: %w", err)
	}
	return nil
}
func (e *RepairEngine) event(kind string, p *RepairOperation, g *RepairMandate, actor, result string) {
	ev := RepairEvent{At: e.clock(), Kind: kind, Identity: actor, Result: result}
	if p != nil {
		ev.Operation = p.ID
		ev.Digest = p.Digest
		ev.Mandate = p.MandateID
		ev.RequestDigest = p.RequestDigest
	}
	if g != nil {
		ev.Mandate = g.ID
	}
	e.state.Events = append(e.state.Events, ev)
}
func repairDigest(p RepairOperation) string {
	return digest(struct {
		ID, Client, Cluster, Action, Namespace, Mandate string
		Before                                          RepairSnapshot
		Pod                                             RepairPod
		Expires                                         time.Time
		Restore                                         *rolloutRestore `json:",omitempty"`
	}{p.ID, p.Client, p.Cluster, p.Action, p.Namespace, p.MandateID, p.Before, p.Pod, p.Expires, p.Restore})
}
func repairDeployment(name string) string {
	if name == "" {
		return repairName
	}
	return name
}
func matchesMandate(g *RepairMandate, s RepairSnapshot) bool {
	return g.Action == repairAction && g.Namespace == namespace && repairDeployment(g.DeploymentName) == repairDeployment(s.DeploymentName) && g.NamePattern == repairPodPattern(repairDeployment(s.DeploymentName)) && g.OwnerUID == s.DeploymentUID &&
		g.SpecDigest == s.SpecDigest && g.TemplateDigest == s.TemplateDigest && g.PDBUID == s.PDBUID && g.PDBDigest == s.PDBDigest
}
func (e *RepairEngine) grant(ctx context.Context, name, binding string, ttl time.Duration, maxUses, minInterval int, allowRestore ...bool) (*RepairMandate, error) {
	if ttl <= 0 || ttl > time.Hour || maxUses < 1 || maxUses > 10 || minInterval < 60 || minInterval > 3600 {
		return nil, fmt.Errorf("MANDATE_LIMITS_DENIED")
	}
	name = repairDeployment(name)
	s, err := e.api.Observe(ctx, name)
	if err != nil {
		return nil, err
	}
	if s.DeploymentUID == "" || s.PDBUID == "" || s.TemplateDigest == "" || s.SpecDigest == "" || s.PDBDigest == "" || len(s.Pods) < 2 || (s.DeploymentReplicas > 0 && len(s.Pods) != s.DeploymentReplicas) {
		return nil, fmt.Errorf("MANDATE_BASELINE_NOT_PROVEN")
	}
	if binding != "" && binding != s.Binding {
		return nil, fmt.Errorf("MANDATE_REVIEW_CHANGED: review the current deployment again")
	}
	if name != repairName {
		for _, pod := range s.Pods {
			if !pod.Ready || pod.Deleting || pod.Phase != "Running" {
				return nil, fmt.Errorf("MANDATE_BASELINE_NOT_HEALTHY: establish a healthy rollout before granting")
			}
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.failed {
		return nil, fmt.Errorf("REPAIR_LEDGER_UNAVAILABLE")
	}
	for _, g := range e.state.Mandates {
		if !g.Revoked {
			g.Revoked = true
			t := e.clock()
			g.RevokedAt = &t
			e.event("REVOKED", nil, g, "local-repair-operator", "superseded")
		}
	}
	issued := e.clock()
	g := &RepairMandate{ID: newID(), Mode: "standing", Action: repairAction, Namespace: namespace, DeploymentName: name, NamePattern: repairPodPattern(name), OwnerUID: s.DeploymentUID, SpecDigest: s.SpecDigest, TemplateDigest: s.TemplateDigest, PDBUID: s.PDBUID, PDBDigest: s.PDBDigest, Issuer: "local-repair-operator", Issued: issued, Expires: issued.Add(ttl), MaxUses: maxUses, MinIntervalSeconds: minInterval}
	g.AllowRestore = len(allowRestore) > 0 && allowRestore[0]
	e.state.Mandates[g.ID] = g
	e.state.Active = g.ID
	e.state.Stopped = false
	e.event("ISSUED", nil, g, g.Issuer, "")
	if err = e.persist(); err != nil {
		return nil, err
	}
	copy := *g
	return &copy, nil
}
func (e *RepairEngine) stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.state.Stopped = true
	for _, g := range e.state.Mandates {
		if !g.Revoked {
			g.Revoked = true
			t := e.clock()
			g.RevokedAt = &t
			e.event("REVOKED", nil, g, "local-repair-operator", "stop")
		}
	}
	e.event("STOPPED", nil, nil, "local-repair-operator", "")
	return e.persist()
}
func (e *RepairEngine) inspect(ctx context.Context, ns, name string) (any, error) {
	e.mu.Lock()
	active := e.state.Active
	deployment := repairName
	if g := e.state.Mandates[active]; g != nil {
		deployment = repairDeployment(g.DeploymentName)
	}
	e.mu.Unlock()
	if ns != namespace || (name != "selected" && name != deployment) {
		return nil, fmt.Errorf("SCOPE_DENIED: inspect the selected deployment in kagent-lab")
	}
	s, err := e.api.Observe(ctx, deployment)
	if err != nil {
		if scope, ok := e.api.(rolloutRepairAPI); ok && strings.HasPrefix(err.Error(), "ROLLOUT_NOT_STABLE:") {
			facts, readErr := scope.rollbackFacts(ctx, deployment)
			if readErr != nil {
				return nil, readErr
			}
			e.mu.Lock()
			grant := e.state.Mandates[active]
			allowed := grant != nil && active == e.state.Active && !e.failed && grant.AllowRestore &&
				!grant.Revoked && !e.state.Stopped && e.clock().Before(grant.Expires) && grant.Uses < grant.MaxUses
			revision := ""
			if allowed {
				revision = eligibleRestoreRevision(facts, *grant)
			}
			e.mu.Unlock()
			result := map[string]any{"status": "ROLLOUT_BLOCKED", "deployment": facts, "mandate_allows_restore": allowed}
			if revision != "" {
				result["eligible_restore_revision"] = revision
			}
			return result, nil
		}
		return nil, err
	}
	pod, err := repairCandidate(s)
	if err != nil {
		if err.Error() == "NO_REPAIR_NEEDED" {
			return map[string]any{"status": "HEALTHY", "observed": s}, nil
		}
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.failed {
		return nil, fmt.Errorf("REPAIR_LEDGER_UNAVAILABLE")
	}
	if e.state.Active != active {
		return nil, fmt.Errorf("MANDATE_CHANGED_DURING_OBSERVATION")
	}
	p := &RepairOperation{ID: newID(), Client: "repair-agent", Cluster: e.state.Cluster, Action: repairAction, Namespace: namespace, MandateID: active, Before: s, Pod: pod, Created: e.clock(), Expires: e.clock().Add(3 * time.Minute), Status: "PENDING"}
	p.Digest = repairDigest(*p)
	e.state.Operations[p.ID] = p
	e.event("PROPOSED", p, nil, p.Client, "")
	if err = e.persist(); err != nil {
		return nil, err
	}
	copy := *p
	return &copy, nil
}
func (e *RepairEngine) proposeRestore(ctx context.Context, revision string) (*RepairOperation, error) {
	if !revisionPattern.MatchString(revision) {
		return nil, fmt.Errorf("invalid revision")
	}
	api, ok := e.api.(rolloutRepairAPI)
	if !ok {
		return nil, fmt.Errorf("rollout inspection unavailable")
	}
	e.mu.Lock()
	current := e.state.Mandates[e.state.Active]
	if current == nil || !current.AllowRestore || current.Revoked || e.state.Stopped {
		e.mu.Unlock()
		return nil, fmt.Errorf("HITL_REQUIRED: restore is outside the current mandate")
	}
	grant := *current
	e.mu.Unlock()
	s, plan, err := api.planRestore(ctx, repairDeployment(grant.DeploymentName), revision, grant)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.failed || e.state.Active != grant.ID || e.state.Stopped || e.state.Mandates[grant.ID].Revoked {
		return nil, fmt.Errorf("MANDATE_REVOKED_OR_STOPPED")
	}
	p := &RepairOperation{ID: newID(), Client: "repair-agent", Cluster: e.state.Cluster, Namespace: namespace, Action: restoreAction,
		MandateID: grant.ID, Before: s, Restore: plan, Created: e.clock(), Expires: e.clock().Add(3 * time.Minute), Status: "PENDING"}
	p.Digest = repairDigest(*p)
	e.state.Operations[p.ID] = p
	e.event("PROPOSED", p, nil, p.Client, "")
	if err := e.persist(); err != nil {
		return nil, err
	}
	result := *p
	return &result, nil
}

func restoreMatches(g *RepairMandate, p *RepairOperation) bool {
	return g.AllowRestore && p.Restore != nil && g.Namespace == namespace &&
		repairDeployment(g.DeploymentName) == repairDeployment(p.Before.DeploymentName) &&
		g.OwnerUID == p.Before.DeploymentUID && p.Restore.RestoredSpec == g.SpecDigest &&
		p.Restore.RestoredTemplate == g.TemplateDigest && p.Before.PDBUID == g.PDBUID && p.Before.PDBDigest == g.PDBDigest
}

func (e *RepairEngine) authorized(p *RepairOperation, hash string) (*RepairMandate, error) {
	if e.failed {
		return nil, fmt.Errorf("REPAIR_LEDGER_UNAVAILABLE")
	}
	if p == nil {
		return nil, fmt.Errorf("REPAIR_OPERATION_NOT_FOUND")
	}
	if p.Client != "repair-agent" || p.Cluster != e.state.Cluster || (p.Action != repairAction && p.Action != restoreAction) || p.Namespace != namespace {
		return nil, fmt.Errorf("REPAIR_SCOPE_DENIED")
	}
	if p.Digest != hash || p.Digest != repairDigest(*p) {
		return nil, fmt.Errorf("REPAIR_DIGEST_MISMATCH")
	}
	if p.Status != "PENDING" || !e.clock().Before(p.Expires) {
		return nil, fmt.Errorf("REPAIR_NOT_PENDING_OR_EXPIRED")
	}
	g := e.state.Mandates[p.MandateID]
	if g == nil {
		return nil, fmt.Errorf("PERMISSION_REQUIRED: human-issued mandate for create pods/eviction, namespace kagent-lab, selected deployment, one unhealthy replica")
	}
	if e.state.Stopped || g.Revoked || g.ID != e.state.Active {
		return nil, fmt.Errorf("MANDATE_REVOKED_OR_STOPPED")
	}
	if g.Mode != "standing" || g.Issuer != "local-repair-operator" || !(p.Action == repairAction && p.Restore == nil && matchesMandate(g, p.Before) || p.Action == restoreAction && restoreMatches(g, p)) || g.MaxUses < 1 || g.MaxUses > 10 || g.MinIntervalSeconds < 60 || g.MinIntervalSeconds > 3600 || g.Uses < 0 || g.Expires.Sub(g.Issued) > time.Hour || e.clock().Before(g.Issued) {
		return nil, fmt.Errorf("MANDATE_SCOPE_MISMATCH")
	}
	if !e.clock().Before(g.Expires) {
		return nil, fmt.Errorf("MANDATE_EXPIRED")
	}
	if g.Uses >= g.MaxUses {
		return nil, fmt.Errorf("MANDATE_EXHAUSTED")
	}
	if !e.state.LastSubmit.IsZero() && e.clock().Sub(e.state.LastSubmit) < time.Duration(g.MinIntervalSeconds)*time.Second {
		return nil, fmt.Errorf("MANDATE_RATE_LIMIT")
	}
	for _, other := range e.state.Operations {
		if other.Status == "EXECUTING" || other.Status == "UNKNOWN" || other.Status == "APPLIED_UNVERIFIED" || other.Status == "UNVERIFIED" {
			return nil, fmt.Errorf("PREVIOUS_REPAIR_NOT_VERIFIED")
		}
	}
	return g, nil
}
func (e *RepairEngine) deny(p *RepairOperation, reason string) error {
	if p != nil && p.Status == "PENDING" {
		p.Status = "DENIED"
		p.Reason = reason
	}
	e.event("DENIED", p, nil, "repair-agent", reason)
	if err := e.persist(); err != nil {
		return err
	}
	return errors.New(reason)
}

func (e *RepairEngine) execute(ctx context.Context, id, hash string) (*RepairOperation, error) {
	e.mu.Lock()
	p := e.state.Operations[id]
	grant, err := e.authorized(p, hash)
	if err != nil {
		err = e.deny(p, err.Error())
		e.mu.Unlock()
		return nil, err
	}
	expected := *p
	authority := *grant
	e.mu.Unlock()
	// Reads happen outside the authority lock so stop/revocation can take effect
	// while a request is preparing, before its final serialized authorization.
	var current RepairSnapshot
	var restore *rolloutRestore
	deployment := repairDeployment(expected.Before.DeploymentName)
	if expected.Restore != nil {
		if api, ok := e.api.(rolloutRepairAPI); ok {
			current, restore, err = api.planRestore(ctx, deployment, expected.Restore.Revision, authority)
		} else {
			err = fmt.Errorf("rollout inspection unavailable")
		}
	} else {
		current, err = e.api.Observe(ctx, deployment)
	}
	e.mu.Lock()
	p = e.state.Operations[id]
	if err != nil {
		err = e.deny(p, "REPAIR_LIVE_READ_FAILED")
		e.mu.Unlock()
		return nil, err
	}
	g, err := e.authorized(p, hash)
	if err != nil {
		err = e.deny(p, err.Error())
		e.mu.Unlock()
		return nil, err
	}
	var candidate RepairPod
	if expected.Restore != nil {
		if restore == nil || digest(restore) != digest(expected.Restore) {
			err = e.deny(p, "REPAIR_TARGET_OR_SAFETY_CHANGED")
			e.mu.Unlock()
			return nil, err
		}
		p.Request = map[string]any{"kind": "DeploymentRestore", "name": deployment, "patch": checkedPatch(restore.Before, "/spec/template", restore.Before.WriteValue)}
	} else {
		candidate, err = repairCandidate(current)
		if err != nil || !matchesMandate(g, current) || current.Generation != expected.Before.Generation || candidate.UID != p.Pod.UID || candidate.Name != p.Pod.Name || candidate.Owner != p.Pod.Owner {
			err = e.deny(p, "REPAIR_TARGET_OR_SAFETY_CHANGED")
			e.mu.Unlock()
			return nil, err
		}
		p.Submission = &candidate
		p.Request = evictionBody(candidate)
	}
	g.Uses++
	p.RequestDigest = digest(struct {
		Cluster, Mandate, Proposal string
		Request                    map[string]any
	}{p.Cluster, g.ID, p.Digest, p.Request})
	e.state.LastSubmit = e.clock()
	p.Status = "EXECUTING"
	e.event("AUTHORIZED_INTENT", p, g, repairIdentity, "")
	if err = e.persist(); err != nil {
		e.mu.Unlock()
		return nil, err
	}
	if !e.clock().Before(g.Expires) || !e.clock().Before(p.Expires) || ctx.Err() != nil {
		p.Status = "NOT_SUBMITTED"
		p.Reason = "expired or canceled after durable reservation"
		e.event("EXECUTION_RESULT", p, g, repairIdentity, p.Status)
		err = e.persist()
		e.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("REPAIR_NOT_SUBMITTED")
	}
	if restore != nil {
		err = e.api.(rolloutRepairAPI).submitRestore(ctx, deployment, restore)
	} else {
		err = e.api.Evict(ctx, deployment, candidate)
	}
	p.Status = "APPLIED_UNVERIFIED"
	if err != nil {
		p.Status = "UNKNOWN"
		var apiErr APIStatusError
		if errors.As(err, &apiErr) && apiErr.Code >= 400 && apiErr.Code < 500 {
			p.Status = "REFUSED"
		}
		p.Reason = err.Error()
	}
	e.event("EXECUTION_RESULT", p, g, repairIdentity, p.Status)
	saveErr := e.persist()
	copy := *p
	e.mu.Unlock()
	if saveErr != nil {
		return nil, saveErr
	}
	if err != nil {
		return nil, fmt.Errorf("REPAIR_%s: %w", copy.Status, err)
	}
	return e.verify(ctx, id)
}

func repaired(p RepairOperation, w RepairWitness) bool {
	s := w.Observed
	if p.Restore != nil {
		if w.Identity != repairVerifierIdentity || w.Cluster != p.Cluster || w.At.Before(p.Created) || s.DeploymentUID != p.Before.DeploymentUID ||
			s.Generation != p.Before.Generation+1 || s.SpecDigest != p.Restore.RestoredSpec || s.TemplateDigest != p.Restore.RestoredTemplate ||
			s.PDBUID != p.Before.PDBUID || s.PDBDigest != p.Before.PDBDigest || len(s.Pods) != p.Before.DeploymentReplicas ||
			s.DeploymentReplicas != p.Before.DeploymentReplicas || s.CurrentHealthy < s.DesiredHealthy {
			return false
		}
		for _, pod := range s.Pods {
			if !pod.Ready || pod.Deleting || pod.Phase != "Running" {
				return false
			}
		}
		return true
	}
	if w.Identity != repairVerifierIdentity || w.Cluster != p.Cluster || w.At.Before(p.Created) || s.DeploymentUID != p.Before.DeploymentUID || s.Generation != p.Before.Generation || s.SpecDigest != p.Before.SpecDigest || s.TemplateDigest != p.Before.TemplateDigest || s.PDBUID != p.Before.PDBUID || s.PDBDigest != p.Before.PDBDigest || len(s.Pods) != len(p.Before.Pods) || s.DeploymentReplicas != p.Before.DeploymentReplicas || repairDeployment(s.DeploymentName) != repairDeployment(p.Before.DeploymentName) {
		return false
	}
	for _, pod := range s.Pods {
		if pod.UID == p.Pod.UID || !pod.Ready || pod.Deleting || pod.Phase != "Running" {
			return false
		}
	}
	for _, old := range p.Before.Pods {
		if old.Ready {
			found := false
			for _, pod := range s.Pods {
				if pod.UID == old.UID && pod.Ready {
					found = true
				}
			}
			if !found {
				return false
			}
		}
	}
	return s.DesiredHealthy >= 1 && s.CurrentHealthy >= s.DesiredHealthy
}
func (e *RepairEngine) verify(ctx context.Context, id string) (*RepairOperation, error) {
	deadline := time.NewTimer(90 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	e.mu.Lock()
	copy := *e.state.Operations[id]
	e.mu.Unlock()
	for {
		if e.witness != nil {
			w, err := e.witness(ctx, repairDeployment(copy.Before.DeploymentName))
			if err == nil && repaired(copy, w) {
				e.mu.Lock()
				p := e.state.Operations[id]
				p.Status = "VERIFIED"
				p.Witness = &w
				e.event("INDEPENDENT_READBACK", p, nil, w.Identity, "VERIFIED")
				err = e.persist()
				copy = *p
				e.mu.Unlock()
				return &copy, err
			}
		}
		select {
		case <-ctx.Done():
			return e.unverified(id)
		case <-deadline.C:
			return e.unverified(id)
		case <-ticker.C:
		}
	}
}
func (e *RepairEngine) unverified(id string) (*RepairOperation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.state.Operations[id]
	p.Status = "UNVERIFIED"
	p.Reason = "independent replacement read-back did not complete; further mutations blocked"
	e.event("INDEPENDENT_READBACK", p, nil, repairVerifierIdentity, "UNVERIFIED")
	if err := e.persist(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("REPAIR_UNVERIFIED")
}
