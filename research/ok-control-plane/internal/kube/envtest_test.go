//go:build envtest

// These tests run against a real kube-apiserver and etcd (envtest, RBAC on),
// with three client-certificate users: ok-reader, ok-writer and ok-witness.
// There are no controllers and no kubelet: the tests set object status
// themselves where a controller would. Run with `make envtest`.
package kube

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

const labNS = "kagent-lab"

var (
	adminCS  kubernetes.Interface
	adminDyn dynamic.Interface
	user     = map[string]*rest.Config{}
)

func TestMain(m *testing.M) {
	te := &envtest.Environment{}
	// The builder runs with --network none: no default route to derive it from.
	te.ControlPlane.GetAPIServer().Configure().Set("advertise-address", "127.0.0.1")
	cfg, err := te.Start()
	if err != nil {
		fmt.Fprintln(os.Stderr, "envtest:", err)
		os.Exit(1)
	}
	code := func() int {
		if err := setup(te, cfg); err != nil {
			fmt.Fprintln(os.Stderr, "envtest setup:", err)
			return 1
		}
		return m.Run()
	}()
	if err := te.Stop(); err != nil {
		fmt.Fprintln(os.Stderr, "envtest stop:", err)
	}
	os.Exit(code)
}

func rule(verbs []string, group string, resources ...string) rbacv1.PolicyRule {
	return rbacv1.PolicyRule{Verbs: verbs, APIGroups: []string{group}, Resources: resources}
}

// setup creates the lab namespace, the three users and least-privilege RBAC.
func setup(te *envtest.Environment, cfg *rest.Config) error {
	ctx := context.Background()
	var err error
	if adminCS, err = kubernetes.NewForConfig(cfg); err != nil {
		return err
	}
	if adminDyn, err = dynamic.NewForConfig(cfg); err != nil {
		return err
	}
	for _, name := range []string{"ok-reader", "ok-writer", "ok-witness"} {
		u, err := te.AddUser(envtest.User{Name: name}, cfg)
		if err != nil {
			return err
		}
		user[name] = u.Config()
	}
	if _, err := adminCS.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: labNS}}, metav1.CreateOptions{}); err != nil {
		return err
	}
	read := []string{"get", "list"}
	roles := []*rbacv1.Role{
		{ObjectMeta: metav1.ObjectMeta{Name: "ok-read", Namespace: labNS}, Rules: []rbacv1.PolicyRule{
			rule(read, "apps", "deployments", "replicasets"), rule(read, "", "pods", "services"),
			rule(read, "policy", "poddisruptionbudgets"), rule(read, "autoscaling", "horizontalpodautoscalers"),
			rule(read, "networking.k8s.io", "ingresses")}},
		{ObjectMeta: metav1.ObjectMeta{Name: "ok-write", Namespace: labNS}, Rules: []rbacv1.PolicyRule{
			rule([]string{"patch"}, "apps", "deployments"), rule([]string{"patch"}, "networking.k8s.io", "ingresses"),
			rule([]string{"create"}, "", "pods/eviction")}},
	}
	for _, r := range roles {
		if _, err := adminCS.RbacV1().Roles(labNS).Create(ctx, r, metav1.CreateOptions{}); err != nil {
			return err
		}
	}
	for name, role := range map[string]string{"ok-reader": "ok-read", "ok-witness": "ok-read", "ok-writer": "ok-write"} {
		if err := bind(ctx, name+"-"+role, name, role); err != nil {
			return err
		}
	}
	cluster := &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "ok-cluster-identity"}, Rules: []rbacv1.PolicyRule{
		{Verbs: []string{"get"}, APIGroups: []string{""}, Resources: []string{"namespaces"}, ResourceNames: []string{"kube-system"}}}}
	if _, err := adminCS.RbacV1().ClusterRoles().Create(ctx, cluster, metav1.CreateOptions{}); err != nil {
		return err
	}
	for _, name := range []string{"ok-reader", "ok-witness"} {
		crb := &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: name + "-cluster-identity"},
			Subjects: []rbacv1.Subject{{Kind: "User", Name: name, APIGroup: "rbac.authorization.k8s.io"}},
			RoleRef:  rbacv1.RoleRef{Kind: "ClusterRole", Name: "ok-cluster-identity", APIGroup: "rbac.authorization.k8s.io"}}
		if _, err := adminCS.RbacV1().ClusterRoleBindings().Create(ctx, crb, metav1.CreateOptions{}); err != nil {
			return err
		}
	}
	// The RBAC authorizer reads from an informer: wait until the grants are live.
	return eventually(10*time.Second, func() error {
		for name, p := range map[string]Permission{"ok-reader": {"list", "", "pods", ""}, "ok-witness": {"list", "", "pods", ""},
			"ok-writer": {"create", "", "pods", "eviction"}} {
			if ok, err := Allowed(ctx, clientset(name), labNS, p); err != nil || !ok {
				return fmt.Errorf("%s cannot %s yet (%v)", name, p, err)
			}
		}
		_, err := ClusterUID(ctx, clientset("ok-witness"))
		return err
	})
}

