package engine

import (
	"errors"
	"testing"
	"time"

	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

// replace simulates the ReplicaSet controller after an eviction: a new Ready Pod.
func (f *fx) replace(dep, suffix string) {
	f.c.put(pod(dep, 1, suffix, "docker.io/library/nginx:1.27", true, f.clk.Now()))
	f.c.edit("PodDisruptionBudget", dep, func(o Object) {
		obj(o, "status")["currentHealthy"] = obj(o, "status")["expectedPods"]
	})
}

func (f *fx) detectOne(e *Engine) DetectorOutcome {
	f.t.Helper()
	out, err := e.RunDetectors(ctx)
	f.must(err)
	if len(out) != 1 {
		f.t.Fatalf("detector outcomes %+v", out)
	}
	return out[0]
}

// Lab: TestStandingMandateEvictsOnceAndVerifies,
// TestEvictionIsOnlyNamedUIDVersionPreconditionedPOST.
func TestMandateEvictsOnceAndVerifies(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3)
	m := f.mandate(policy.EvictUnhealthyPod, "web", 2, 60)
	if o := f.detectOne(f.hotl); !o.Healthy {
		t.Fatalf("healthy deployment: %+v", o)
	}
	f.clk.Advance(61 * time.Second)
	f.c.edit("Pod", "web-h1-p1", func(o Object) {
		obj(o, "status")["conditions"] = []any{map[string]any{"type": "Ready", "status": "False",
			"lastTransitionTime": f.clk.Now().Add(-time.Minute).Format(time.RFC3339)}}
		obj(o, "status")["containerStatuses"] = []any{map[string]any{"name": "app", "state": map[string]any{"waiting": map[string]any{"reason": "CrashLoopBackOff"}}}}
	})
	f.c.edit("PodDisruptionBudget", "web", func(o Object) { obj(o, "status")["currentHealthy"] = float64(2) })
	o := f.detectOne(f.hotl)
	if o.Refusal != nil || o.Operation == nil || o.Operation.Status != store.StatusAppliedUnverified || o.Operation.MandateID != m.ID {
		t.Fatalf("outcome %+v", o)
	}
	w := f.writes()
	if len(w) != 1 || w[0].Verb != "evict" || w[0].Kind != "Pod" || w[0].Name != "web-h1-p1" || w[0].UID != "uid-pod-web-p1" ||
		w[0].Version == "" || len(w[0].Patch) != 0 {
		t.Fatalf("writes %+v", w)
	}
	p, err := f.st.Proposal(ctx, o.Proposal)
	f.must(err)
	if p.Origin != "detector" || p.MandateID != m.ID || p.Tier != "HOTL_ELIGIBLE" {
		t.Fatalf("proposal %+v", p)
	}
	// Before the replacement is Ready the witness cannot confirm the repair.
	f.clk.Advance(time.Second)
	status, err := f.hotl.Verify(ctx, o.Operation.ID)
	f.must(err)
	if status != store.StatusAppliedUnverified {
		t.Fatalf("verified without a replacement: %s", status)
	}
	f.replace("web", "p9")
	status, err = f.hotl.Verify(ctx, o.Operation.ID)
	f.must(err)
	if status != store.StatusVerified {
		t.Fatalf("verify %s", status)
	}
	got, _ := f.st.Mandate(ctx, m.ID)
	if got.Uses != 1 || got.Status != "ACTIVE" {
		t.Fatalf("mandate %+v", got)
	}
	// Not due again before min_interval_seconds.
	if out, _ := f.hotl.RunDetectors(ctx); len(out) != 0 {
		t.Fatalf("checked before the interval: %+v", out)
	}
	f.clk.Advance(61 * time.Second)
	if o := f.detectOne(f.hotl); !o.Healthy {
		t.Fatalf("after repair %+v", o)
	}
	if f.events("CHECK_HEALTHY") != 2 {
		t.Fatal("healthy checks not recorded")
	}
}

