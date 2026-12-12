package labconsole

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	apps "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	"openkubes.org/research/ok-control-plane/internal/labcompat"
	"openkubes.org/research/ok236/executor/operatorui"
)

func TestCollectorUsesOwnerChainAndBoundedEvidence(t *testing.T) {
	yes := true
	owned := func(kind string, uid types.UID) []metav1.OwnerReference {
		return []metav1.OwnerReference{{Kind: kind, UID: uid, Controller: &yes}}
	}
	d := apps.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: labNamespace, Name: "web", UID: "d", Labels: map[string]string{"app.kubernetes.io/managed-by": "Helm"}}}
	rs := apps.ReplicaSet{ObjectMeta: metav1.ObjectMeta{Namespace: labNamespace, UID: "rs", OwnerReferences: owned("Deployment", "d")}}
	p := core.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: labNamespace, Name: "web-one", UID: "pod", OwnerReferences: owned("ReplicaSet", "rs")},
		Status: core.PodStatus{ContainerStatuses: []core.ContainerStatus{{State: core.ContainerState{Waiting: &core.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}}}}}
	foreign := p.DeepCopy()
	foreign.Name, foreign.Namespace = "foreign", "default"
	unrelated := p.DeepCopy()
	unrelated.Name, unrelated.OwnerReferences = "unrelated", owned("ReplicaSet", "other")
	events := []core.Event{}
	for i := range 8 {
		events = append(events, core.Event{ObjectMeta: metav1.ObjectMeta{Namespace: labNamespace, CreationTimestamp: metav1.NewTime(time.Unix(int64(i)+1, 0))},
			Type: core.EventTypeWarning, Reason: "BackOff", Message: "private message", InvolvedObject: core.ObjectReference{UID: "pod", Name: "web-one"}})
	}
	w := projectWorkloads([]apps.Deployment{d}, []apps.ReplicaSet{rs}, []core.Pod{p, *foreign, *unrelated}, events)
	if len(w) != 1 || !w[0].GitOps || w[0].Desired != 1 || len(w[0].Pods) != 1 || w[0].Pods[0].Name != "web-one" ||
		len(w[0].Pods[0].Reasons) != 1 || w[0].Pods[0].Reasons[0] != "CrashLoopBackOff" {
		t.Fatalf("bad ownership projection: %+v", w)
	}
	var warnings []map[string]any
	if err := json.Unmarshal(w[0].Warnings, &warnings); err != nil || len(warnings) != 6 || strings.Contains(string(w[0].Warnings), "private message") {
		t.Fatalf("bad warning projection: %s", w[0].Warnings)
	}
}

func TestForeignClusterStopsBeforeOperatorTransport(t *testing.T) {
	k := fake.NewClientset(&core.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "kube-system", UID: "foreign"}})
	b := Backend{cluster: &cluster{host: k, uid: "expected"}, gate: make(chan struct{}, 1)}
	b.client.forward = func(context.Context, destination) (string, func(), error) {
		t.Fatal("wrong cluster reached operator transport")
		return "", nil, nil
	}
	if _, err := b.Run(context.Background(), operatorui.Command{Action: "stop"}); err == nil {
		t.Fatal("foreign cluster was accepted")
	}
}

func TestResourceInspectionUsesOwnedReadOnlyEndpoint(t *testing.T) {
	name := "healthy"
	var mismatch atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Method string `json:"method"`
			Params struct {
				Name      string            `json:"name"`
				Arguments map[string]string `json:"arguments"`
			} `json:"params"`
		}
		if r.Method != http.MethodPost || r.URL.Path != "/diagnose" || r.Header.Get("Authorization") != "Bearer read-key" ||
			json.NewDecoder(r.Body).Decode(&request) != nil || request.Method != "tools/call" ||
			request.Params.Name != "inspect_resource" || request.Params.Arguments["kind"] != "Service" ||
			request.Params.Arguments["name"] != name || len(request.Params.Arguments) != 2 {
			t.Error("console did not use the scoped diagnosis endpoint")
		}
		resultName := name
		if mismatch.Load() {
			resultName = "unrelated"
		}
		raw, err := json.Marshal(labcompat.ResourceEvidence{Kind: "Service", Namespace: labNamespace,
			Name: resultName, UID: "service", ObservedAt: time.Now().UTC(), Facts: map[string]any{"type": "ClusterIP"}})
		if err != nil {
			t.Error(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "resource-inspection", "result": map[string]any{"content": []map[string]string{{"type": "text", "text": string(raw)}}},
		})
	}))
	defer server.Close()
	k := fake.NewClientset(&core.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "kube-system", UID: "owned"}})
	calls := 0
	b := Backend{cluster: &cluster{host: k, uid: "owned"}, gate: make(chan struct{}, 1), client: client{
		diagnoseKey: "read-key",
		forward: func(_ context.Context, target destination) (string, func(), error) {
			if target != hitlDiagnosis {
				t.Fatal("console did not use the HITL diagnosis destination")
			}
			calls++
			return server.URL, func() {}, nil
		},
	}}
	command := operatorui.Command{Action: "inspect_resource", ResourceKind: "Service", ResourceName: name}
	if raw, err := b.Run(context.Background(), command); err != nil || !strings.Contains(string(raw), `"type":"ClusterIP"`) {
		t.Fatalf("unexpected inspection response: %s %v", raw, err)
	}
	mismatch.Store(true)
	if _, err := b.Run(context.Background(), command); err == nil {
		t.Fatal("mismatched resource evidence was accepted")
	}
	b.cluster.uid = "foreign"
	if _, err := b.Run(context.Background(), command); err == nil || calls != 2 {
		t.Fatal("unexpected cluster reached the read endpoint")
	}
}