func bind(ctx context.Context, binding, userName, role string) error {
	rb := &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Name: binding, Namespace: labNS},
		Subjects: []rbacv1.Subject{{Kind: "User", Name: userName, APIGroup: "rbac.authorization.k8s.io"}},
		RoleRef:  rbacv1.RoleRef{Kind: "Role", Name: role, APIGroup: "rbac.authorization.k8s.io"}}
	_, err := adminCS.RbacV1().RoleBindings(labNS).Create(ctx, rb, metav1.CreateOptions{})
	return err
}

func eventually(limit time.Duration, f func() error) error {
	deadline := time.Now().Add(limit)
	for {
		err := f()
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func clientset(name string) kubernetes.Interface {
	cs, err := kubernetes.NewForConfig(user[name])
	if err != nil {
		panic(err)
	}
	return cs
}

func liveIdentities() Identities {
	return Identities{Reader: clientset("ok-reader"), Writer: clientset("ok-writer"), Witness: clientset("ok-witness")}
}

// --- fixtures ------------------------------------------------------------------

func safePodSpec(image string) map[string]any {
	return map[string]any{
		"automountServiceAccountToken": false,
		"containers": []any{map[string]any{"name": "app", "image": image,
			"securityContext": map[string]any{"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true,
				"capabilities": map[string]any{"drop": []any{"ALL"}}}}},
	}
}

// put creates o as admin and then sets its status, as a controller would.
func put(t *testing.T, kind string, o map[string]any) *unstructured.Unstructured {
	t.Helper()
	gvr := Kinds[kind]
	o["apiVersion"] = strings.TrimPrefix(gvr.Group+"/"+gvr.Version, "/")
	o["kind"] = kind
	status, _ := o["status"].(map[string]any)
	delete(o, "status")
	res := adminDyn.Resource(gvr).Namespace(labNS)
	created, err := res.Create(context.Background(), &unstructured.Unstructured{Object: o}, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("create %s: %v", kind, err)
	}
	if status == nil {
		return created
	}
	if kind == "Deployment" || kind == "PodDisruptionBudget" {
		status["observedGeneration"] = created.GetGeneration()
	}
	created.Object["status"] = status
	updated, err := res.UpdateStatus(context.Background(), created, metav1.UpdateOptions{})
	if err != nil {
		t.Fatalf("status %s: %v", kind, err)
	}
	return updated
}

func liveObject(t *testing.T, kind, name string) (*unstructured.Unstructured, error) {
	t.Helper()
	return adminDyn.Resource(Kinds[kind]).Namespace(labNS).Get(context.Background(), name, metav1.GetOptions{})
}

func adminPatch(t *testing.T, kind, name, patch string) {
	t.Helper()
	if _, err := adminDyn.Resource(Kinds[kind]).Namespace(labNS).Patch(context.Background(), name, types.MergePatchType,
		[]byte(patch), metav1.PatchOptions{}); err != nil {
		t.Fatalf("admin patch %s/%s: %v", kind, name, err)
	}
}

func deployment(t *testing.T, name string, replicas, ready int) *unstructured.Unstructured {
	labels := map[string]any{"app": name}
	return put(t, "Deployment", map[string]any{
		"metadata": map[string]any{"name": name, "labels": labels},
		"spec": map[string]any{"replicas": int64(replicas), "selector": map[string]any{"matchLabels": labels},
			"template": map[string]any{"metadata": map[string]any{"labels": labels}, "spec": safePodSpec("docker.io/library/nginx:1.27")}},
		"status": map[string]any{"replicas": int64(replicas), "updatedReplicas": int64(replicas), "readyReplicas": int64(ready),
			"availableReplicas": int64(ready)},
	})
}

func owner(o *unstructured.Unstructured) []any {
	return []any{map[string]any{"apiVersion": o.GetAPIVersion(), "kind": o.GetKind(), "name": o.GetName(),
		"uid": string(o.GetUID()), "controller": true}}
}

func readyCondition(ready bool) []any {
	status := "True"
	if !ready {
		status = "False"
	}
	return []any{map[string]any{"type": "Ready", "status": status,
		"lastTransitionTime": time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339)}}
}

func pod(t *testing.T, rs *unstructured.Unstructured, dep, suffix string, ready bool) *unstructured.Unstructured {
	status := map[string]any{"phase": "Running", "conditions": readyCondition(ready)}
	if !ready {
		status["containerStatuses"] = []any{map[string]any{"name": "app", "image": "docker.io/library/nginx:1.27", "imageID": "",
			"ready": false, "restartCount": int64(4),
			"state":     map[string]any{"waiting": map[string]any{"reason": "CrashLoopBackOff"}},
			"lastState": map[string]any{"terminated": map[string]any{"exitCode": int64(23), "reason": "Error"}}}}
	}
	return put(t, "Pod", map[string]any{
		"metadata": map[string]any{"name": dep + "-h1-" + suffix, "labels": map[string]any{"app": dep, "pod-template-hash": "h1"},
			"ownerReferences": owner(rs)},
		"spec":   safePodSpec("docker.io/library/nginx:1.27"),
		"status": status,
	})
}

// repairable is a Deployment with one failing Pod (exit code 23), its
// ReplicaSet and a PodDisruptionBudget whose status a controller would set.
func repairable(t *testing.T, name string) {
	d := deployment(t, name, 3, 2)
	labels := map[string]any{"app": name, "pod-template-hash": "h1"}
	rs := put(t, "ReplicaSet", map[string]any{
		"metadata": map[string]any{"name": name + "-h1", "labels": labels, "ownerReferences": owner(d),
			"annotations": map[string]any{"deployment.kubernetes.io/revision": "1"}},
		"spec": map[string]any{"replicas": int64(3), "selector": map[string]any{"matchLabels": labels},
			"template": map[string]any{"metadata": map[string]any{"labels": labels}, "spec": safePodSpec("docker.io/library/nginx:1.27")}},
		"status": map[string]any{"replicas": int64(3), "readyReplicas": int64(2)},
	})
	pod(t, rs, name, "p0", true)
	pod(t, rs, name, "p1", false)
	pod(t, rs, name, "p2", true)
	put(t, "PodDisruptionBudget", map[string]any{
		"metadata": map[string]any{"name": name},
		"spec":     map[string]any{"minAvailable": int64(2), "selector": map[string]any{"matchLabels": map[string]any{"app": name}}},
		"status": map[string]any{"expectedPods": int64(3), "desiredHealthy": int64(2), "currentHealthy": int64(2),
			"disruptionsAllowed": int64(0)},
	})
}

// --- engine rig ----------------------------------------------------------------

// countingWriter counts submissions and can act just before sending one.
type countingWriter struct {
	engine.Writer
	n      atomic.Int32
	before func()
}

func (w *countingWriter) Do(ctx context.Context, call engine.APICall) error {
	w.n.Add(1)
	if w.before != nil {
		w.before()
	}
	return w.Writer.Do(ctx, call)
}

type rig struct {
	t          *testing.T
	st         store.Store
	hitl, hotl *engine.Engine
	writer     *countingWriter
}

func newRig(t *testing.T, writerUser string) *rig {
	t.Helper()
	ctx := context.Background()
	raw, err := os.ReadFile("../../spec/examples/kagent-lab.policy.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := policy.Load(raw, policy.Runtime{ControlPlaneNamespaces: []string{"kagent-execution", "kagent"}})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := NewReader(user["ok-reader"])
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWriter(user[writerUser])
	if err != nil {
		t.Fatal(err)
	}
	witness, err := NewWitness(ctx, user["ok-witness"], WitnessConfig{Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{3}, 32)), KeyID: "w1"})
	if err != nil {
		t.Fatal(err)
	}
	keyID, key := witness.Key()
	st, err := store.Open(ctx, store.Options{Path: filepath.Join(t.TempDir(), "ledger.db"),
		AuditKey: ed25519.NewKeyFromSeed(make([]byte, 32)), AuditKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	r := &rig{t: t, st: st, writer: &countingWriter{Writer: w}}
	if err := st.BindCluster(ctx, "envtest", witness.ClusterUID()); err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"hitl", "hotl"} {
		e, err := engine.New(engine.Config{Store: st, Policy: p, Live: reader, Writer: r.writer, Witness: witness,
			WitnessKeys: map[string]engine.WitnessKey{keyID: key}, ClusterUID: witness.ClusterUID(), Executor: writerUser,
			Profile: profile, Holder: "exec-1", SubmitTimeout: 10 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		if profile == "hitl" {
			r.hitl = e
			if err := e.ActivatePolicy(ctx, "admin"); err != nil {
				t.Fatal(err)
			}
		} else {
			r.hotl = e
		}
		if ok, err := st.AcquireLease(ctx, profile, "exec-1", time.Hour); err != nil || !ok {
			t.Fatalf("lease %s: %v %v", profile, ok, err)
		}
		if _, err := e.Start(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func (r *rig) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

func principal(sub string) store.Principal {
	return store.Principal{ISS: "https://dex.lab", SUB: sub, AuthMethod: "oidc"}
}

// approved proposes a scale and returns the proposal and its authorization.
func (r *rig) approved(name string, replicas int) (store.Proposal, store.Authorization) {
	r.t.Helper()
	ctx := context.Background()
	p, err := r.hitl.Propose(ctx, engine.Request{Action: policy.ScaleDeployment, Namespace: labNS, Name: name,
		Parameters: fmt.Sprintf(`{"replicas":%d}`, replicas), Origin: "agent",
		Proposer: store.Principal{ISS: "ok-agent-adapter", SUB: "kagent/k8s-agent", AuthMethod: "service"}})
	r.must(err)
	r.must(r.hitl.Decide(ctx, store.Decision{ID: store.NewID(), SubjectType: "proposal", SubjectID: p.ID, SubjectDigest: p.Digest,
		ReviewDigest: p.ReviewDigest, Verdict: "approve", Actor: principal("alice")}))
	a, err := r.hitl.Authorize(ctx, p.ID)
	r.must(err)
	return p, a
}

func replicas(t *testing.T, name string) int64 {
	t.Helper()
	d, err := liveObject(t, "Deployment", name)
	if err != nil {
		t.Fatal(err)
	}
	n, _, _ := unstructured.NestedInt64(d.Object, "spec", "replicas")
	return n
}

// --- tests ---------------------------------------------------------------------

func TestEnvSeparationOfLiveIdentities(t *testing.T) {
	ctx := context.Background()
	n, err := CheckSeparation(ctx, liveIdentities(), []string{labNS})
	if err != nil || n != (Names{Reader: "ok-reader", Writer: "ok-writer", Witness: "ok-witness"}) {
		t.Fatalf("least-privilege identities refused: %+v %v", n, err)
	}
	ids := liveIdentities()
	ids.Witness = ids.Writer
	if _, err := CheckSeparation(ctx, ids, []string{labNS}); err == nil || !strings.Contains(err.Error(), "not distinct") {
		t.Fatalf("writer as witness accepted: %v", err)
	}
	// Grant the witness the write role: the check must see it.
	if err := bind(ctx, "ok-witness-ok-write", "ok-witness", "ok-write"); err != nil {
		t.Fatal(err)
	}
	err = eventually(10*time.Second, func() error {
		_, err := CheckSeparation(ctx, liveIdentities(), []string{labNS})
		if err == nil || !strings.Contains(err.Error(), `witness "ok-witness" may patch deployments.apps in kagent-lab`) {
			return fmt.Errorf("witness write not detected: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := adminCS.RbacV1().RoleBindings(labNS).Delete(ctx, "ok-witness-ok-write", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := eventually(10*time.Second, func() error { _, err := CheckSeparation(ctx, liveIdentities(), []string{labNS}); return err }); err != nil {
		t.Fatalf("separation did not recover: %v", err)
	}
}

func TestEnvReaderAndWitnessCannotWrite(t *testing.T) {
	deployment(t, "readonly", 2, 2)
	d, err := NewReaderFor(dynamic.NewForConfigOrDie(user["ok-reader"])).Get(context.Background(), "Deployment", labNS, "readonly")
	if err != nil {
		t.Fatal(err)
	}
	uid, version := d["metadata"].(map[string]any)["uid"], d["metadata"].(map[string]any)["resourceVersion"]
	call := engine.APICall{Verb: "patch", Kind: "Deployment", Namespace: labNS, Name: "readonly", Patch: []engine.PatchOp{
		{Op: "test", Path: "/metadata/uid", Value: uid}, {Op: "test", Path: "/metadata/resourceVersion", Value: version},
		{Op: "replace", Path: "/spec/replicas", Value: 5}}}
	for _, name := range []string{"ok-reader", "ok-witness"} {
		w, err := NewWriter(user[name])
		if err != nil {
			t.Fatal(err)
		}
		err = w.Do(context.Background(), call)
		var api *engine.APIError
		if !errors.As(err, &api) || api.Code != 403 || engine.Classify(err) != store.StatusRefused {
			t.Fatalf("%s write: %v", name, err)
		}
	}
	if replicas(t, "readonly") != 2 {
		t.Fatal("a read identity changed the Deployment")
	}
	if _, err := NewReader(user["ok-reader"]); err != nil {
		t.Fatal(err)
	}
	if _, err := clientset("ok-reader").CoreV1().Secrets(labNS).List(context.Background(), metav1.ListOptions{}); !apierrors.IsForbidden(err) {
		t.Fatalf("reader listed secrets: %v", err)
	}
}

func TestEnvServerEnforcesPreconditions(t *testing.T) {
	ctx := context.Background()
	d := deployment(t, "guarded", 2, 2)
	w, err := NewWriter(user["ok-writer"])
	if err != nil {
		t.Fatal(err)
	}
	patch := func(uid, version string) engine.APICall {
		return engine.APICall{Verb: "patch", Kind: "Deployment", Namespace: labNS, Name: "guarded", Patch: []engine.PatchOp{
			{Op: "test", Path: "/metadata/uid", Value: uid}, {Op: "test", Path: "/metadata/resourceVersion", Value: version},
			{Op: "replace", Path: "/spec/replicas", Value: 3}}}
	}
	for name, call := range map[string]engine.APICall{
		"stale resourceVersion": patch(string(d.GetUID()), "1"),
		"recreated object":      patch("00000000-0000-0000-0000-000000000000", d.GetResourceVersion()),
	} {
		err := w.Do(ctx, call)
		var api *engine.APIError
		if !errors.As(err, &api) || api.Code != 422 || engine.Classify(err) != store.StatusRefused {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if replicas(t, "guarded") != 2 {
		t.Fatal("a failed precondition changed the Deployment")
	}
	if err := w.Do(ctx, patch(string(d.GetUID()), d.GetResourceVersion())); err != nil || replicas(t, "guarded") != 3 {
		t.Fatalf("guarded patch: %v", err)
	}

	repairable(t, "evictee")
	evict := func(pod, uid, version string) error {
		return w.Do(ctx, engine.APICall{Verb: "evict", Kind: "Pod", Namespace: labNS, Name: pod, UID: uid, Version: version})
	}
	refused := func(name string, err error, code int) {
		t.Helper()
		var api *engine.APIError
		if !errors.As(err, &api) || api.Code != code || engine.Classify(err) != store.StatusRefused {
			t.Fatalf("eviction with %s: %v, want HTTP %d", name, err, code)
		}
	}
	refused("a foreign namespace", w.Do(ctx, engine.APICall{Verb: "evict", Kind: "Pod", Namespace: "default", Name: "x", UID: "u", Version: "1"}), 403)
	p0, err := liveObject(t, "Pod", "evictee-h1-p0") // Ready
	if err != nil {
		t.Fatal(err)
	}
	p1, err := liveObject(t, "Pod", "evictee-h1-p1") // not Ready, exit code 23
	if err != nil {
		t.Fatal(err)
	}
	refused("a wrong uid", evict("evictee-h1-p1", "00000000-0000-0000-0000-000000000000", p1.GetResourceVersion()), 409)
	refused("an exhausted budget", evict("evictee-h1-p0", string(p0.GetUID()), p0.GetResourceVersion()), 429)
	// With budget to spare, a Ready Pod's stale resourceVersion is refused.
	pdb, err := liveObject(t, "PodDisruptionBudget", "evictee")
	if err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedField(pdb.Object, int64(1), "status", "disruptionsAllowed"); err != nil {
		t.Fatal(err)
	}
	if _, err := adminDyn.Resource(Kinds["PodDisruptionBudget"]).Namespace(labNS).UpdateStatus(ctx, pdb, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	refused("a stale resourceVersion on a Ready pod", evict("evictee-h1-p0", string(p0.GetUID()), "1"), 409)
	for _, name := range []string{"evictee-h1-p0", "evictee-h1-p1"} {
		if _, err := liveObject(t, "Pod", name); err != nil {
			t.Fatalf("a refused eviction removed %s: %v", name, err)
		}
	}
	// Documented server behaviour (kube-apiserver eviction.go): for a Pod that
	// is not Ready under a healthy budget, the server replaces the caller's
	// resourceVersion precondition with the version it read itself. The UID
	// precondition, the not-Ready check and the budget check still hold; the
	// resourceVersion pin does not. If this ever changes, revisit spec §10.
	if err := evict("evictee-h1-p1", string(p1.GetUID()), "1"); err != nil {
		t.Fatalf("server behaviour changed: stale resourceVersion on a not-Ready pod now %v", err)
	}
	if _, err := liveObject(t, "Pod", "evictee-h1-p1"); !apierrors.IsNotFound(err) {
		t.Fatalf("not-Ready pod not evicted: %v", err)
	}
}

func TestEnvEngineScaleExecutesOnceAndVerifies(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "ok-writer")
	d := deployment(t, "web", 2, 2)
	p, a := r.approved("web", 3)
	if p.Target.UID != string(d.GetUID()) {
		t.Fatalf("proposal target %+v", p.Target)
	}
	op, err := r.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	r.must(err)
	if op.Status != store.StatusAppliedUnverified || r.writer.n.Load() != 1 {
		t.Fatalf("operation %+v after %d writes", op, r.writer.n.Load())
	}
	live, err := liveObject(t, "Deployment", "web")
	r.must(err)
	if live.GetAnnotations()[engine.TransitionAnnotation] != "ok-tx-"+p.ID || replicas(t, "web") != 3 {
		t.Fatalf("live deployment %v", live.Object["metadata"])
	}
	st, err := r.hitl.Verify(ctx, op.ID)
	if err != nil || st != store.StatusVerified {
		t.Fatalf("verify: %s %v", st, err)
	}
	if _, err := r.hitl.ExecuteAuthorized(ctx, p.ID, a.ID); engine.Code(err) == "" || r.writer.n.Load() != 1 {
		t.Fatalf("replay: %v after %d writes", err, r.writer.n.Load())
	}
}

func TestEnvEngineRefusesLiveChangesBeforeTheClaim(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "ok-writer")
	deployment(t, "shop", 2, 2)
	p, a := r.approved("shop", 4)
	adminPatch(t, "Deployment", "shop", `{"metadata":{"labels":{"touched":"yes"}}}`)
	if _, err := r.hitl.ExecuteAuthorized(ctx, p.ID, a.ID); engine.Code(err) != engine.CodeStateChanged {
		t.Fatalf("changed target: %v", err)
	}
	got, err := r.st.Authorization(ctx, a.ID)
	r.must(err)
	if got.Status == "CONSUMED" || r.writer.n.Load() != 0 || replicas(t, "shop") != 2 {
		t.Fatalf("refused revalidation consumed or wrote: %+v, %d writes", got, r.writer.n.Load())
	}

	// Deleted and recreated under the same name: a different object.
	deployment(t, "basket", 2, 2)
	p, a = r.approved("basket", 3)
	if err := adminCS.AppsV1().Deployments(labNS).Delete(ctx, "basket", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	r.must(eventually(10*time.Second, func() error {
		if _, err := liveObject(t, "Deployment", "basket"); !apierrors.IsNotFound(err) {
			return fmt.Errorf("still present: %v", err)
		}
		return nil
	}))
	deployment(t, "basket", 2, 2)
	if _, err := r.hitl.ExecuteAuthorized(ctx, p.ID, a.ID); engine.Code(err) != engine.CodeStateChanged || r.writer.n.Load() != 0 {
		t.Fatalf("recreated target: %v", err)
	}
}

func TestEnvServerRefusesAChangeInsideTheRaceWindow(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "ok-writer")
	deployment(t, "cart", 2, 2)
	p, a := r.approved("cart", 3)
	// After revalidation and the claim, just before the request leaves.
	r.writer.before = func() { adminPatch(t, "Deployment", "cart", `{"metadata":{"labels":{"raced":"yes"}}}`) }
	op, err := r.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	r.must(err)
	if op.Status != store.StatusRefused || r.writer.n.Load() != 1 || replicas(t, "cart") != 2 {
		t.Fatalf("race: %+v, %d writes, %d replicas", op, r.writer.n.Load(), replicas(t, "cart"))
	}
	if blocks, _ := r.st.OpenBlocks(ctx); len(blocks) != 0 {
		t.Fatalf("an answered refusal left the target blocked: %+v", blocks)
	}
}

func TestEnvWrongWriteIdentityIsRefused(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "ok-reader") // the engine is misconfigured with the read identity
	deployment(t, "misconfigured", 2, 2)
	p, a := r.approved("misconfigured", 3)
	op, err := r.hitl.ExecuteAuthorized(ctx, p.ID, a.ID)
	r.must(err)
	if op.Status != store.StatusRefused || replicas(t, "misconfigured") != 2 {
		t.Fatalf("operation %+v", op)
	}
}

func TestEnvMandateEvictsAndVerifies(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "ok-writer")
	repairable(t, "repair")
	m, err := r.hotl.RequestMandate(ctx, engine.MandateRequest{Action: policy.EvictUnhealthyPod, Namespace: labNS, Name: "repair",
		TTLSeconds: 3600, MaxUses: 3, MinIntervalSeconds: 60, RequestedBy: principal("alice")})
	r.must(err)
	r.must(r.hotl.Decide(ctx, store.Decision{ID: store.NewID(), SubjectType: "mandate", SubjectID: m.ID, SubjectDigest: m.Digest,
		Verdict: "approve", Actor: principal("bob")}))
	_, err = r.hotl.ActivateMandate(ctx, m.ID)
	r.must(err)
	outcomes, err := r.hotl.RunDetectors(ctx)
	r.must(err)
	if len(outcomes) != 1 || outcomes[0].Operation == nil || outcomes[0].Operation.Status != store.StatusAppliedUnverified {
		t.Fatalf("detector outcomes %+v", outcomes)
	}
	if _, err := liveObject(t, "Pod", "repair-h1-p1"); !apierrors.IsNotFound(err) {
		t.Fatalf("failing pod not evicted: %v", err)
	}
	op := outcomes[0].Operation
	if st, err := r.hotl.Verify(ctx, op.ID); err != nil || st != store.StatusAppliedUnverified {
		t.Fatalf("verified with a missing replica: %s %v", st, err)
	}
	// The ReplicaSet controller would now create a replacement.
	rs, err := liveObject(t, "ReplicaSet", "repair-h1")
	r.must(err)
	pod(t, rs, "repair", "p3", true)
	if st, err := r.hotl.Verify(ctx, op.ID); err != nil || st != store.StatusVerified {
		t.Fatalf("verify: %s %v", st, err)
	}
}

func TestEnvDisruptionBudgetRefusalIsAnswered(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "ok-writer")
	repairable(t, "budget")
	m, err := r.hotl.RequestMandate(ctx, engine.MandateRequest{Action: policy.EvictUnhealthyPod, Namespace: labNS, Name: "budget",
		TTLSeconds: 3600, MaxUses: 3, MinIntervalSeconds: 60, RequestedBy: principal("alice")})
	r.must(err)
	r.must(r.hotl.Decide(ctx, store.Decision{ID: store.NewID(), SubjectType: "mandate", SubjectID: m.ID, SubjectDigest: m.Digest,
		Verdict: "approve", Actor: principal("bob")}))
	_, err = r.hotl.ActivateMandate(ctx, m.ID)
	r.must(err)
	// After revalidation: a healthy pod is lost, the budget no longer allows it.
	r.writer.before = func() {
		pdb, err := liveObject(t, "PodDisruptionBudget", "budget")
		r.must(err)
		r.must(unstructured.SetNestedField(pdb.Object, int64(1), "status", "currentHealthy"))
		_, err = adminDyn.Resource(Kinds["PodDisruptionBudget"]).Namespace(labNS).UpdateStatus(ctx, pdb, metav1.UpdateOptions{})
		r.must(err)
	}
	outcomes, err := r.hotl.RunDetectors(ctx)
	r.must(err)
	if len(outcomes) != 1 || outcomes[0].Operation == nil || outcomes[0].Operation.Status != store.StatusRefused {
		t.Fatalf("detector outcomes %+v", outcomes)
	}
	if !strings.Contains(outcomes[0].Operation.APIResult, "429") {
		t.Fatalf("not refused by the disruption budget: %q", outcomes[0].Operation.APIResult)
	}
	if _, err := liveObject(t, "Pod", "budget-h1-p1"); err != nil {
		t.Fatalf("refused eviction removed the pod: %v", err)
	}
	got, err := r.st.Mandate(ctx, m.ID)
	r.must(err)
	if got.Uses != 1 || got.Status != "ACTIVE" {
		t.Fatalf("mandate %+v", got)
	}
}