// Lab: TestCandidateRequiresRemainingHealthyCapacity and the Observe refusals.
func TestEvictionCandidateRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		setup func(*fx)
		code  string
	}{
		"two failing": {func(f *fx) { f.repairable("web", 3, "p0", "p1") }, "INSUFFICIENT_HEALTHY_CAPACITY"},
		"two failing, budget allows": {func(f *fx) {
			f.repairable("web", 4, "p0", "p1")
			f.c.edit("PodDisruptionBudget", "web", func(o Object) { obj(o, "status")["desiredHealthy"] = float64(2) })
		}, "NO_SAFE_REPAIR_CANDIDATE"},
		"pdb unhealthy": {func(f *fx) {
			f.repairable("web", 3, "p1")
			f.c.edit("PodDisruptionBudget", "web", func(o Object) { obj(o, "status")["currentHealthy"] = float64(1) })
		}, "INSUFFICIENT_HEALTHY_CAPACITY"},
		"converging": {func(f *fx) {
			f.repairable("web", 3, "p1")
			f.c.edit("Pod", "web-h1-p2", func(o Object) { obj(o, "metadata")["deletionTimestamp"] = "2026-01-01T00:00:00Z" })
		}, "REPAIR_ALREADY_CONVERGING"},
		"no signal": {func(f *fx) {
			f.repairable("web", 3, "p1")
			f.c.edit("Pod", "web-h1-p1", func(o Object) { delete(obj(o, "status"), "containerStatuses") })
			f.c.edit("Pod", "web-h1-p1", func(o Object) {
				obj(o, "status")["conditions"] = []any{map[string]any{"type": "Ready", "status": "False",
					"lastTransitionTime": time.Now().UTC().Format(time.RFC3339)}}
			})
		}, "NO_SAFE_REPAIR_CANDIDATE"},
		"foreign pod": {func(f *fx) {
			f.repairable("web", 3, "p1")
			f.c.edit("Pod", "web-h1-p0", func(o Object) {
				obj(o, "metadata")["ownerReferences"] = []any{map[string]any{"kind": "ReplicaSet", "uid": "uid-other", "controller": true}}
			})
		}, "FOREIGN_REPAIR_OWNER"},
		"privileged pod": {func(f *fx) {
			f.repairable("web", 3, "p1")
			f.c.edit("Pod", "web-h1-p0", func(o Object) { obj(o, "spec")["hostNetwork"] = true })
		}, "UNSAFE_REPAIR_POD"},
		"no pdb": {func(f *fx) { f.repairable("web", 3, "p1"); f.c.remove("PodDisruptionBudget", "web") }, "PDB_MISSING"},
		"two pdbs": {func(f *fx) {
			f.repairable("web", 3, "p1")
			second := pdb("web", 3)
			obj(second, "metadata")["name"] = "web-2"
			f.c.put(second)
		}, "DISRUPTION_PROTECTION_NOT_PROVEN"},
		"stale pdb": {func(f *fx) {
			f.repairable("web", 3, "p1")
			f.c.edit("PodDisruptionBudget", "web", func(o Object) { obj(o, "metadata")["generation"] = float64(2) })
		}, "DISRUPTION_PROTECTION_NOT_PROVEN"},
		"one replica": {func(f *fx) { f.repairable("web", 1) }, "INSUFFICIENT_REPLICAS"},
		"rolling": {func(f *fx) {
			f.repairable("web", 3, "p1")
			f.c.edit("Deployment", "web", func(o Object) { obj(o, "status")["updatedReplicas"] = float64(2) })
		}, "ROLLOUT_NOT_STABLE"},
		"autoscaled": {func(f *fx) {
			f.repairable("web", 3, "p1")
			f.c.put(Object{"kind": "HorizontalPodAutoscaler", "metadata": map[string]any{"name": "web", "namespace": ns},
				"spec": map[string]any{"scaleTargetRef": map[string]any{"kind": "Deployment", "name": "web"}}})
		}, "AUTOSCALER_OWNS_TARGET"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFx(t)
			c.setup(f)
			_, err := f.hitl.Propose(ctx, Request{Action: policy.EvictUnhealthyPod, Namespace: ns, Name: "web", Parameters: `{}`, Origin: "agent", Proposer: agent()})
			wantCode(t, err, c.code)
		})
	}
}

