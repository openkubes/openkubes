package engine

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

var ctx = context.Background()

const (
	clusterUID = "cluster-uid-1"
	ns         = "kagent-lab"
)

// --- clock ------------------------------------------------------------------

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// --- in-memory cluster ----------------------------------------------------------

// cluster is an in-memory API server: reads return copies, writes apply RFC
// 6902 patches with test preconditions and Eviction with uid/version
// preconditions, the way the API server does.
type cluster struct {
	mu     sync.Mutex
	objs   map[string]Object
	rv     int
	writes []APICall
	// answer, when set, decides a write before it is applied: a non-nil error
	// is returned without applying; applied=false skips the change.
	answer  func(APICall) (applied bool, err error)
	onRead  func(kind, name string)
	blockPD bool // the PodDisruptionBudget refuses evictions (429)
	// lost, when set, is returned after a write was applied: the answer was lost.
	lost error
}

func newCluster() *cluster { return &cluster{objs: map[string]Object{}} }

func key(kind, namespace, name string) string { return kind + "/" + namespace + "/" + name }

func clone(o Object) Object {
	raw, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	var c Object
	if err := json.Unmarshal(raw, &c); err != nil {
		panic(err)
	}
	return c
}

func (c *cluster) put(o Object) {
	c.mu.Lock()
	defer c.mu.Unlock()
	o = clone(o)
	c.rv++
	meta := obj(o, "metadata")
	meta["resourceVersion"] = strconv.Itoa(c.rv)
	if meta["uid"] == nil {
		meta["uid"] = "uid-" + strings.ToLower(str(o, "kind")) + "-" + str(o, "metadata", "name")
	}
	if meta["generation"] == nil {
		meta["generation"] = float64(1)
	}
	c.objs[key(str(o, "kind"), str(o, "metadata", "namespace"), str(o, "metadata", "name"))] = o
}

// edit changes a stored object in place, as a controller or a human would.
func (c *cluster) edit(kind, name string, f func(Object)) {
	c.mu.Lock()
	o := clone(c.objs[key(kind, ns, name)])
	c.mu.Unlock()
	f(o)
	c.put(o)
}

func (c *cluster) remove(kind, name string) {
	c.mu.Lock()
	delete(c.objs, key(kind, ns, name))
	c.mu.Unlock()
}