func TestNativeStartupWaitsForReachableControllerAndUI(t *testing.T) {
	var probes atomic.Int32
	var closes, attempts int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/health" || r.Header.Get("Authorization") != "" {
			t.Errorf("invalid startup probe: %s %s", r.Method, r.URL.Path)
		}
		if probes.Add(1) == 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	lifetime, cancelLifetime := context.WithCancel(context.Background())
	defer cancelLifetime()
	startup, cancelStartup := context.WithTimeout(lifetime, 3*time.Second)
	defer cancelStartup()
	base, closeUI, err := waitForNativeUI(lifetime, startup, time.Millisecond,
		func(ctx, setup context.Context, target destination) (string, func(), error) {
			if ctx != lifetime || setup != startup {
				t.Fatal("tunnel lifetime and startup deadline were confused")
			}
			attempts++
			if attempts == 1 {
				return "", nil, errNoReadyPod
			}
			want := controller
			if attempts%2 == 1 {
				want = nativeUI
			}
			if target != want {
				t.Fatalf("attempt %d: got %s, want %s", attempts, target.name, want.name)
			}
			return server.URL, func() { closes++ }, nil
		})
	if err != nil || base != server.URL || probes.Load() != 4 || closes != 3 {
		t.Fatalf("unexpected startup result: %s, probes=%d closed=%d err=%v", base, probes.Load(), closes, err)
	}
	cancelStartup()
	if lifetime.Err() != nil {
		t.Fatal("the startup deadline cancelled the running tunnel")
	}
	closeUI()
}

func TestNativeStartupCannotRetryPastAnOwnershipFailure(t *testing.T) {
	wrongCluster := errors.New("lab ownership check failed")
	calls := 0
	_, _, err := waitForNativeUI(context.Background(), context.Background(), time.Millisecond,
		func(context.Context, context.Context, destination) (string, func(), error) {
			calls++
			return "", nil, wrongCluster
		})
	if calls != 1 || !errors.Is(err, wrongCluster) {
		t.Fatalf("unexpected handling of ownership failure: %d %v", calls, err)
	}
}