// Lab: TestDeniesMissingRevokedExpiredAndForeignAuthority.
func TestMandateRevokedExpiredOrExhausted(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3, "p1")
	f.repairable("api", 3, "p1")
	f.repairable("db", 3, "p1")
	revoked := f.mandate(policy.EvictUnhealthyPod, "web", 3, 60)
	f.must(f.st.RevokeMandate(ctx, revoked.ID, human("carol"), "stop"))
	expired := f.mandate(policy.EvictUnhealthyPod, "api", 3, 60)
	f.clk.Advance(3601 * time.Second)
	_ = expired
	f.must(renewLeases(f))
	out, err := f.hotl.RunDetectors(ctx)
	f.must(err)
	if len(out) != 1 || Code(out[0].Refusal) != store.CodeMandateExpired {
		t.Fatalf("outcomes %+v", out)
	}
	if len(f.writes()) != 0 {
		t.Fatal("revoked or expired mandate reached the API")
	}
	if f.events("DETECTOR_REFUSED") != 1 {
		t.Fatal("refusal not recorded")
	}

	// A single-use mandate is EXHAUSTED by its one claim.
	once := f.mandate(policy.EvictUnhealthyPod, "db", 1, 60)
	o := f.detectOne(f.hotl)
	if o.Operation == nil || o.Operation.Status != store.StatusAppliedUnverified {
		t.Fatalf("outcome %+v", o)
	}
	got, _ := f.st.Mandate(ctx, once.ID)
	if got.Status != "EXHAUSTED" || got.Uses != 1 {
		t.Fatalf("mandate %+v", got)
	}
}

func renewLeases(f *fx) error {
	for _, p := range []string{"hitl", "hotl"} {
		if ok, err := f.st.AcquireLease(ctx, p, "exec-1", 24*time.Hour); err != nil || !ok {
			return errors.Join(err, errors.New("lease "+p))
		}
	}
	return nil
}

// Lab: TestRevocationWhileLiveReadIsPreparing.
func TestRevocationDuringRevalidationWins(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3, "p1")
	m := f.mandate(policy.EvictUnhealthyPod, "web", 3, 60)
	reads := 0
	f.c.onRead = func(kind, _ string) {
		reads++
		// The detector's own reads come first; revoke once execution re-reads.
		if reads == 12 {
			f.must(f.st.RevokeMandate(ctx, m.ID, human("carol"), "stop"))
		}
	}
	o := f.detectOne(f.hotl)
	wantCode(t, o.Refusal, store.CodeMandateState)
	if len(f.writes()) != 0 {
		t.Fatal("revoked mandate reached the API")
	}
	got, _ := f.st.Mandate(ctx, m.ID)
	if got.Uses != 0 || got.Status != "REVOKED" {
		t.Fatalf("mandate %+v", got)
	}
}

// Mandate pins: a human changing the Deployment or its PDB ends the delegation.
func TestMandatePinsHold(t *testing.T) {
	for name, change := range map[string]func(*fx){
		"template": func(f *fx) {
			f.c.edit("Deployment", "web", func(o Object) { obj(o, "spec", "template", "metadata", "labels")["tier"] = "x" })
		},
		"pdb": func(f *fx) {
			f.c.edit("PodDisruptionBudget", "web", func(o Object) { obj(o, "spec")["minAvailable"] = float64(1) })
		},
		"recreated": func(f *fx) {
			f.c.edit("Deployment", "web", func(o Object) { obj(o, "metadata")["uid"] = "uid-new" })
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFx(t)
			f.repairable("web", 3, "p1")
			m := f.mandate(policy.EvictUnhealthyPod, "web", 3, 60)
			change(f)
			o := f.detectOne(f.hotl)
			if o.Refusal == nil || o.Operation != nil || len(f.writes()) != 0 {
				t.Fatalf("outcome %+v", o)
			}
			got, _ := f.st.Mandate(ctx, m.ID)
			if got.Uses != 0 {
				t.Fatal("a refusal consumed a use")
			}
		})
	}
}

// The PodDisruptionBudget refusing (429) is REFUSED: the use stays consumed,
// the block clears, the mandate stays ACTIVE.
func TestEvictionRefusedByDisruptionBudget(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3, "p1")
	m := f.mandate(policy.EvictUnhealthyPod, "web", 3, 60)
	f.c.blockPD = true
	o := f.detectOne(f.hotl)
	if o.Operation == nil || o.Operation.Status != store.StatusRefused {
		t.Fatalf("outcome %+v", o)
	}
	got, _ := f.st.Mandate(ctx, m.ID)
	if got.Uses != 1 || got.Status != "ACTIVE" {
		t.Fatalf("mandate %+v", got)
	}
	if blocks, _ := f.st.OpenBlocks(ctx); len(blocks) != 0 {
		t.Fatal("an answered refusal left the target blocked")
	}
}

