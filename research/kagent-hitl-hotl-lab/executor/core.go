package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

const namespace = "kagent-lab"

type Change struct {
	Parameter string `json:"parameter,omitempty"`
	Action    string `json:"action"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Backend   string `json:"backend,omitempty"`
	Replicas  *int   `json:"replicas,omitempty"`
}

type Snapshot struct {
	WritePath  string `json:"write_path,omitempty"`
	WriteValue any    `json:"write_value,omitempty"`
	UID        string `json:"uid"`
	Version    string `json:"resource_version"`
	Generation int64  `json:"generation"`
	Value      any    `json:"value"`
	SpecDigest string `json:"spec_digest"`
}

type Proposal struct {
	ID      string           `json:"id"`
	Client  string           `json:"client"`
	Cluster string           `json:"cluster_uid"`
	Risk    string           `json:"risk"`
	Change  Change           `json:"change"`
	Before  Snapshot         `json:"before"`
	Patch   []map[string]any `json:"patch"`
	Digest  string           `json:"digest"`
	Created time.Time        `json:"created_at"`
	Expires time.Time        `json:"expires_at"`
	Status  string           `json:"status"`
	Reason  string           `json:"reason,omitempty"`
}

type Grant struct {
	ID       string    `json:"id"`
	Proposal string    `json:"proposal_id"`
	Digest   string    `json:"digest"`
	Issuer   string    `json:"issuer_key_id"`
	Mode     string    `json:"mode"`
	Issued   time.Time `json:"issued_at"`
	Expires  time.Time `json:"expires_at"`
	Revoked  bool      `json:"revoked"`
	Consumed bool      `json:"consumed"`
}

type Event struct {
	At       time.Time `json:"at"`
	Kind     string    `json:"kind"`
	Proposal string    `json:"proposal_id,omitempty"`
	Grant    string    `json:"approval_id,omitempty"`
	Digest   string    `json:"digest,omitempty"`
	Identity string    `json:"identity"`
	Result   string    `json:"result,omitempty"`
}

type Ledger struct {
	Schema    string               `json:"schema"`
	Cluster   string               `json:"cluster_uid"`
	Proposals map[string]*Proposal `json:"proposals"`
	Grants    map[string]*Grant    `json:"grants"`
	Events    []Event              `json:"events"`
}

type API interface {
	Get(context.Context, Change) (Snapshot, error)
	Patch(context.Context, Change, []map[string]any) error
}

type Engine struct {
	mu       sync.Mutex
	state    Ledger
	file     string
	api      API
	identity string
	clock    func() time.Time
	failed   bool
	write    func(string, []byte) error
	lockFile *os.File
}

func digest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func atomicWrite(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".ledger-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func newEngine(path, cluster, identity string, api API) (*Engine, error) {
	e := &Engine{file: path, api: api, identity: identity, clock: func() time.Time { return time.Now().UTC() }, write: atomicWrite}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("another executor owns this ledger: %w", err)
	}
	e.lockFile = lock
	ok := false
	defer func() {
		if !ok {
			e.Close()
		}
	}()
	e.state = Ledger{Schema: "ok236.authorization/v1", Cluster: cluster, Proposals: map[string]*Proposal{}, Grants: map[string]*Grant{}}
	data, err := os.ReadFile(path)
	if err == nil {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&e.state); err != nil {
			return nil, fmt.Errorf("invalid ledger: %w", err)
		}
		if err = dec.Decode(new(any)); err != io.EOF {
			return nil, errors.New("invalid ledger trailing data")
		}
		if e.state.Cluster != cluster || e.state.Schema != "ok236.authorization/v1" || e.state.Proposals == nil || e.state.Grants == nil {
			return nil, errors.New("ledger identity/schema mismatch")
		}
		// A reserved use is never restored after an ambiguous process exit.
		for _, p := range e.state.Proposals {
			if p.Status == "EXECUTING" {
				p.Status = "UNKNOWN"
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

func (e *Engine) Close() {
	if e.lockFile != nil {
		_ = syscall.Flock(int(e.lockFile.Fd()), syscall.LOCK_UN)
		_ = e.lockFile.Close()
		e.lockFile = nil
	}
}

func (e *Engine) persist() error {
	if e.failed {
		return errors.New("LEDGER_UNAVAILABLE")
	}
	if len(e.state.Proposals) > 256 || len(e.state.Events) > 4096 {
		e.failed = true
		return errors.New("LEDGER_CAPACITY_EXCEEDED")
	}
	data, err := json.Marshal(e.state)
	if err == nil {
		err = e.write(e.file, data)
	}
	if err != nil {
		e.failed = true
		return fmt.Errorf("LEDGER_UNAVAILABLE: %w", err)
	}
	return nil
}

const maxLabReplicas = 10

var rolloutImagePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/@-]{0,255}$`)
var revisionPattern = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)