func TestPDBSetupForStalledRolloutRequiresReviewedUIDAndGeneration(t *testing.T) {
	two := int32(2)
	d := &apps.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: labNamespace, Name: "stalled", UID: "reviewed", Generation: 4},
		Spec:   apps.DeploymentSpec{Replicas: &two, Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "stalled"}}},
		Status: apps.DeploymentStatus{ObservedGeneration: 4, UpdatedReplicas: 1, ReadyReplicas: 1}}
	k := fake.NewClientset(d, &core.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "kube-system", UID: "owned"}})
	witness := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"PDB_MISSING: create a PodDisruptionBudget"}`))
	}))
	defer witness.Close()
	b := Backend{cluster: &cluster{host: k, reader: k, uid: "owned"}, client: client{
		forward: func(context.Context, destination) (string, func(), error) { return witness.URL, func() {}, nil },
	}}
	ctx := context.Background()
	binding := pdbSetupBinding(d)
	newGeneration, replacement := d.DeepCopy(), d.DeepCopy()
	newGeneration.Generation++
	replacement.UID = "replacement"
	for _, changed := range []*apps.Deployment{newGeneration, replacement} {
		if err := b.preparePDB(ctx, d.Name, pdbSetupBinding(changed)); err == nil {
			t.Fatal("accepted a disruption budget for an unreviewed deployment")
		}
	}
	if err := b.preparePDB(ctx, d.Name, binding); err != nil {
		t.Fatal(err)
	}
	pdb, err := k.PolicyV1().PodDisruptionBudgets(labNamespace).Get(ctx, d.Name, metav1.GetOptions{})
	if err != nil || pdb.Spec.MinAvailable.String() != "1%" || len(pdb.OwnerReferences) != 1 ||
		pdb.OwnerReferences[0].UID != d.UID || pdb.Spec.Selector.MatchLabels["app"] != d.Name {
		t.Fatalf("budget did not match the reviewed deployment: %+v, %v", pdb, err)
	}
}

func TestOperatorClientKeepsDataAndRefusesRedirect(t *testing.T) {
	var requests int
	reason := "Literal $(shell touch canary); `touch canary`"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("operator credential missing from fixed endpoint")
		}
		switch r.URL.Path {
		case "/decision":
			var body labcompat.DecisionRequest
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Reason != reason {
				t.Error("reason was changed")
			}
			_, _ = w.Write([]byte(`{"decision":"reject"}`))
		case "/state":
			w.Header().Set("Location", "/different")
			w.WriteHeader(http.StatusTemporaryRedirect)
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := client{forward: func(context.Context, destination) (string, func(), error) { return server.URL, func() {}, nil }}
	var out any
	if err := c.exchange(context.Background(), hitlAdmin, http.MethodPost, "/decision", "test", labcompat.DecisionRequest{Reason: reason}, &out); err != nil {
		t.Fatal(err)
	}
	if err := c.exchange(context.Background(), hitlAdmin, http.MethodGet, "/state", "test", nil, &out); err == nil || requests != 2 {
		t.Fatalf("mutation retried or redirect accepted: %v after %d requests", err, requests)
	}
}

func TestConfirmationBindsExactlyOneNativeTaskAndProposal(t *testing.T) {
	now := time.Now()
	id, digest := strings.Repeat("a", 32), strings.Repeat("b", 64)
	replicas := 3
	p := labcompat.Proposal{ID: id, Digest: digest, Risk: "HITL", Status: "PENDING", Created: now, Expires: now.Add(time.Minute),
		Change: labcompat.Change{Action: scale, Namespace: labNamespace, Name: "web", Replicas: &replicas}, Before: labcompat.Snapshot{UID: "target"}}
	run := hitlRun{Task: "native-task", Session: "native-session", Mode: "prompt", Started: now, Incident: strings.Repeat("c", 32), Target: "web", TargetUID: "target"}
	ledger := labcompat.Ledger{Proposals: map[string]*labcompat.Proposal{id: &p}}
	args := `{"proposal_id":"` + id + `","digest":"` + digest + `","action":"set_deployment_replicas","namespace":"kagent-lab","name":"web","value":"3"}`
	call := func(args string) textPart {
		return textPart{Kind: "data", Data: json.RawMessage(`{"name":"adk_request_confirmation","args":{"toolConfirmation":{"confirmed":false,"payload":null},"originalFunctionCall":{"name":"execute_change","id":"one","args":` + args + `}}}`)}
	}
	var task task
	task.ID, task.Session, task.Status.State = run.Task, run.Session, "input-required"
	task.Status.Message = message{Task: run.Task, Session: run.Session, Role: "agent", Parts: []textPart{call(args)}}
	if got, _, err := confirmation(run, task, ledger, now); err != nil || got.ID != id {
		t.Fatalf("bound confirmation refused: %v", err)
	}
	for _, bad := range []string{
		strings.Replace(args, `"value":"3"`, `"value":"4"`, 1),
		strings.Replace(args, `"name":"web"`, `"name":"web","name":"web"`, 1),
		strings.Replace(args, `"value":"3"`, `"value":"3","override":true`, 1),
	} {
		task.Status.Message.Parts = []textPart{call(bad)}
		if _, _, err := confirmation(run, task, ledger, now); err == nil {
			t.Fatal("unbound confirmation accepted")
		}
	}
	task.Status.Message.Parts = []textPart{call(args)}
	grant := &labcompat.Grant{ID: strings.Repeat("c", 32), Proposal: id, Digest: digest, Mode: "one-time", Expires: p.Expires}
	ledger.Grants = map[string]*labcompat.Grant{grant.ID: grant}
	if _, _, err := confirmation(run, task, ledger, now); err != nil {
		t.Fatalf("recorded CLI approval did not preserve the native confirmation: %v", err)
	}
	if command := labcompat.ApprovalGrantCommand(ledger, &p, now); command != "" {
		t.Fatal("offered a second grant for an already authorized proposal")
	}
	for _, invalid := range []labcompat.Grant{
		{ID: grant.ID, Proposal: id, Digest: strings.Repeat("d", 64), Mode: "one-time", Expires: p.Expires},
		{ID: grant.ID, Proposal: id, Digest: digest, Mode: "one-time", Expires: now},
		{ID: grant.ID, Proposal: id, Digest: digest, Mode: "one-time", Expires: p.Expires, Revoked: true},
	} {
		ledger.Grants[grant.ID] = &invalid
		if _, _, err := confirmation(run, task, ledger, now); err == nil {
			t.Fatal("accepted native continuation with an unusable approval")
		}
	}
	delete(ledger.Grants, grant.ID)
	if _, _, err := confirmation(run, task, ledger, p.Expires); err == nil {
		t.Fatal("expired proposal accepted")
	}
}

func TestSnapshotBoundsNativeHistoryLookup(t *testing.T) {
	b := Backend{dir: t.TempDir()}
	run := hitlRun{
		Task:     "a2180189-56ac-477e-85a5-dd48ac98e178",
		Session:  "a5081e52-922f-41d9-9e16-b545e19beb6f",
		Proposal: strings.Repeat("a", 32),
	}
	if err := b.save(hitlRunFile, run); err != nil {
		t.Fatal(err)
	}
	p := &labcompat.Proposal{ID: run.Proposal, Status: "VERIFIED"}
	l := labcompat.Ledger{Proposals: map[string]*labcompat.Proposal{p.ID: p}}
	b.client.forward = func(ctx context.Context, target destination) (string, func(), error) {
		deadline, ok := ctx.Deadline()
		if target != controller || !ok || time.Until(deadline) > 2*time.Second {
			t.Fatalf("unbounded native history lookup: %v", deadline)
		}
		return "", nil, errors.New("native task unavailable")
	}
	view := b.hitlView(context.Background(), l)
	if view.TaskState != "unavailable" || view.Proposal != p || view.Pending != nil {
		t.Fatalf("unexpected snapshot after native task failure: %+v", view)
	}
}

func TestNativeTaskReplacementRequiresFinalRecordedDecision(t *testing.T) {
	id := strings.Repeat("a", 32)
	run := hitlRun{Proposal: id, Decision: "approve", Delivery: "sent"}
	p := &labcompat.Proposal{ID: id, Status: "VERIFIED"}
	l := labcompat.Ledger{Proposals: map[string]*labcompat.Proposal{id: p}}
	if !run.hasFinalDecision(l) {
		t.Fatal("verified approval did not establish a final decision")
	}
	for _, status := range []string{"PENDING", "UNKNOWN", "APPLIED_UNVERIFIED", "REJECTED"} {
		p.Status = status
		if run.hasFinalDecision(l) {
			t.Fatalf("approval in status %s accepted as final", status)
		}
	}
	run.Decision = "reject"
	if !run.hasFinalDecision(l) {
		t.Fatal("recorded rejection did not establish a final decision")
	}
	run.Delivery = "unconfirmed"
	if run.hasFinalDecision(l) {
		t.Fatal("unconfirmed delivery accepted as final")
	}
}

func TestNativeRepairProofUsesExistingLabFixture(t *testing.T) {
	file := "../../../kagent-hitl-hotl-lab/tests/fixtures/repair-ledger-verified.json"
	// The pinned builder mounts the shared fixture explicitly for this test.
	if path := os.Getenv("OK_LAB_REPAIR_FIXTURE"); path != "" {
		file = path
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var ledger labcompat.RepairLedger
	if err := json.Unmarshal(raw, &ledger); err != nil {
		t.Fatal(err)
	}
	b := Backend{dir: t.TempDir()}
	if err := b.proofRepair(ledger, "repair-once"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(b.dir, "latest-proof.json")); err != nil {
		t.Fatal(err)
	}
	for id, verifications := range ledger.Verifications {
		for i := range verifications {
			verifications[i].KeyID = "forged"
		}
		ledger.Verifications[id] = verifications
	}
	if err := b.proofRepair(ledger, "repair-once"); err == nil {
		t.Fatal("proof accepted a foreign witness key")
	}
}