func (c *cluster) Get(_ context.Context, kind, namespace, name string) (Object, error) {
	if c.onRead != nil {
		c.onRead(kind, name)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	o, ok := c.objs[key(kind, namespace, name)]
	if !ok {
		return nil, ErrNotFound
	}
	return clone(o), nil
}

func (c *cluster) List(_ context.Context, kind, namespace string, selector map[string]string) ([]Object, error) {
	if c.onRead != nil {
		c.onRead(kind, "")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []Object
	for k, o := range c.objs {
		if !strings.HasPrefix(k, kind+"/"+namespace+"/") {
			continue
		}
		labels := stringMap(o, "metadata", "labels")
		match := true
		for lk, lv := range selector {
			if labels[lk] != lv {
				match = false
			}
		}
		if match {
			out = append(out, clone(o))
		}
	}
	sort.Slice(out, func(i, j int) bool { return str(out[i], "metadata", "name") < str(out[j], "metadata", "name") })
	return out, nil
}

func (c *cluster) Do(ctx context.Context, call APICall) error {
	err := c.do(ctx, call)
	c.mu.Lock()
	lost := c.lost
	c.mu.Unlock()
	if err == nil && lost != nil {
		return lost
	}
	return err
}

func (c *cluster) do(_ context.Context, call APICall) error {
	c.mu.Lock()
	c.writes = append(c.writes, call)
	answer := c.answer
	c.mu.Unlock()
	if answer != nil {
		applied, err := answer(call)
		if err != nil || !applied {
			return err
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	k := key(call.Kind, call.Namespace, call.Name)
	o, ok := c.objs[k]
	if !ok {
		return &APIError{Code: 404, Message: "not found"}
	}
	switch call.Verb {
	case "evict":
		if str(o, "metadata", "uid") != call.UID || str(o, "metadata", "resourceVersion") != call.Version {
			return &APIError{Code: 409, Message: "precondition failed"}
		}
		if c.blockPD {
			return &APIError{Code: 429, Message: "Cannot evict pod as it would violate the pod's disruption budget."}
		}
		delete(c.objs, k)
		return nil
	case "patch":
		next := clone(o)
		var root any = next
		for _, op := range call.Patch {
			var err error
			if root, err = applyOp(root, op); err != nil {
				return &APIError{Code: 422, Message: err.Error()}
			}
		}
		next = root.(map[string]any)
		c.rv++
		obj(next, "metadata")["resourceVersion"] = strconv.Itoa(c.rv)
		if digest(obj(next, "spec")) != digest(obj(o, "spec")) {
			gen, _ := integer(next, "metadata", "generation")
			obj(next, "metadata")["generation"] = float64(gen + 1)
		}
		c.objs[k] = next
		return nil
	}
	return &APIError{Code: 405, Message: "unsupported verb"}
}

func applyOp(root any, op PatchOp) (any, error) {
	parts := strings.Split(op.Path, "/")[1:]
	for i := range parts {
		parts[i] = strings.ReplaceAll(strings.ReplaceAll(parts[i], "~1", "/"), "~0", "~")
	}
	parent := root
	for _, p := range parts[:len(parts)-1] {
		switch v := parent.(type) {
		case map[string]any:
			parent = v[p]
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i >= len(v) {
				return nil, fmt.Errorf("path %s not found", op.Path)
			}
			parent = v[i]
		default:
			return nil, fmt.Errorf("path %s not found", op.Path)
		}
	}
	last := parts[len(parts)-1]
	value := clone(map[string]any{"v": op.Value})["v"]
	switch v := parent.(type) {
	case map[string]any:
		cur, exists := v[last]
		switch op.Op {
		case "test":
			if !exists || digest(cur) != digest(value) {
				return nil, fmt.Errorf("test %s failed", op.Path)
			}
		case "replace":
			if !exists {
				return nil, fmt.Errorf("replace %s: missing", op.Path)
			}
			v[last] = value
		case "add":
			v[last] = value
		default:
			return nil, fmt.Errorf("op %s", op.Op)
		}
	case []any:
		i, err := strconv.Atoi(last)
		if err != nil || i >= len(v) {
			return nil, fmt.Errorf("path %s not found", op.Path)
		}
		switch op.Op {
		case "test":
			if digest(v[i]) != digest(value) {
				return nil, fmt.Errorf("test %s failed", op.Path)
			}
		case "replace":
			v[i] = value
		default:
			return nil, fmt.Errorf("op %s on array", op.Op)
		}
	default:
		return nil, fmt.Errorf("path %s not found", op.Path)
	}
	return root, nil
}

// --- witness ------------------------------------------------------------------

var (
	witnessKey  = ed25519.NewKeyFromSeed(make([]byte, 32))
	witnessKeys = map[string]WitnessKey{"w1": {Identity: "system:serviceaccount:kagent-execution:ok-witness", Key: witnessKey.Public().(ed25519.PublicKey)}}
)

type witness struct {
	c      *cluster
	clk    *clock
	tamper func(*Observation)
	raw    func([]byte) []byte // rewrites the payload before signing
	key    ed25519.PrivateKey
	keyID  string
}

func (w *witness) Observe(ctx context.Context, req ObservationRequest) (SignedObservation, error) {
	w.clk.Advance(time.Millisecond) // a witness read happens after the request
	o := Observation{Schema: ObservationSchema, Witness: witnessKeys["w1"].Identity, OperationID: req.OperationID, Purpose: req.Purpose,
		ClusterUID: req.ClusterUID, Target: req.Target, ObservedAt: store.Timestamp(w.clk.Now()), Objects: req.Objects}
	if t, err := w.c.Get(ctx, req.Target.Kind, req.Target.Namespace, req.Target.Name); err == nil {
		o.TargetUID = str(t, "metadata", "uid")
	}
	for _, ref := range req.Objects {
		var found []Object
		if ref.Name != "" {
			if x, err := w.c.Get(ctx, ref.Kind, ref.Namespace, ref.Name); err == nil {
				found = append(found, x)
			}
		} else {
			found, _ = w.c.List(ctx, ref.Kind, ref.Namespace, ref.Selector)
		}
		if found == nil {
			found = []Object{}
		}
		o.Observed = append(o.Observed, found)
	}
	if w.tamper != nil {
		w.tamper(&o)
	}
	key, id := witnessKey, "w1"
	if w.key != nil {
		key, id = w.key, w.keyID
	}
	signed, err := SignObservation(key, id, o)
	if err == nil && w.raw != nil {
		signed.Payload = w.raw(signed.Payload)
		signed.Signature = ed25519.Sign(key, signed.Payload)
	}
	return signed, err
}

// --- fixtures -----------------------------------------------------------------

func safePod(image string) map[string]any {
	return map[string]any{
		"automountServiceAccountToken": false,
		"containers": []any{map[string]any{
			"name": "app", "image": image,
			"securityContext": map[string]any{"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true,
				"capabilities": map[string]any{"drop": []any{"ALL"}}},
		}},
	}
}

func template(name, image string) map[string]any {
	return map[string]any{"metadata": map[string]any{"labels": map[string]any{"app": name}}, "spec": safePod(image)}
}

func deployment(name string, replicas int, image string) Object {
	return Object{
		"kind": "Deployment",
		"metadata": map[string]any{"name": name, "namespace": ns, "labels": map[string]any{"app": name},
			"annotations": map[string]any{"deployment.kubernetes.io/revision": "1"}},
		"spec": map[string]any{"replicas": float64(replicas), "selector": map[string]any{"matchLabels": map[string]any{"app": name}},
			"template": template(name, image)},
		"status": map[string]any{"observedGeneration": float64(1), "replicas": float64(replicas), "readyReplicas": float64(replicas),
			"updatedReplicas": float64(replicas)},
	}
}

func replicaSet(dep string, revision int, image string, ready int) Object {
	tpl := template(dep, image)
	obj(tpl, "metadata", "labels")["pod-template-hash"] = "h" + strconv.Itoa(revision)
	return Object{
		"kind": "ReplicaSet",
		"metadata": map[string]any{"name": dep + "-h" + strconv.Itoa(revision), "namespace": ns,
			"uid":         "uid-rs-" + dep + "-" + strconv.Itoa(revision),
			"labels":      map[string]any{"app": dep, "pod-template-hash": "h" + strconv.Itoa(revision)},
			"annotations": map[string]any{"deployment.kubernetes.io/revision": strconv.Itoa(revision)},
			"ownerReferences": []any{map[string]any{"kind": "Deployment", "name": dep, "uid": "uid-deployment-" + dep,
				"controller": true}}},
		"spec":   map[string]any{"replicas": float64(ready), "template": tpl},
		"status": map[string]any{"readyReplicas": float64(ready)},
	}
}

func pod(dep string, revision int, suffix, image string, ready bool, now time.Time) Object {
	status := "True"
	if !ready {
		status = "False"
	}
	return Object{
		"kind": "Pod",
		"metadata": map[string]any{"name": dep + "-h" + strconv.Itoa(revision) + "-" + suffix, "namespace": ns,
			"uid":    "uid-pod-" + dep + "-" + suffix,
			"labels": map[string]any{"app": dep, "pod-template-hash": "h" + strconv.Itoa(revision)},
			"ownerReferences": []any{map[string]any{"kind": "ReplicaSet", "uid": "uid-rs-" + dep + "-" + strconv.Itoa(revision),
				"controller": true}}},
		"spec": safePod(image),
		"status": map[string]any{"phase": "Running", "conditions": []any{map[string]any{"type": "Ready", "status": status,
			"lastTransitionTime": now.Add(-10 * time.Minute).Format(time.RFC3339)}}},
	}
}

func pdb(dep string, replicas int) Object {
	return Object{
		"kind":     "PodDisruptionBudget",
		"metadata": map[string]any{"name": dep, "namespace": ns, "generation": float64(1)},
		"spec":     map[string]any{"minAvailable": float64(replicas - 1), "selector": map[string]any{"matchLabels": map[string]any{"app": dep}}},
		"status": map[string]any{"observedGeneration": float64(1), "expectedPods": float64(replicas), "desiredHealthy": float64(replicas - 1),
			"currentHealthy": float64(replicas)},
	}
}

// fx is one engine test: an in-memory cluster, a SQLite ledger and two
// engines (hitl and hotl profiles) sharing them.
type fx struct {
	t      *testing.T
	clk    *clock
	c      *cluster
	w      *witness
	st     store.Store
	path   string
	policy *policy.Policy
	hitl   *Engine
	hotl   *Engine
}

func loadPolicy(t *testing.T, edit func(string) string) *policy.Policy {
	t.Helper()
	raw, err := os.ReadFile("../../spec/examples/kagent-lab.policy.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	if edit != nil {
		doc = edit(doc)
	}
	p, err := policy.Load([]byte(doc), policy.Runtime{ControlPlaneNamespaces: []string{"kagent-execution", "kagent"}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, clk: &clock{t: time.Now().UTC().Truncate(time.Microsecond)}, c: newCluster(), path: filepath.Join(t.TempDir(), "ledger.db")}
	f.w = &witness{c: f.c, clk: f.clk}
	f.policy = loadPolicy(t, nil)
	f.open(nil)
	f.must(f.st.BindCluster(ctx, "kind-ok-hitl-hotl-lab", clusterUID))
	f.must(f.hitl.ActivatePolicy(ctx, "admin"))
	for _, p := range []string{"hitl", "hotl"} {
		if ok, err := f.st.AcquireLease(ctx, p, "exec-1", 24*time.Hour); err != nil || !ok {
			t.Fatalf("lease %s: %v %v", p, ok, err)
		}
	}
	for _, e := range []*Engine{f.hitl, f.hotl} {
		if _, err := e.Start(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// open (re)opens the ledger and builds both engines; wrap may decorate the store.
func (f *fx) open(wrap func(store.Store) store.Store) {
	f.t.Helper()
	s, err := store.Open(ctx, store.Options{Path: f.path, AuditKey: ed25519.NewKeyFromSeed(make([]byte, 32)), AuditKeyID: "k1", Now: f.clk.Now})
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = s.Close() })
	f.st = s
	if wrap != nil {
		f.st = wrap(s)
	}
	f.hitl = f.engine("hitl", "system:serviceaccount:kagent-execution:ok-hitl-executor")
	f.hotl = f.engine("hotl", "system:serviceaccount:kagent-execution:ok-hotl-executor")
}

func (f *fx) engine(profile, identity string) *Engine {
	e, err := New(Config{Store: f.st, Policy: f.policy, Live: f.c, Writer: f.c, Witness: f.w, WitnessKeys: witnessKeys,
		ClusterUID: clusterUID, Executor: identity, Profile: profile, Holder: "exec-1", Now: f.clk.Now})
	if err != nil {
		f.t.Fatal(err)
	}
	return e
}

// restart closes the ledger and starts fresh engines on it.
func (f *fx) restart() []store.Operation {
	f.t.Helper()
	f.must(f.st.Close())
	f.open(nil)
	recovered, err := f.hitl.Start(ctx)
	f.must(err)
	return recovered
}

func (f *fx) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if got := Code(err); got != code {
		t.Fatalf("got %q (%v), want %s", got, err, code)
	}
}

func human(sub string) store.Principal {
	return store.Principal{ISS: "https://dex.lab", SUB: sub, AuthMethod: "oidc"}
}

func agent() store.Principal {
	return store.Principal{ISS: "ok-agent-adapter", SUB: "kagent/k8s-agent", AuthMethod: "service"}
}

// scaleable adds a Deployment the lab-scale rule accepts.
func (f *fx) scaleable(name string, replicas int) {
	f.c.put(deployment(name, replicas, "docker.io/library/nginx:1.27"))
}

// healthyRepairable adds a Deployment with PDB, ReplicaSet and Pods; failing
// names Pods (by suffix) that are not Ready and exit with the fixture code.
func (f *fx) repairable(name string, replicas int, failing ...string) {
	now := f.clk.Now()
	f.c.put(deployment(name, replicas, "docker.io/library/nginx:1.27"))
	f.c.put(replicaSet(name, 1, "docker.io/library/nginx:1.27", replicas-len(failing)))
	f.c.put(pdb(name, replicas))
	for i := range replicas {
		suffix := fmt.Sprintf("p%d", i)
		ready := true
		for _, s := range failing {
			if s == suffix {
				ready = false
			}
		}
		p := pod(name, 1, suffix, "docker.io/library/nginx:1.27", ready, now)
		if !ready {
			obj(p, "status")["containerStatuses"] = []any{map[string]any{"name": "app",
				"lastState": map[string]any{"terminated": map[string]any{"exitCode": float64(23)}}}}
		}
		f.c.put(p)
	}
	if len(failing) > 0 {
		f.c.edit("PodDisruptionBudget", name, func(o Object) {
			obj(o, "status")["currentHealthy"] = float64(replicas - len(failing))
		})
		f.c.edit("Deployment", name, func(o Object) {
			obj(o, "status")["readyReplicas"] = float64(replicas - len(failing))
		})
	}
}

// propose makes a human proposal and returns it.
func (f *fx) propose(action policy.Action, name, params string) store.Proposal {
	f.t.Helper()
	p, err := f.hitl.Propose(ctx, Request{Action: action, Namespace: ns, Name: name, Parameters: params, Origin: "agent", Proposer: agent()})
	f.must(err)
	return p
}

// approve records approval by sub and issues the authorization.
func (f *fx) approve(p store.Proposal, sub string) store.Authorization {
	f.t.Helper()
	f.must(f.hitl.Decide(ctx, store.Decision{ID: store.NewID(), SubjectType: "proposal", SubjectID: p.ID, SubjectDigest: p.Digest,
		ReviewDigest: p.ReviewDigest, Verdict: "approve", Actor: human(sub)}))
	a, err := f.hitl.Authorize(ctx, p.ID)
	f.must(err)
	return a
}

// mandate requests, approves and activates a mandate.
func (f *fx) mandate(action policy.Action, name string, uses, interval int) store.Mandate {
	f.t.Helper()
	m, err := f.hotl.RequestMandate(ctx, MandateRequest{Action: action, Namespace: ns, Name: name, TTLSeconds: 3600, MaxUses: uses,
		MinIntervalSeconds: interval, RequestedBy: human("alice")})
	f.must(err)
	f.must(f.hotl.Decide(ctx, store.Decision{ID: store.NewID(), SubjectType: "mandate", SubjectID: m.ID, SubjectDigest: m.Digest,
		Verdict: "approve", Actor: human("bob")}))
	m, err = f.hotl.ActivateMandate(ctx, m.ID)
	f.must(err)
	return m
}

func (f *fx) writes() []APICall {
	f.c.mu.Lock()
	defer f.c.mu.Unlock()
	return append([]APICall(nil), f.c.writes...)
}

func (f *fx) events(kind string) int {
	f.t.Helper()
	var buf strings.Builder
	f.must(f.st.ExportAudit(ctx, &buf, 1, 1<<40))
	return strings.Count(buf.String(), `"kind":"`+kind+`"`)
}

func ed25519Key(b byte) ed25519.PrivateKey {
	seed := make([]byte, 32)
	for i := range seed {
		seed[i] = b
	}
	return ed25519.NewKeyFromSeed(seed)
}

func replaceOnce(t *testing.T, s, old, new string) string {
	t.Helper()
	if strings.Count(s, old) != 1 {
		t.Fatalf("%q occurs %d times", old, strings.Count(s, old))
	}
	return strings.Replace(s, old, new, 1)
}
