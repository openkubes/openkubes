package labconsole

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"openkubes.org/research/ok-control-plane/internal/labcompat"
)

func (b *Backend) verifyIncident(ctx context.Context, id string) error {
	if err := requireID(id); err != nil {
		return err
	}
	run, err := b.loadRun()
	if err != nil {
		return err
	}
	if run.Incident != id || run.Decision != "approve" || run.Delivery != "sent" || !idPattern.MatchString(run.Proposal) {
		return errors.New("no approved incident matches the request")
	}
	var proof map[string]any
	if err := load(filepath.Join(b.dir, "incident-proof-"+id+".json"), &proof); err == nil {
		return nil
	}
	l, err := b.client.hitlState(ctx)
	if err != nil {
		return err
	}
	return b.proofHITL(ctx, l, run, l.Proposals[run.Proposal])
}

func (b *Backend) hitlBaseline(run hitlRun) (labcompat.Observation, error) {
	if run.Observed != nil {
		return *run.Observed, nil
	}
	var o labcompat.Observation
	err := b.legacyObservation("observation-", run.Baseline, &o)
	return o, err
}

func (b *Backend) legacyObservation(prefix, label string, target any) error {
	if !baselinePattern.MatchString(label) {
		return errors.New("invalid baseline label")
	}
	dir, err := readPrivate(filepath.Join(b.runtime, "evidence-dir"), 4096)
	if err != nil {
		return err
	}
	return load(filepath.Join(strings.TrimSpace(string(dir)), prefix+label+".json"), target)
}

func (b *Backend) proofHITL(ctx context.Context, l labcompat.Ledger, run hitlRun, p *labcompat.Proposal) error {
	if _, ok := changeArgs(p); !ok || p.ID != run.Proposal || (run.Incident != "" && (!idPattern.MatchString(run.Incident) || p.Before.UID != run.TargetUID)) {
		return errors.New("proof request does not match recorded proposal")
	}
	before, err := b.hitlBaseline(run)
	if err != nil {
		return err
	}
	after, err := b.client.observeHITL(ctx, p.Change)
	if err != nil {
		return err
	}
	expected, grants, events := verifyHITL(l, p, before, after)
	if expected == "" {
		return errors.New("independent HITL evidence does not match")
	}
	proof := map[string]any{"schema": "ok236.verified-evidence/v1", "result": "PASS", "expected": expected, "cluster_uid": l.Cluster,
		"proposal_id": p.ID, "digest": p.Digest, "status": p.Status, "change": p.Change, "patch": p.Patch,
		"approval": grants, "events": events, "before": before, "after": after, "witness_verifications": l.Verifications[p.ID]}
	if run.Incident != "" {
		proof["incident_id"] = run.Incident
		if expected == "approved" {
			d, err := b.cluster.reader.AppsV1().Deployments(labNamespace).Get(ctx, p.Change.Name, metav1.GetOptions{})
			if err != nil {
				return err
			}
			if string(d.UID) != p.Before.UID || d.Generation != p.Before.Generation+1 || d.Status.ObservedGeneration != d.Generation ||
				int(d.Status.UpdatedReplicas) != replicas(*d) || int(d.Status.ReadyReplicas) != replicas(*d) {
				return errors.New("incident workload recovery is not established")
			}
			proof["recovery"] = map[string]any{"uid": d.UID, "generation": d.Generation, "ready": d.Status.ReadyReplicas, "desired": replicas(*d)}
		}
		if err := b.save("incident-proof-"+run.Incident+".json", proof); err != nil {
			return err
		}
	}
	return b.save("latest-proof.json", proof)
}

