package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

type fakeRolloutRepair struct {
	*fakeRepair
	plan   *rolloutRestore
	before RepairSnapshot
	calls  int
}

func TestRolloutPlanUsesOwnedHealthyRevisionAndPreservesScope(t *testing.T) {
	template := func(image string) map[string]any {
		return map[string]any{"metadata": map[string]any{"labels": map[string]any{"app": "sample"}},
			"spec": map[string]any{"automountServiceAccountToken": false, "containers": []any{
				map[string]any{"name": "app", "image": image, "securityContext": map[string]any{
					"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true, "capabilities": map[string]any{"drop": []string{"ALL"}},
				}},
			}}}
	}
	good, broken := template("busybox:1.37.0"), template("missing-image:latest")
	selector := map[string]any{"matchLabels": map[string]any{"app": "sample"}}
	desired := func(t map[string]any) map[string]any {
		return map[string]any{"template": t, "replicas": 3, "selector": selector}
	}
	meta := func(name, uid string) map[string]any {
		return map[string]any{"name": name, "uid": uid, "namespace": namespace, "resourceVersion": "23", "generation": 2}
	}
	replica := func(name, rev string, ready int, t map[string]any) map[string]any {
		m := meta(name, name)
		m["annotations"] = map[string]string{"deployment.kubernetes.io/revision": rev}
		m["ownerReferences"] = []any{map[string]any{"controller": true, "kind": "Deployment", "name": "sample", "uid": "owner"}}
		return map[string]any{"metadata": m, "spec": map[string]any{"template": t}, "status": map[string]int{"readyReplicas": ready}}
	}
	budget := map[string]any{"minAvailable": 1, "selector": selector}
	podMeta := meta("sample-broken-pod", "bad-pod")
	podMeta["ownerReferences"] = []any{map[string]any{"controller": true, "kind": "ReplicaSet", "uid": "broken"}}
	patchCalls := 0
	kube := testHTTPAPI(t, func(w http.ResponseWriter, r *http.Request) {
		var value any
		switch {
		case r.URL.Path == workloadPath("sample") && r.Method == http.MethodPatch:
			patchCalls++
			var patch []map[string]any
			if err := json.NewDecoder(r.Body).Decode(&patch); err != nil ||
				digest(patch) != digest(checkedPatch(Snapshot{UID: "owner", Version: "23"}, "/spec/template", good)) {
				t.Error("rollback patch was not the exact observed healthy template")
			}
			value = map[string]any{}
		case r.URL.Path == workloadPath("sample"):
			value = map[string]any{"metadata": meta("sample", "owner"), "spec": desired(broken),
				"status": map[string]int{"readyReplicas": 3, "updatedReplicas": 1, "observedGeneration": 2}}
		case strings.HasSuffix(r.URL.Path, "/replicasets"):
			value = map[string]any{"items": []any{replica("known-good", "1", 3, good), replica("broken", "2", 0, broken)}}
		case strings.HasSuffix(r.URL.Path, "/pods"):
			value = map[string]any{"items": []any{map[string]any{"metadata": podMeta, "spec": broken["spec"],
				"status": map[string]any{"containerStatuses": []any{map[string]any{"state": map[string]any{
					"waiting": map[string]string{"reason": "ImagePullBackOff"},
				}}}}}}}
		case strings.HasSuffix(r.URL.Path, "/poddisruptionbudgets/sample"):
			value = map[string]any{"metadata": meta("sample", "budget"), "spec": budget,
				"status": map[string]int{"observedGeneration": 2, "currentHealthy": 3, "desiredHealthy": 1}}
		case strings.HasSuffix(r.URL.Path, "/horizontalpodautoscalers"):
			value = map[string]any{"items": []any{}}
		default:
			t.Errorf("unexpected API path %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(value)
	})
	api := &RepairKube{kube, "fixture"}
	ctx := context.Background()
	grant := RepairMandate{DeploymentName: "sample", AllowRestore: true, OwnerUID: "owner", PDBUID: "budget",
		PDBDigest: digest(budget), SpecDigest: digest(desired(good)), TemplateDigest: digest(good)}
	facts, err := api.rollbackFacts(ctx, "sample")
	if err != nil || eligibleRestoreRevision(facts, grant) != "1" {
		t.Fatalf("did not expose the unique pinned revision: %v", err)
	}
	unpinned := grant
	unpinned.TemplateDigest = digest("different-template")
	if eligibleRestoreRevision(facts, unpinned) != "" {
		t.Fatal("exposed a revision outside the reviewed template")
	}
	denied := grant
	denied.SpecDigest = digest("unreviewed")
	if _, _, err := api.planRestore(ctx, "sample", "1", denied); err == nil {
		t.Fatal("rollback allowed drift outside the reviewed template")
	}
	before, plan, err := api.planRestore(ctx, "sample", "1", grant)
	if err != nil || before.TemplateDigest != digest(broken) || plan.RestoredTemplate != digest(good) {
		t.Fatalf("rollback unavailable for the observed failure: %v", err)
	}
	if err := api.submitRestore(ctx, "sample", plan); err != nil || patchCalls != 1 {
		t.Fatalf("rollback submission failed: %v, calls=%d", err, patchCalls)
	}
}

func (f *fakeRolloutRepair) rollbackFacts(context.Context, string) (rolloutFacts, error) {
	return rolloutFacts{}, nil
}

func (f *fakeRolloutRepair) planRestore(_ context.Context, name, revision string, g RepairMandate) (RepairSnapshot, *rolloutRestore, error) {
	if name != f.before.DeploymentName || revision != f.plan.Revision || !g.AllowRestore {
		return RepairSnapshot{}, nil, errors.New("wrong rollback scope")
	}
	copy := *f.plan
	return f.before, &copy, nil
}

func (f *fakeRolloutRepair) submitRestore(context.Context, string, *rolloutRestore) error {
	f.calls++
	f.state.Generation = f.before.Generation + 1
	return nil
}

func TestRolloutRepairRequiresExplicitAuthorityAndExactPlan(t *testing.T) {
	ctx := context.Background()
	e, f, now := repairTestEngine(t)
	f.state.DeploymentName = repairName
	f.state.DeploymentReplicas = 2
	f.state.Pods[1].Ready = true
	f.state.CurrentHealthy = 2
	rollout := &fakeRolloutRepair{fakeRepair: f, before: f.state,
		plan: &rolloutRestore{Revision: "1", RestoredSpec: f.state.SpecDigest, RestoredTemplate: f.state.TemplateDigest,
			Before: Snapshot{UID: f.state.DeploymentUID, Version: "10", WriteValue: "reviewed"}}}
	rollout.before.Generation = 2
	e.api = rollout
	if _, err := e.grant(ctx, repairName, "", time.Minute, 2, 60); err != nil {
		t.Fatal(err)
	}
	if _, err := e.proposeRestore(ctx, "1"); err == nil || !strings.Contains(err.Error(), "HITL_REQUIRED") {
		t.Fatalf("ordinary Pod mandate accepted a rollout: %v", err)
	}
	g, err := e.grant(ctx, repairName, "", time.Minute, 2, 60, true)
	if err != nil {
		t.Fatal(err)
	}
	first, err := e.proposeRestore(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	rollout.plan.Before.Version = "11"
	if _, err = e.execute(ctx, first.ID, first.Digest); err == nil || rollout.calls != 0 {
		t.Fatalf("stale plan mutated Deployment: %v", err)
	}
	second, err := e.proposeRestore(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	result, err := e.execute(ctx, second.ID, second.Digest)
	if err != nil || result.Status != "VERIFIED" || rollout.calls != 1 || e.state.Mandates[g.ID].Uses != 1 {
		t.Fatalf("unexpected result %+v, %v, calls=%d", result, err, rollout.calls)
	}
	*now = now.Add(time.Second)
	if err := e.stop(); err != nil {
		t.Fatal(err)
	}
	if _, err = e.proposeRestore(ctx, "1"); err == nil || rollout.calls != 1 {
		t.Fatalf("revoked mandate accepted a rollout: %v", err)
	}
}
