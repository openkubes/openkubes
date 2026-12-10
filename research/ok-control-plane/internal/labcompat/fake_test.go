package labcompat

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/store"
)

// cluster is a small in-memory API server: copies on read, RFC 6902 test,
// replace and add on write, resourceVersion and generation bumps.
type cluster struct {
	mu     sync.Mutex
	objs   map[string]engine.Object
	rv     int
	writes int
	fail   error // returned by the next write without applying it
	lost   error // returned after the next write was applied
}

func newCluster() *cluster { return &cluster{objs: map[string]engine.Object{}} }

func key(kind, ns, name string) string { return kind + "/" + ns + "/" + name }

func clone(o any) engine.Object {
	raw, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	var c engine.Object
	if err := json.Unmarshal(raw, &c); err != nil {
		panic(err)
	}
	return c
}

func meta(o engine.Object) map[string]any { return o["metadata"].(map[string]any) }

func (c *cluster) put(o engine.Object) {
	c.mu.Lock()
	defer c.mu.Unlock()
	o = clone(o)
	m := meta(o)
	c.rv++
	m["resourceVersion"] = strconv.Itoa(c.rv)
	if m["uid"] == nil {
		m["uid"] = fmt.Sprintf("uid-%s-%d", m["name"], c.rv)
	}
	if m["generation"] == nil {
		m["generation"] = float64(1)
	}
	c.objs[key(o["kind"].(string), m["namespace"].(string), m["name"].(string))] = o
}

func (c *cluster) edit(kind, name string, f func(engine.Object)) {
	c.mu.Lock()
	o := clone(c.objs[key(kind, labNamespace, name)])
	c.mu.Unlock()
	f(o)
	c.put(o)
}

func (c *cluster) Get(_ context.Context, kind, ns, name string) (engine.Object, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	o, ok := c.objs[key(kind, ns, name)]
	if !ok {
		return nil, engine.ErrNotFound
	}
	return clone(o), nil
}

func (c *cluster) List(_ context.Context, kind, ns string, selector map[string]string) ([]engine.Object, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []engine.Object{}
	for k, o := range c.objs {
		if !strings.HasPrefix(k, kind+"/"+ns+"/") {
			continue
		}
		labels, _ := meta(o)["labels"].(map[string]any)
		match := true
		for lk, lv := range selector {
			match = match && labels[lk] == lv
		}
		if match {
			out = append(out, clone(o))
		}
	}
	return out, nil
}

func (c *cluster) Do(_ context.Context, call engine.APICall) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writes++
	if c.fail != nil {
		err := c.fail
		c.fail = nil
		return err
	}
	k := key(call.Kind, call.Namespace, call.Name)
	o, ok := c.objs[k]
	if ok && call.Verb == "evict" {
		if meta(o)["uid"] != call.UID || meta(o)["resourceVersion"] != call.Version {
			return &engine.APIError{Code: 409, Message: "precondition failed"}
		}
		delete(c.objs, k)
		return nil
	}
	if !ok || call.Verb != "patch" {
		return &engine.APIError{Code: 404, Message: "not found"}
	}
	next := clone(o)
	for _, op := range call.Patch {
		if err := apply(next, op); err != nil {
			return &engine.APIError{Code: 422, Message: err.Error()}
		}
	}
	c.rv++
	meta(next)["resourceVersion"] = strconv.Itoa(c.rv)
	if spec, _ := json.Marshal(next["spec"]); string(spec) != func() string { s, _ := json.Marshal(o["spec"]); return string(s) }() {
		meta(next)["generation"] = meta(next)["generation"].(float64) + 1
	}
	c.objs[k] = next
	if c.lost != nil {
		err := c.lost
		c.lost = nil
		return err
	}
	return nil
}