func verifyHITL(l labcompat.Ledger, p *labcompat.Proposal, before, after labcompat.Observation) (string, []*labcompat.Grant, []labcompat.Event) {
	grants := []*labcompat.Grant{}
	events := []labcompat.Event{}
	common := before.Identity == witnessIdentity && after.Identity == before.Identity &&
		sameTarget(p.Change, before.Change) && sameTarget(p.Change, after.Change) &&
		sameBefore(before.Observed, p.Before) && before.Observed.UID == after.Observed.UID &&
		!before.At.IsZero() && !after.At.Before(before.At) && after.At.After(p.Created)
	if !common {
		return "", nil, nil
	}
	for _, g := range l.Grants {
		if g != nil && g.Proposal == p.ID {
			grants = append(grants, g)
		}
	}
	for _, e := range l.Events {
		if e.Proposal == p.ID {
			events = append(events, e)
		}
	}
	switch p.Status {
	case "VERIFIED":
		if len(grants) != 1 {
			return "", nil, nil
		}
		g := grants[0]
		if !g.Consumed || g.Revoked || g.Mode != "one-time" || g.Digest != p.Digest || g.Issuer != "local-operator" {
			return "", nil, nil
		}
		var intent, result, witness bool
		for _, e := range events {
			switch e.Kind {
			case "AUTHORIZED_INTENT":
				intent = intent || (e.Grant == g.ID && e.Digest == p.Digest && e.Identity == hitlExecutorIdentity &&
					!e.At.Before(g.Issued) && !e.At.Before(before.At) && e.At.Before(g.Expires))
			case "EXECUTION_RESULT":
				result = result || (e.Grant == g.ID && e.Result == "APPLIED_NOT_VERIFIED" && !e.At.After(after.At))
			}
		}
		for _, v := range l.Verifications[p.ID] {
			witness = witness || (v.Purpose == "verification" && v.Verdict == "SATISFIED" && v.KeyID == "lab-verifier-1" &&
				v.Witness == witnessIdentity && !v.ObservedAt.Before(p.Created))
		}
		expected := p.Before.WriteValue
		if expected == nil {
			if p.Change.Backend != "" {
				expected = p.Change.Backend
			} else if p.Change.Replicas != nil {
				expected = float64(*p.Change.Replicas)
			}
		}
		a, z := after.Observed, before.Observed
		if intent && result && witness && expected != nil && reflect.DeepEqual(a.Value, expected) &&
			a.SpecDigest != z.SpecDigest && a.Version != z.Version && a.Generation == z.Generation+1 {
			return "approved", grants, events
		}
	case "REJECTED":
		if len(grants) != 0 || p.Reason == "" || !sameBefore(before.Observed, after.Observed) {
			return "", nil, nil
		}
		rejected := false
		for _, e := range events {
			if e.Kind == "AUTHORIZED_INTENT" {
				return "", nil, nil
			}
			rejected = rejected || (e.Kind == "REJECTED" && e.Result == p.Reason && !e.At.Before(before.At) && !e.At.After(after.At))
		}
		if rejected {
			return "rejected", grants, events
		}
	}
	return "", nil, nil
}

func (b *Backend) proofRepair(l labcompat.RepairLedger, target string) error {
	var latest *labcompat.RepairMandate
	for _, m := range l.Mandates {
		if m != nil && m.DeploymentName == target && (latest == nil || m.Issued.After(latest.Issued)) {
			latest = m
		}
	}
	if latest == nil || !idPattern.MatchString(latest.ID) {
		return errors.New("no mandate for selected deployment")
	}
	uses := map[string]int{}
	for _, e := range l.Events {
		if e.Kind == "AUTHORIZED_INTENT" {
			uses[e.Mandate]++
		}
	}
	for _, m := range l.Mandates {
		if m == nil || m.Uses != uses[m.ID] {
			return errors.New("mandate use count does not match ledger")
		}
	}
	matched := false
	for _, op := range l.Operations {
		if op == nil || op.Status != "VERIFIED" {
			continue
		}
		if !verifyRepair(l, op) {
			return errors.New("independent repair evidence does not match")
		}
		matched = matched || op.MandateID == latest.ID
	}
	if !matched {
		return errors.New("no independently verified repair under the selected mandate")
	}
	return b.save("latest-proof.json", map[string]any{"result": "PASS", "kind": "current-mandate-repair", "deployment": target, "mandate_id": latest.ID, "checked_at": time.Now().UTC(), "independent_readback_required": true})
}