func validateChange(c Change) error {
	if c.Namespace != namespace {
		return errors.New("SCOPE_DENIED: namespace")
	}
	switch c.Action {
	case "set_ingress_backend":
		if c.Name != "lab-ingress" || (c.Backend != "healthy" && c.Backend != "healthy-alt") || c.Replicas != nil || c.Parameter != "" {
			return errors.New("SCOPE_DENIED: ingress action")
		}
	case "set_deployment_replicas":
		if !repairResourceName.MatchString(c.Name) || c.Replicas == nil || *c.Replicas < 1 || *c.Replicas > maxLabReplicas || c.Backend != "" || c.Parameter != "" {
			return errors.New("SCOPE_DENIED: scale action")
		}
	case imageAction, restoreAction:
		container, image, _ := strings.Cut(c.Parameter, "=")
		if !repairResourceName.MatchString(c.Name) || c.Backend != "" || c.Replicas != nil ||
			(c.Action == imageAction && (!repairResourceName.MatchString(container) || !rolloutImagePattern.MatchString(image))) ||
			(c.Action == restoreAction && !revisionPattern.MatchString(c.Parameter)) {
			return errors.New("SCOPE_DENIED: deployment rollout action")
		}
	default:
		return errors.New("UNSUPPORTED_ACTION")
	}
	return nil
}

func desired(c Change) any {
	if c.Action == "set_ingress_backend" {
		return c.Backend
	}
	return *c.Replicas
}

func changeValue(c Change, s Snapshot) (string, any) {
	switch c.Action {
	case "set_deployment_replicas":
		return "/spec/replicas", desired(c)
	case "set_ingress_backend":
		return "/spec/rules/0/http/paths/0/backend/service/name", desired(c)
	default:
		return s.WritePath, s.WriteValue
	}
}

func checkedPatch(s Snapshot, field string, value any) []map[string]any {
	return []map[string]any{{"op": "test", "path": "/metadata/uid", "value": s.UID}, {"op": "test", "path": "/metadata/resourceVersion", "value": s.Version}, {"op": "replace", "path": field, "value": value}}
}

func proposalDigest(p Proposal) string {
	return digest(struct {
		Cluster string
		Client  string
		Risk    string
		Change  Change
		Before  Snapshot
		Patch   []map[string]any
		Expires time.Time
	}{p.Cluster, p.Client, p.Risk, p.Change, p.Before, p.Patch, p.Expires})
}

func (e *Engine) event(kind string, p *Proposal, g *Grant, actor, result string) {
	v := Event{At: e.clock(), Kind: kind, Identity: actor, Result: result}
	if p != nil {
		v.Proposal = p.ID
		v.Digest = p.Digest
	}
	if g != nil {
		v.Grant = g.ID
	}
	e.state.Events = append(e.state.Events, v)
}

func (e *Engine) propose(ctx context.Context, client string, c Change) (*Proposal, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.failed {
		return nil, errors.New("LEDGER_UNAVAILABLE")
	}
	if err := validateChange(c); err != nil {
		return nil, err
	}
	before, err := e.api.Get(ctx, c)
	if err != nil {
		return nil, err
	}
	field, value := changeValue(c, before)
	if field == "" || value == nil {
		return nil, errors.New("CHANGE_TARGET_NOT_PROVEN")
	}
	if digest(before.Value) == digest(value) {
		return nil, errors.New("NO_CHANGE_REQUIRED")
	}
	p := &Proposal{ID: newID(), Client: client, Cluster: e.state.Cluster, Risk: "HITL", Change: c, Before: before, Created: e.clock(), Expires: e.clock().Add(10 * time.Minute), Status: "PENDING"}
	p.Patch = checkedPatch(before, field, value)
	p.Digest = proposalDigest(*p)
	e.state.Proposals[p.ID] = p
	e.event("PROPOSED", p, nil, client, "")
	if err = e.persist(); err != nil {
		return nil, err
	}
	copy := *p
	return &copy, nil
}

func (e *Engine) decision(id, hash, issuer, mode, decision, reason string, ttl time.Duration) (*Grant, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.failed {
		return nil, errors.New("LEDGER_UNAVAILABLE")
	}
	p := e.state.Proposals[id]
	if p == nil || p.Digest != hash || p.Digest != proposalDigest(*p) {
		return nil, errors.New("PROPOSAL_MISMATCH")
	}
	if p.Status != "PENDING" || !e.clock().Before(p.Expires) {
		return nil, errors.New("PROPOSAL_NOT_PENDING")
	}
	if decision == "reject" {
		if reason == "" {
			return nil, errors.New("REJECTION_REASON_REQUIRED")
		}
		p.Status = "REJECTED"
		p.Reason = reason
		e.event("REJECTED", p, nil, issuer, reason)
		return nil, e.persist()
	}
	if decision != "approve" || mode != "one-time" {
		return nil, errors.New("FRESH_ONE_TIME_APPROVAL_REQUIRED")
	}
	if ttl <= 0 || ttl > 2*time.Minute {
		return nil, errors.New("APPROVAL_TTL_DENIED")
	}
	// Only one independent authorization may exist for this proposal.
	for _, g := range e.state.Grants {
		if g.Proposal == id {
			return nil, errors.New("APPROVAL_ALREADY_EXISTS")
		}
	}
	expires := e.clock().Add(ttl)
	if p.Expires.Before(expires) {
		expires = p.Expires
	}
	g := &Grant{ID: newID(), Proposal: id, Digest: hash, Issuer: issuer, Mode: mode, Issued: e.clock(), Expires: expires}
	e.state.Grants[g.ID] = g
	e.event("APPROVED", p, g, issuer, "")
	if err := e.persist(); err != nil {
		return nil, err
	}
	copy := *g
	return &copy, nil
}

