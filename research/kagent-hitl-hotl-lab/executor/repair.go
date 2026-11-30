package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
)

type RepairMandate struct {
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
	ID            string         `json:"id"`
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
	witness func(context.Context) (RepairWitness, error)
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
	}{p.ID, p.Client, p.Cluster, p.Action, p.Namespace, p.MandateID, p.Before, p.Pod, p.Expires})
}
func matchesMandate(g *RepairMandate, s RepairSnapshot) bool {
	return g.Action == repairAction && g.Namespace == namespace && g.NamePattern == repairPodName.String() && g.OwnerUID == s.DeploymentUID &&
		g.SpecDigest == s.SpecDigest && g.TemplateDigest == s.TemplateDigest && g.PDBUID == s.PDBUID && g.PDBDigest == s.PDBDigest
}
func (e *RepairEngine) grant(ctx context.Context, ttl time.Duration, maxUses, minInterval int) (*RepairMandate, error) {
	if ttl <= 0 || ttl > time.Hour || maxUses < 1 || maxUses > 3 || minInterval < 60 || minInterval > 3600 {
		return nil, fmt.Errorf("MANDATE_LIMITS_DENIED")
	}
	s, err := e.api.Observe(ctx)
	if err != nil {
		return nil, err
	}
	if s.DeploymentUID == "" || s.PDBUID == "" || s.TemplateDigest == "" || s.SpecDigest == "" || s.PDBDigest == "" || len(s.Pods) != 2 {
		return nil, fmt.Errorf("MANDATE_BASELINE_NOT_PROVEN")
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
	g := &RepairMandate{ID: newID(), Mode: "standing", Action: repairAction, Namespace: namespace, NamePattern: repairPodName.String(), OwnerUID: s.DeploymentUID, SpecDigest: s.SpecDigest, TemplateDigest: s.TemplateDigest, PDBUID: s.PDBUID, PDBDigest: s.PDBDigest, Issuer: "local-repair-operator", Issued: issued, Expires: issued.Add(ttl), MaxUses: maxUses, MinIntervalSeconds: minInterval}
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
	if ns != namespace || name != repairName {
		return nil, fmt.Errorf("SCOPE_DENIED: create pods/eviction only for repair-once in kagent-lab")
	}
	s, err := e.api.Observe(ctx)
	if err != nil {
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
	p := &RepairOperation{ID: newID(), Client: "repair-agent", Cluster: e.state.Cluster, Action: repairAction, Namespace: namespace, MandateID: e.state.Active, Before: s, Pod: pod, Created: e.clock(), Expires: e.clock().Add(3 * time.Minute), Status: "PENDING"}
	p.Digest = repairDigest(*p)
	e.state.Operations[p.ID] = p
	e.event("PROPOSED", p, nil, p.Client, "")
	if err = e.persist(); err != nil {
		return nil, err
	}
	copy := *p
	return &copy, nil
}
func (e *RepairEngine) authorized(p *RepairOperation, hash string) (*RepairMandate, error) {
	if e.failed {
		return nil, fmt.Errorf("REPAIR_LEDGER_UNAVAILABLE")
	}
	if p == nil {
		return nil, fmt.Errorf("REPAIR_OPERATION_NOT_FOUND")
	}
	if p.Client != "repair-agent" || p.Cluster != e.state.Cluster || p.Action != repairAction || p.Namespace != namespace {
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
		return nil, fmt.Errorf("PERMISSION_REQUIRED: human-issued mandate for create pods/eviction, namespace kagent-lab, owner repair-once, only unhealthy exit-23 replica")
	}
	if e.state.Stopped || g.Revoked || g.ID != e.state.Active {
		return nil, fmt.Errorf("MANDATE_REVOKED_OR_STOPPED")
	}
	if g.Mode != "standing" || g.Issuer != "local-repair-operator" || !matchesMandate(g, p.Before) || g.MaxUses < 1 || g.MaxUses > 3 || g.MinIntervalSeconds < 60 || g.MinIntervalSeconds > 3600 || g.Uses < 0 || g.Expires.Sub(g.Issued) > time.Hour || e.clock().Before(g.Issued) {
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
	_, err := e.authorized(p, hash)
	if err != nil {
		err = e.deny(p, err.Error())
		e.mu.Unlock()
		return nil, err
	}
	expected := *p
	e.mu.Unlock()
	// Reads happen outside the authority lock so stop/revocation can take effect
	// while a request is preparing, before its final serialized authorization.
	current, err := e.api.Observe(ctx)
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
	candidate, err := repairCandidate(current)
	if err != nil || !matchesMandate(g, current) || current.Generation != expected.Before.Generation || candidate.UID != p.Pod.UID || candidate.Name != p.Pod.Name || candidate.Owner != p.Pod.Owner {
		err = e.deny(p, "REPAIR_TARGET_OR_SAFETY_CHANGED")
		e.mu.Unlock()
		return nil, err
	}
	g.Uses++
	// Crash-loop status can change resourceVersion while the model is thinking.
	// The mandate binds intent/UID; record the exact freshly checked request too.
	p.Submission = &candidate
	p.Request = evictionBody(candidate)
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
	err = e.api.Evict(ctx, candidate)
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
	if w.Identity != repairVerifierIdentity || w.Cluster != p.Cluster || w.At.Before(p.Created) || s.DeploymentUID != p.Before.DeploymentUID || s.Generation != p.Before.Generation || s.SpecDigest != p.Before.SpecDigest || s.TemplateDigest != p.Before.TemplateDigest || s.PDBUID != p.Before.PDBUID || s.PDBDigest != p.Before.PDBDigest || len(s.Pods) != 2 {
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
	return s.CurrentHealthy >= 1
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
			w, err := e.witness(ctx)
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