func verifyRepair(l labcompat.RepairLedger, o *labcompat.RepairOperation) bool {
	m := l.Mandates[o.MandateID]
	w := o.Witness
	if m == nil || w == nil || o.Client != "detector" || o.Cluster != l.Cluster || o.Namespace != labNamespace ||
		m.Issuer != "local-repair-operator" || m.Mode != "standing" || m.Action != o.Action || m.OwnerUID != o.Before.DeploymentUID ||
		m.Expires.Sub(m.Issued) > time.Hour || m.MaxUses > 10 || m.MinIntervalSeconds < 60 ||
		o.Created.Before(m.Issued) || !o.Created.Before(m.Expires) || !hexKey.MatchString(o.RequestDigest) ||
		w.Identity != repairWitnessIdentity || w.Cluster != l.Cluster || w.At.Before(o.Created) || w.Observed.DeploymentUID != m.OwnerUID ||
		w.Observed.DeploymentReplicas < 2 {
		return false
	}

	switch o.Action {
	case restore:
		if !m.AllowRestore || o.Restore == nil || o.Request["verb"] != "patch" || o.Request["kind"] != "Deployment" ||
			o.Request["name"] != m.DeploymentName || o.Request["namespace"] != labNamespace ||
			o.Restore.RestoredTemplate != m.TemplateDigest || !hexKey.MatchString(m.TemplateDigest) ||
			w.Observed.TemplateDigest != o.Restore.RestoredTemplate ||
			w.Observed.Generation != o.Before.Generation+1 || w.Observed.DeploymentObservedGeneration != w.Observed.Generation ||
			w.Observed.DeploymentReadyReplicas != w.Observed.DeploymentReplicas ||
			w.Observed.DeploymentUpdatedReplicas != w.Observed.DeploymentReplicas {
			return false
		}
	case eviction:
		if len(w.Observed.Pods) != w.Observed.DeploymentReplicas {
			return false
		}
		for _, p := range w.Observed.Pods {
			if !p.Ready || p.Deleting || p.Phase != "Running" || p.UID == o.Pod.UID {
				return false
			}
		}
		if (!o.Pod.Fault && o.Pod.Failure == "") || o.Submission == nil || o.Request["verb"] != "evict" || o.Request["kind"] != "Pod" ||
			o.Request["name"] != o.Pod.Name || o.Request["namespace"] != labNamespace || o.Request["uid"] != o.Pod.UID || o.Submission.UID != o.Pod.UID ||
			o.Request["resourceVersion"] != o.Submission.Version || o.Before.PDBUID != m.PDBUID || o.Before.PDBDigest != m.PDBDigest ||
			o.Before.SpecDigest != m.SpecDigest {
			return false
		}
	default:
		return false
	}
	witness := false
	for _, v := range l.Verifications[o.ID] {
		witness = witness || (v.Purpose == "verification" && v.Verdict == "SATISFIED" && v.KeyID == "lab-repair-verifier-1" &&
			v.Witness == repairWitnessIdentity && !v.ObservedAt.Before(o.Created))
	}
	intents := 0
	var applied, readback bool
	for _, e := range l.Events {
		if e.Operation != o.ID {
			continue
		}
		switch e.Kind {
		case "AUTHORIZED_INTENT":
			if e.Mandate == o.MandateID && e.RequestDigest == o.RequestDigest && e.Identity == labcompat.RepairExecutorIdentity {
				intents++
			}
		case "EXECUTION_RESULT":
			applied = applied || e.Result == "APPLIED_UNVERIFIED"
		case "INDEPENDENT_READBACK":
			readback = readback || e.Result == "VERIFIED"
		}
	}
	return witness && intents == 1 && applied && readback
}