func (e *Engine) revoke(id, issuer string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	g := e.state.Grants[id]
	if g == nil {
		return errors.New("APPROVAL_NOT_FOUND")
	}
	g.Revoked = true
	e.event("REVOKED", e.state.Proposals[g.Proposal], g, issuer, "")
	return e.persist()
}

func (e *Engine) execute(ctx context.Context, client, id, hash string) (*Proposal, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.failed {
		return nil, errors.New("LEDGER_UNAVAILABLE")
	}
	p := e.state.Proposals[id]
	deny := func(reason string) (*Proposal, error) {
		e.event("DENIED", p, nil, client, reason)
		if err := e.persist(); err != nil {
			return nil, err
		}
		return nil, errors.New(reason)
	}
	if p == nil || p.Client != client {
		return deny("PROPOSAL_NOT_FOUND")
	}
	if hash != p.Digest || p.Digest != proposalDigest(*p) || p.Risk != "HITL" {
		return deny("DIGEST_MISMATCH")
	}
	if err := validateChange(p.Change); err != nil {
		return deny(err.Error())
	}
	if p.Status != "PENDING" {
		return deny("PROPOSAL_" + p.Status + ": " + p.Reason)
	}
	if !e.clock().Before(p.Expires) {
		return deny("PROPOSAL_EXPIRED")
	}
	var grant *Grant
	for _, g := range e.state.Grants {
		if g.Proposal == id {
			grant = g
			break
		}
	}
	if grant == nil {
		return deny("PERMISSION_REQUIRED: fresh one-time approval of exact action/resource/namespace")
	}
	if grant.Revoked || grant.Consumed || grant.Mode != "one-time" || grant.Digest != p.Digest || !e.clock().Before(grant.Expires) {
		return deny("APPROVAL_INVALID_EXPIRED_REVOKED_OR_CONSUMED")
	}
	current, err := e.api.Get(ctx, p.Change)
	if err != nil {
		return deny("READBACK_BEFORE_FAILED")
	}
	if current.UID != p.Before.UID || current.Version != p.Before.Version || current.SpecDigest != p.Before.SpecDigest || current.WritePath != p.Before.WritePath || digest(current.WriteValue) != digest(p.Before.WriteValue) {
		return deny("TARGET_CHANGED")
	}
	// Live reads can outlast a short approval. Do not reserve expired authority.
	if !e.clock().Before(grant.Expires) || !e.clock().Before(p.Expires) {
		return deny("APPROVAL_EXPIRED_DURING_READ")
	}
	grant.Consumed = true
	p.Status = "EXECUTING"
	e.event("AUTHORIZED_INTENT", p, grant, e.identity, "")
	if err = e.persist(); err != nil {
		return nil, err
	}
	// A slow fsync can also cross expiry. Retain the consumed reservation and
	// record that no API submission occurred; never restore or replay the grant.
	if !e.clock().Before(grant.Expires) || !e.clock().Before(p.Expires) {
		p.Status = "EXPIRED_BEFORE_SUBMIT"
		p.Reason = "Authority expired after durable reservation; no API request submitted"
		e.event("EXECUTION_RESULT", p, grant, e.identity, p.Status)
		if err = e.persist(); err != nil {
			return nil, err
		}
		return nil, errors.New("APPROVAL_EXPIRED_BEFORE_SUBMIT")
	}
	err = e.api.Patch(ctx, p.Change, p.Patch)
	if err != nil {
		p.Status = "UNKNOWN"
		p.Reason = "API request failed; approval remains consumed"
	} else {
		p.Status = "APPLIED_NOT_VERIFIED"
	}
	e.event("EXECUTION_RESULT", p, grant, e.identity, p.Status)
	if saveErr := e.persist(); saveErr != nil {
		return nil, saveErr
	}
	if err != nil {
		return nil, fmt.Errorf("EXECUTION_UNKNOWN: %w", err)
	}
	copy := *p
	return &copy, nil
}

func decodeStrict(r io.Reader, out any) error {
	d := json.NewDecoder(io.LimitReader(r, 1<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("unexpected trailing data")
	}
	return nil
}