// Lab: repair_parallel_test — an uncertain outcome suspends its mandate and
// blocks only its own Deployment.
func TestUncertainOutcomeIsolatedPerDeployment(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3, "p1")
	f.repairable("api", 3, "p1")
	mWeb := f.mandate(policy.EvictUnhealthyPod, "web", 3, 60)
	mAPI := f.mandate(policy.EvictUnhealthyPod, "api", 3, 60)
	f.c.answer = func(c APICall) (bool, error) {
		if c.Name == "web-h1-p1" {
			return false, &APIError{Code: 503}
		}
		return true, nil
	}
	out, err := f.hotl.RunDetectors(ctx)
	f.must(err)
	if len(out) != 2 {
		t.Fatalf("outcomes %+v", out)
	}
	byMandate := map[string]DetectorOutcome{out[0].MandateID: out[0], out[1].MandateID: out[1]}
	if s := byMandate[mWeb.ID].Operation.Status; s != store.StatusUnknown {
		t.Fatalf("web %s", s)
	}
	if s := byMandate[mAPI.ID].Operation.Status; s != store.StatusAppliedUnverified {
		t.Fatalf("api %s", s)
	}
	web, _ := f.st.Mandate(ctx, mWeb.ID)
	api, _ := f.st.Mandate(ctx, mAPI.ID)
	if web.Status != "SUSPENDED" || api.Status != "ACTIVE" {
		t.Fatalf("mandates web %s api %s", web.Status, api.Status)
	}
	// After a restart nothing is replayed and the web block remains.
	f.restart()
	f.clk.Advance(61 * time.Second)
	out, err = f.hotl.RunDetectors(ctx)
	f.must(err)
	if len(out) != 1 || out[0].MandateID != mAPI.ID {
		t.Fatalf("after restart %+v", out)
	}
	n := 0
	for _, w := range f.writes() {
		if w.Name == "web-h1-p1" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the uncertain eviction was sent %d times", n)
	}
}

// brokenRollout: revision 1 is healthy and owned, revision 2 is current and
// its Pods cannot pull the image.
func (f *fx) brokenRollout(name string) {
	f.c.edit("Deployment", name, func(o Object) {
		obj(o, "spec")["template"] = template(name, "docker.io/library/nginx:broken")
		obj(o, "metadata")["generation"] = float64(2)
		obj(o, "status")["observedGeneration"] = float64(2)
		obj(o, "status")["updatedReplicas"] = float64(1)
		obj(o, "status")["readyReplicas"] = float64(3)
	})
	f.c.put(replicaSet(name, 2, "docker.io/library/nginx:broken", 0))
	p := pod(name, 2, "b0", "docker.io/library/nginx:broken", false, f.clk.Now())
	obj(p, "status")["containerStatuses"] = []any{map[string]any{"name": "app", "state": map[string]any{"waiting": map[string]any{"reason": "ImagePullBackOff"}}}}
	f.c.put(p)
}

// Lab: TestPlanUsesOwnedHealthyRevisionAndPreservesScope.
func TestRestoreOneTime(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3)
	f.brokenRollout("web")
	f.c.put(replicaSet("web", 3, "docker.io/library/nginx:1.26", 0))
	for params, code := range map[string]string{
		`{"revision":"3"}`:  "NO_ELIGIBLE_REVISION",
		`{"revision":"2"}`:  CodeNoChange,
		`{"revision":"9"}`:  "NO_ELIGIBLE_REVISION",
		`{"revision":"01"}`: CodeBadParameters,
		`{"revision":1}`:    CodeBadParameters,
	} {
		_, err := f.hitl.Propose(ctx, Request{Action: policy.RestoreRollout, Namespace: ns, Name: "web", Parameters: params, Origin: "agent", Proposer: agent()})
		if Code(err) != code {
			t.Errorf("%s: got %q (%v), want %s", params, Code(err), err, code)
		}
	}
	p := f.propose(policy.RestoreRollout, "web", `{"revision":"1"}`)
	a := f.approve(p, "alice")
	op, err := f.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	f.must(err)
	w := f.writes()
	if len(w) != 1 || w[0].Patch[2].Op != "replace" || w[0].Patch[2].Path != "/spec/template" {
		t.Fatalf("writes %+v", w)
	}
	d, _ := f.c.Get(ctx, "Deployment", ns, "web")
	if digest(obj(d, "spec", "template")) != digest(template("web", "docker.io/library/nginx:1.27")) {
		t.Fatal("restored template is not revision 1 without its pod-template-hash")
	}
	// The controller completes the rollout.
	f.c.edit("Deployment", "web", func(o Object) {
		obj(o, "status")["observedGeneration"] = obj(o, "metadata")["generation"]
		obj(o, "status")["updatedReplicas"] = float64(3)
		obj(o, "status")["readyReplicas"] = float64(3)
	})
	f.clk.Advance(time.Second)
	status, err := f.hitl.Verify(ctx, op.ID)
	f.must(err)
	if status != store.StatusVerified {
		t.Fatalf("verify %s", status)
	}
}

