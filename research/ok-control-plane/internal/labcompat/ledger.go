package labcompat

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

// LedgerSchema is the old /state schema the projection keeps.
const LedgerSchema = "ok236.authorization/v1"

func ts(s string) time.Time {
	t, err := store.ParseTimestamp(s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// oldChange maps an engine action and its canonical parameters back to the
// old change shape.
func oldChange(p store.Proposal) (Change, error) {
	c := Change{Namespace: p.Target.Namespace, Name: p.Target.Name}
	var params struct {
		Replicas  *int   `json:"replicas"`
		Backend   string `json:"backend"`
		Container string `json:"container"`
		Image     string `json:"image"`
		Revision  string `json:"revision"`
	}
	if err := json.Unmarshal([]byte(p.Parameters), &params); err != nil {
		return c, err
	}
	switch policy.Action(p.Action) {
	case policy.ScaleDeployment:
		c.Action, c.Replicas = scaleAction, params.Replicas
	case policy.SetIngressBackend:
		c.Action, c.Backend = ingressAction, params.Backend
	case policy.SetDeploymentImage:
		c.Action, c.Parameter = imageAction, params.Container+"="+params.Image
	case policy.RestoreRollout:
		c.Action, c.Parameter = restoreAction, params.Revision
	default:
		return c, fmt.Errorf("action %s has no lab HITL shape", p.Action)
	}
	return c, nil
}

// oldBefore maps the plugin's pinned before-state and the request's replace
// operation to the old snapshot. A restore is shown by template digests (the
// value the compatible /observe reports), not by the template itself.
func oldBefore(p store.Proposal, patch []map[string]any) Snapshot {
	var b, want map[string]any
	_ = json.Unmarshal([]byte(p.Before), &b)
	_ = json.Unmarshal([]byte(p.Expected), &want)
	s := Snapshot{UID: p.Target.UID}
	s.Version, _ = b["resourceVersion"].(string)
	s.SpecDigest, _ = b["spec_digest"].(string)
	if g, ok := b["generation"].(float64); ok {
		s.Generation = int64(g)
	}
	switch policy.Action(p.Action) {
	case policy.ScaleDeployment:
		s.Value = b["replicas"]
	case policy.SetIngressBackend:
		s.Value = b["backend"]
	case policy.SetDeploymentImage:
		s.Value = b["image"]
		for _, op := range patch {
			if op["op"] == "replace" {
				s.WritePath, _ = op["path"].(string)
				s.WriteValue = op["value"]
			}
		}
	case policy.RestoreRollout:
		s.Value, s.WritePath, s.WriteValue = b["template_digest"], "/spec/template", want["template_digest"]
	}
	return s
}

func oldPatch(request string) []map[string]any {
	var call engine.APICall
	if err := json.Unmarshal([]byte(request), &call); err != nil {
		return nil
	}
	out := make([]map[string]any, 0, len(call.Patch))
	for _, op := range call.Patch {
		out = append(out, map[string]any{"op": op.Op, "path": op.Path, "value": op.Value})
	}
	return out
}

// oldStatus is the proposal status the old executor would show: the
// operation's status once claimed (APPLIED_UNVERIFIED keeps its old name),
// otherwise the proposal's; an issued authorization leaves it PENDING.
func oldStatus(p store.ProposalRecord, op *store.Operation, rejected string) (string, string) {
	if op != nil {
		if op.Status == store.StatusAppliedUnverified {
			return "APPLIED_NOT_VERIFIED", op.Reason
		}
		return string(op.Status), op.Reason
	}
	switch p.Status {
	case "PENDING", "AUTHORIZED":
		return "PENDING", ""
	case "REJECTED":
		return "REJECTED", rejected
	}
	return p.Status, p.StatusReason
}

func grant(a store.Authorization, issuer string) (*Grant, error) {
	return &Grant{ID: a.ID, Proposal: a.ProposalID, Digest: a.ProposalDigest, Issuer: issuer, Mode: "one-time",
		Issued: ts(a.IssuedAt), Expires: ts(a.ExpiresAt), Revoked: a.Status == "REVOKED", Consumed: a.Status == "CONSUMED"}, nil
}

// oldEvent maps a store event to the old vocabulary.
func oldEvent(e store.EventRecord, digests map[string]string, reasons map[string]string) Event {
	ev := Event{At: ts(e.At), Kind: e.Event.Kind, Proposal: e.Event.ProposalID, Grant: e.Event.AuthorizationID, Identity: e.Event.Actor}
	pl := e.Event.Payload
	switch e.Event.Kind {
	case "DECIDED":
		if pl["verdict"] == "reject" {
			ev.Kind, ev.Result = "REJECTED", reasons[e.Event.ProposalID]
		} else {
			ev.Kind = "APPROVED"
		}
	case "AUTHORIZATION_REVOKED":
		ev.Kind = "REVOKED"
	case "EXECUTING":
		ev.Kind = "AUTHORIZED_INTENT"
	case "RESULT":
		ev.Kind = "EXECUTION_RESULT"
		ev.Result, _ = pl["status"].(string)
		if ev.Result == string(store.StatusAppliedUnverified) {
			ev.Result = "APPLIED_NOT_VERIFIED"
		}
	case "DENIED":
		ev.Result, _ = pl["reason"].(string)
	case "ATTESTED", "VERIFIED", "UNVERIFIED", "WITNESS_REJECTED":
		if v, ok := pl["verdict"].(string); ok {
			ev.Result = v
		}
	}
	ev.Digest = digests[ev.Proposal]
	return ev
}

// project builds the old ledger from a store view.
func project(v store.View, cluster string) (Ledger, error) {
	l := Ledger{Schema: LedgerSchema, Cluster: cluster, Engine: "ok-control-plane", Proposals: map[string]*Proposal{},
		Grants: map[string]*Grant{}, Events: []Event{}, Verifications: map[string][]Verification{}}
	ops := map[string]*store.Operation{}
	opProposal, opAuthorization := map[string]string{}, map[string]string{}
	for i := range v.Operations {
		ops[v.Operations[i].ProposalID] = &v.Operations[i]
		opProposal[v.Operations[i].ID] = v.Operations[i].ProposalID
		opAuthorization[v.Operations[i].ID] = v.Operations[i].AuthorizationID
	}
	rejected, issuer := map[string]string{}, map[string]string{}
	for _, d := range v.Decisions {
		if d.Verdict == "reject" {
			rejected[d.SubjectID] = d.Reason
		} else {
			issuer[d.SubjectID] = d.Actor.SUB
		}
	}
	digests := map[string]string{}
	for _, p := range v.Proposals {
		c, err := oldChange(p.Proposal)
		if err != nil {
			continue // not a lab HITL proposal
		}
		patch := oldPatch(p.Request)
		status, reason := oldStatus(p, ops[p.ID], rejected[p.ID])
		l.Proposals[p.ID] = &Proposal{ID: p.ID, Client: p.Proposer.SUB, Cluster: p.ClusterUID, Risk: "HITL", Change: c,
			Before: oldBefore(p.Proposal, patch), Patch: patch, Digest: p.Digest, Created: ts(p.CreatedAt), Expires: ts(p.ExpiresAt),
			Status: status, Reason: reason}
		digests[p.ID] = p.Digest
	}
	for _, a := range v.Authorizations {
		if _, ok := l.Proposals[a.ProposalID]; !ok {
			continue
		}
		g, err := grant(a, issuer[a.ProposalID])
		if err != nil {
			return l, err
		}
		l.Grants[a.ID] = g
	}
	for _, a := range v.Attestations {
		pid := opProposal[a.OperationID]
		l.Verifications[pid] = append(l.Verifications[pid], Verification{AttestationID: a.ID, Purpose: a.Purpose, Witness: a.WitnessIdentity,
			KeyID: a.KeyID, ObservedAt: ts(a.ObservedAt), PayloadDigest: a.PayloadDigest, Verdict: a.Verdict})
	}
	events := slices.Clone(v.Events)
	slices.SortFunc(events, func(a, b store.EventRecord) int { return cmp.Compare(a.Seq, b.Seq) })
	seen := map[int64]bool{}
	for _, e := range events {
		if seen[e.Seq] {
			continue
		}
		seen[e.Seq] = true
		if e.Event.ProposalID == "" && e.Event.OperationID != "" {
			e.Event.ProposalID = opProposal[e.Event.OperationID]
		}
		if e.Event.AuthorizationID == "" && e.Event.OperationID != "" {
			e.Event.AuthorizationID = opAuthorization[e.Event.OperationID]
		}
		l.Events = append(l.Events, oldEvent(e, digests, rejected))
	}
	return l, nil
}
