package operatorui

import (
	"testing"
	"time"
)

func TestIncidentReconciliationUsesDeploymentIdentityAndRecoveryObservations(t *testing.T) {
	o := Operations{}
	at := time.Now()
	broken := Workload{Name: "worker", UID: "original", Desired: 2, Ready: 1, Updated: 2}
	o.reconcile([]Workload{broken}, at)
	in := o.view.Incidents[0]
	if in.State != "open" || in.Reason != "Replicas unavailable" {
		t.Fatalf("expected live incident, got %#v", in)
	}
	if _, ok := o.review(in.ID); !ok {
		t.Fatal("fresh active incident could not be reviewed")
	}
	broken.GitOps = true
	o.reconcile([]Workload{broken}, at.Add(time.Second))
	if _, ok := o.review(in.ID); ok {
		t.Fatal("opened a live repair for a GitOps-managed workload")
	}
	broken.GitOps = false
	broken.Ready = broken.Desired
	o.reconcile([]Workload{broken}, at.Add(25*time.Second))
	if o.view.Incidents[0].State != "open" {
		t.Fatal("one healthy observation prematurely resolved incident")
	}
	o.reconcile([]Workload{broken}, at.Add(50*time.Second))
	if o.view.Incidents[0].State != "recovered" {
		t.Fatal("repeat healthy observations did not resolve incident")
	}
	broken.Ready--
	o.reconcile([]Workload{broken}, at.Add(time.Minute))
	broken.UID = "replacement"
	broken.Ready = broken.Desired
	o.reconcile([]Workload{broken}, at.Add(2*time.Minute))
	if o.view.Incidents[0].State != "removed" {
		t.Fatal("recreated Deployment must not verify recovery of the original identity")
	}
}

func TestStalledRolloutRecognizedWithOldReplicasReady(t *testing.T) {
	w := Workload{Desired: 3, Ready: 3, Updated: 1, Generation: 2, Observed: 2}
	if reason := workloadIssue(w); reason != "Rollout incomplete" {
		t.Fatalf("expected rollout issue, got %q", reason)
	}
}

func TestIncidentReviewCommandCannotSpecifyTargetOrPrompt(t *testing.T) {
	value := Command{Action: "review_incident", IncidentID: Token()[:32]}
	keys := map[string]bool{"action": true, "incident_id": true}
	if err := validate(value, keys); err != nil {
		t.Fatal(err)
	}
	keys["target_uid"] = true
	if err := validate(value, keys); err == nil {
		t.Fatal("accepted browser-specified workload identity")
	}
}