func apply(root engine.Object, op engine.PatchOp) error {
	parts := strings.Split(op.Path, "/")[1:]
	for i := range parts {
		parts[i] = strings.ReplaceAll(strings.ReplaceAll(parts[i], "~1", "/"), "~0", "~")
	}
	var parent any = map[string]any(root)
	for _, p := range parts[:len(parts)-1] {
		switch v := parent.(type) {
		case map[string]any:
			if v[p] == nil && op.Op == "add" {
				v[p] = map[string]any{}
			}
			parent = v[p]
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i >= len(v) {
				return fmt.Errorf("path %s not found", op.Path)
			}
			parent = v[i]
		default:
			return fmt.Errorf("path %s not found", op.Path)
		}
	}
	last := parts[len(parts)-1]
	value := clone(map[string]any{"v": op.Value})["v"]
	m, ok := parent.(map[string]any)
	if !ok {
		return fmt.Errorf("path %s not a map", op.Path)
	}
	cur, exists := m[last]
	switch op.Op {
	case "test":
		a, _ := json.Marshal(cur)
		b, _ := json.Marshal(value)
		if !exists || string(a) != string(b) {
			return fmt.Errorf("test %s failed", op.Path)
		}
	case "replace":
		if !exists {
			return fmt.Errorf("replace %s: missing", op.Path)
		}
		m[last] = value
	case "add":
		m[last] = value
	default:
		return fmt.Errorf("op %s unsupported", op.Op)
	}
	return nil
}

var (
	witnessKey      = ed25519.NewKeyFromSeed([]byte("ok236-labcompat-witness-seed-32b"))
	witnessIdentity = "system:serviceaccount:kagent-execution:lab-verifier"
	witnessKeys     = map[string]engine.WitnessKey{"lab-verifier-1": {Identity: witnessIdentity, Key: witnessKey.Public().(ed25519.PublicKey)}}
)

// witness signs what the fake cluster holds.
type witness struct {
	c        *cluster
	now      func() time.Time // time.Now when nil
	identity string           // witnessIdentity when empty
	keyID    string           // lab-verifier-1 when empty
}

func (w witness) Observe(ctx context.Context, req engine.ObservationRequest) (engine.SignedObservation, error) {
	now, identity, keyID := time.Now, witnessIdentity, "lab-verifier-1"
	if w.now != nil {
		now = w.now
	}
	if w.identity != "" {
		identity, keyID = w.identity, w.keyID
	}
	o := engine.Observation{Schema: engine.ObservationSchema, Witness: identity, OperationID: req.OperationID, Purpose: req.Purpose,
		ClusterUID: req.ClusterUID, Target: req.Target, ObservedAt: store.Timestamp(now()), Objects: req.Objects}
	if t, err := w.c.Get(ctx, req.Target.Kind, req.Target.Namespace, req.Target.Name); err == nil {
		o.TargetUID, _ = meta(t)["uid"].(string)
	}
	for _, ref := range req.Objects {
		found := []engine.Object{}
		if ref.Name != "" {
			if x, err := w.c.Get(ctx, ref.Kind, ref.Namespace, ref.Name); err == nil {
				found = append(found, x)
			}
		} else {
			found, _ = w.c.List(ctx, ref.Kind, ref.Namespace, ref.Selector)
		}
		o.Observed = append(o.Observed, found)
	}
	return engine.SignObservation(witnessKey, keyID, o)
}

func deployment(name string, replicas int) engine.Object {
	return engine.Object{"kind": "Deployment",
		"metadata": map[string]any{"name": name, "namespace": labNamespace, "labels": map[string]any{"app": name},
			"annotations": map[string]any{"deployment.kubernetes.io/revision": "1"}},
		"spec": map[string]any{"replicas": float64(replicas), "selector": map[string]any{"matchLabels": map[string]any{"app": name}},
			"template": map[string]any{"metadata": map[string]any{"labels": map[string]any{"app": name}},
				"spec": map[string]any{"automountServiceAccountToken": false, "containers": []any{map[string]any{"name": "app", "image": "docker.io/library/nginx:1.27",
					"securityContext": map[string]any{"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true,
						"capabilities": map[string]any{"drop": []any{"ALL"}}}}}}}},
		"status": map[string]any{"observedGeneration": float64(1), "replicas": float64(replicas), "readyReplicas": float64(replicas),
			"updatedReplicas": float64(replicas)}}
}

func ingress(backend string) engine.Object {
	return engine.Object{"kind": "Ingress", "metadata": map[string]any{"name": "lab-ingress", "namespace": labNamespace},
		"spec": map[string]any{"rules": []any{map[string]any{"host": "lab.example.test", "http": map[string]any{"paths": []any{
			map[string]any{"path": "/", "pathType": "Prefix", "backend": map[string]any{"service": map[string]any{"name": backend,
				"port": map[string]any{"number": float64(80)}}}}}}}}}}
}

func service(name string) engine.Object {
	return engine.Object{"kind": "Service", "metadata": map[string]any{"name": name, "namespace": labNamespace},
		"spec": map[string]any{"type": "ClusterIP", "selector": map[string]any{"app": "healthy"}}}
}