// Lab: TestRolloutRepairRequiresExplicitAuthorityAndExactPlan — under a
// mandate only the pinned template, and only while the rollout fails.
func TestRestoreMandate(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3)
	f.repairable("api", 3)
	f.brokenRollout("api")
	_, err := f.hotl.RequestMandate(ctx, MandateRequest{Action: policy.RestoreRollout, Namespace: ns, Name: "api", TTLSeconds: 600, MaxUses: 1,
		MinIntervalSeconds: 60, RequestedBy: human("alice")})
	wantCode(t, err, "ROLLOUT_NOT_STABLE")

	m := f.mandate(policy.RestoreRollout, "web", 2, 60)
	if o := f.detectOne(f.hotl); !o.Healthy {
		t.Fatalf("healthy rollout: %+v", o)
	}
	f.brokenRollout("web")
	f.clk.Advance(61 * time.Second)
	o := f.detectOne(f.hotl)
	if o.Refusal != nil || o.Operation == nil || o.Operation.Status != store.StatusAppliedUnverified {
		t.Fatalf("outcome %+v", o)
	}
	got, _ := f.st.Mandate(ctx, m.ID)
	if got.Uses != 1 {
		t.Fatalf("mandate %+v", got)
	}
}

func TestRestoreMandateRefusesUnpinnedTemplate(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3)
	m := f.mandate(policy.RestoreRollout, "web", 2, 60)
	// A human rolls out revision 2 (healthy), then revision 3 breaks: revision 2
	// is healthy and owned but not the template the mandate pinned.
	f.c.remove("ReplicaSet", "web-h1")
	f.c.put(replicaSet("web", 2, "docker.io/library/nginx:1.28", 3))
	f.c.edit("Deployment", "web", func(o Object) {
		obj(o, "spec")["template"] = template("web", "docker.io/library/nginx:broken")
		obj(o, "status")["updatedReplicas"] = float64(1)
	})
	f.c.put(replicaSet("web", 3, "docker.io/library/nginx:broken", 0))
	p := pod("web", 3, "b0", "docker.io/library/nginx:broken", false, f.clk.Now())
	obj(p, "status")["containerStatuses"] = []any{map[string]any{"name": "app", "state": map[string]any{"waiting": map[string]any{"reason": "CrashLoopBackOff"}}}}
	f.c.put(p)
	o := f.detectOne(f.hotl)
	wantCode(t, o.Refusal, "HITL_REQUIRED")
	if len(f.writes()) != 0 {
		t.Fatal("an unpinned template was restored under a mandate")
	}
	got, _ := f.st.Mandate(ctx, m.ID)
	if got.Uses != 0 {
		t.Fatal("a refusal consumed a use")
	}
}

// A detector proposal of one mandate never executes under another.
func TestDetectorProposalBoundToItsMandate(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3, "p1")
	f.repairable("api", 3, "p1")
	mWeb := f.mandate(policy.EvictUnhealthyPod, "web", 3, 60)
	f.c.blockPD = true
	o := f.detectOne(f.hotl)
	mAPI := f.mandate(policy.EvictUnhealthyPod, "api", 3, 60)
	_ = mWeb
	_, err := f.hotl.execute(ctx, store.ClaimRequest{ProposalID: o.Proposal, MandateID: mAPI.ID})
	if Code(err) == "" {
		t.Fatal("a proposal executed under a foreign mandate")
	}
	// And a human proposal cannot run under a mandate at all.
	p := f.propose(policy.EvictUnhealthyPod, "api", `{}`)
	_, err = f.hotl.execute(ctx, store.ClaimRequest{ProposalID: p.ID, MandateID: mAPI.ID})
	if Code(err) == "" {
		t.Fatal("a human proposal executed under a mandate")
	}
}

// Policy changes end every delegation made under the old policy.
func TestPolicyChangeStopsMandates(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3, "p1")
	f.mandate(policy.EvictUnhealthyPod, "web", 3, 60)
	stricter := loadPolicy(t, func(s string) string {
		return replaceOnce(t, s, "maxUses: 10", "maxUses: 5")
	})
	e := f.engine("hotl", "system:serviceaccount:kagent-execution:ok-hotl-executor")
	e.cfg.Policy = stricter
	f.must(e.ActivatePolicy(ctx, "admin"))
	_, err := f.hotl.RunDetectors(ctx)
	wantCode(t, err, store.CodePolicyChanged)
	out, err := e.RunDetectors(ctx)
	f.must(err)
	if len(out) != 1 || Code(out[0].Refusal) != store.CodePolicyChanged || len(f.writes()) != 0 {
		t.Fatalf("outcomes %+v", out)
	}
}

// Lab: repaired() — the read-back must show this eviction's effect.
func TestEvictionVerificationNeedsTheReplacement(t *testing.T) {
	for name, after := range map[string]func(*fx){
		// The eviction was acknowledged but not applied, and the Pod recovered.
		"self-healed": func(f *fx) {
			f.c.edit("Pod", "web-h1-p1", func(o Object) {
				obj(o, "status")["conditions"] = []any{map[string]any{"type": "Ready", "status": "True", "lastTransitionTime": "2026-01-01T00:00:00Z"}}
			})
		},
		// A Pod that was Ready before was lost and replaced too.
		"collateral": func(f *fx) {
			f.c.remove("Pod", "web-h1-p1")
			f.c.remove("Pod", "web-h1-p0")
			f.replace("web", "p8")
			f.replace("web", "p9")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFx(t)
			f.repairable("web", 3, "p1")
			f.mandate(policy.EvictUnhealthyPod, "web", 3, 60)
			f.c.answer = func(APICall) (bool, error) { return false, nil }
			o := f.detectOne(f.hotl)
			if o.Operation == nil {
				t.Fatalf("outcome %+v", o)
			}
			after(f)
			status, err := f.hotl.Verify(ctx, o.Operation.ID)
			f.must(err)
			if status != store.StatusAppliedUnverified {
				t.Fatalf("verified: %s", status)
			}
		})
	}
}

// Lab: the failure signals of repair_kubernetes.go, each on its own: a Pod
// that only just turned unready qualifies only through an explicit signal.
func TestEvictionFailureSignals(t *testing.T) {
	for name, c := range map[string]struct {
		status map[string]any
		since  time.Duration
		ok     bool
	}{
		"fixture exit code": {map[string]any{"lastState": map[string]any{"terminated": map[string]any{"exitCode": float64(23)}}}, time.Second, true},
		"other exit code":   {map[string]any{"lastState": map[string]any{"terminated": map[string]any{"exitCode": float64(1)}}}, time.Second, false},
		"oom killed":        {map[string]any{"lastState": map[string]any{"terminated": map[string]any{"reason": "OOMKilled", "exitCode": float64(137)}}}, time.Second, true},
		"crash loop":        {map[string]any{"state": map[string]any{"waiting": map[string]any{"reason": "CrashLoopBackOff"}}}, time.Second, true},
		"readiness 31s":     {map[string]any{}, 31 * time.Second, true},
		"readiness 29s":     {map[string]any{}, 29 * time.Second, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFx(t)
			f.repairable("web", 3, "p1")
			f.c.edit("Pod", "web-h1-p1", func(o Object) {
				status := map[string]any{"name": "app"}
				for k, v := range c.status {
					status[k] = v
				}
				obj(o, "status")["containerStatuses"] = []any{status}
				obj(o, "status")["conditions"] = []any{map[string]any{"type": "Ready", "status": "False",
					"lastTransitionTime": f.clk.Now().Add(-c.since).Format(time.RFC3339)}}
			})
			_, err := f.hitl.Propose(ctx, Request{Action: policy.EvictUnhealthyPod, Namespace: ns, Name: "web", Parameters: `{}`, Origin: "agent", Proposer: agent()})
			if c.ok && err != nil {
				t.Fatal(err)
			}
			if !c.ok {
				wantCode(t, err, "NO_SAFE_REPAIR_CANDIDATE")
			}
		})
	}
}
