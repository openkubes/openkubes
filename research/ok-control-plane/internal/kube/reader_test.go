package kube

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/jcs"
	"openkubes.org/research/ok-control-plane/internal/store"
)

func u(apiVersion, kind, namespace, name string, labels map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{"apiVersion": apiVersion, "kind": kind,
		"metadata": map[string]any{"name": name, "namespace": namespace, "uid": "uid-" + name, "labels": labels},
		"spec":     map[string]any{"replicas": int64(2)}}}
}

func fakeDynamic(objs ...runtime.Object) *dynamicfake.FakeDynamicClient {
	lists := map[schema.GroupVersionResource]string{}
	for kind, gvr := range Kinds {
		lists[gvr] = kind + "List"
	}
	lists[schema.GroupVersionResource{Version: "v1", Resource: "secrets"}] = "SecretList"
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, objs...)
}

func fixtureClient() *dynamicfake.FakeDynamicClient {
	return fakeDynamic(
		u("apps/v1", "Deployment", "kagent-lab", "web", map[string]any{"app": "web"}),
		u("v1", "Pod", "kagent-lab", "web-1", map[string]any{"app": "web", "tier": "front"}),
		u("v1", "Pod", "kagent-lab", "web-2", map[string]any{"app": "web"}),
		u("v1", "Pod", "kagent-lab", "db-1", map[string]any{"app": "db"}),
		u("v1", "Pod", "other", "web-9", map[string]any{"app": "web"}),
		u("v1", "Secret", "kagent-lab", "token", nil),
	)
}

func TestReaderReadsOnlyAllowedKinds(t *testing.T) {
	r := NewReaderFor(fixtureClient())
	d, err := r.Get(ctx, "Deployment", "kagent-lab", "web")
	if err != nil || d["metadata"].(map[string]any)["uid"] != "uid-web" {
		t.Fatalf("get: %v %v", d, err)
	}
	if _, err := r.Get(ctx, "Deployment", "kagent-lab", "gone"); !errors.Is(err, engine.ErrNotFound) {
		t.Fatalf("missing object: %v", err)
	}
	for name, read := range map[string]func() error{
		"secret":        func() error { _, err := r.Get(ctx, "Secret", "kagent-lab", "token"); return err },
		"secret list":   func() error { _, err := r.List(ctx, "Secret", "kagent-lab", nil); return err },
		"configmap":     func() error { _, err := r.Get(ctx, "ConfigMap", "kagent-lab", "x"); return err },
		"no namespace":  func() error { _, err := r.List(ctx, "Pod", "", nil); return err },
		"bad namespace": func() error { _, err := r.Get(ctx, "Pod", "../kube-system", "x"); return err },
		"bad name":      func() error { _, err := r.Get(ctx, "Pod", "kagent-lab", "a/b"); return err },
		"bad selector": func() error {
			_, err := r.List(ctx, "Pod", "kagent-lab", map[string]string{"bad key!": "x"})
			return err
		},
		"bad label value": func() error { _, err := r.List(ctx, "Pod", "kagent-lab", map[string]string{"app": "a,b"}); return err },
	} {
		if err := read(); err == nil || errors.Is(err, engine.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReaderListsBySelectorInOneNamespace(t *testing.T) {
	r := NewReaderFor(fixtureClient())
	pods, err := r.List(ctx, "Pod", "kagent-lab", map[string]string{"app": "web"})
	if err != nil || len(pods) != 2 {
		t.Fatalf("selector list: %d %v", len(pods), err)
	}
	all, err := r.List(ctx, "Pod", "kagent-lab", nil)
	if err != nil || len(all) != 3 {
		t.Fatalf("namespace list: %d %v", len(all), err)
	}
	none, err := r.List(ctx, "Pod", "kagent-lab", map[string]string{"app": "nothing"})
	if err != nil || none == nil || len(none) != 0 {
		t.Fatalf("empty list: %#v %v", none, err)
	}
}

func TestReaderRefusesAnswersOutsideTheQuestion(t *testing.T) {
	for name, item := range map[string]*unstructured.Unstructured{
		"foreign namespace": u("v1", "Pod", "other", "web-9", map[string]any{"app": "web"}),
		"foreign labels":    u("v1", "Pod", "kagent-lab", "db-1", map[string]any{"app": "db"}),
	} {
		// A real HTTP answer: the fake dynamic client would filter labels itself.
		s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("labelSelector") != "app=web" {
				w.WriteHeader(400)
				return
			}
			l := map[string]any{"apiVersion": "v1", "kind": "PodList", "metadata": map[string]any{},
				"items": []any{u("v1", "Pod", "kagent-lab", "web-1", map[string]any{"app": "web"}).Object, item.Object}}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(l)
		})
		r, err := NewReader(&rest.Config{Host: s.URL})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.List(ctx, "Pod", "kagent-lab", map[string]string{"app": "web"}); err == nil {
			t.Errorf("%s accepted", name)
		}
		c := fixtureClient()
		c.PrependReactor("get", "pods", func(k8stesting.Action) (bool, runtime.Object, error) { return true, item, nil })
		if _, err := NewReaderFor(c).Get(ctx, "Pod", "kagent-lab", "web-1"); err == nil {
			t.Errorf("get answered with %s", name)
		}
	}
}

// --- witness -------------------------------------------------------------------

var wkey = ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32))

func testWitness(t *testing.T, c *dynamicfake.FakeDynamicClient, now func() time.Time) *Witness {
	t.Helper()
	w, err := newWitness(NewReaderFor(c), WitnessConfig{Key: wkey, KeyID: "w1", Now: now}, "system:serviceaccount:kagent-execution:ok-witness", "cluster-1")
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func observationRequest() engine.ObservationRequest {
	return engine.ObservationRequest{OperationID: "op-1", Purpose: "verification", ClusterUID: "cluster-1",
		Target: engine.TargetRef{Namespace: "kagent-lab", Kind: "Deployment", Name: "web"},
		Objects: []engine.ObjectRef{
			{Kind: "Deployment", Namespace: "kagent-lab", Name: "web"},
			{Kind: "Pod", Namespace: "kagent-lab", Selector: map[string]string{"app": "web"}},
			{Kind: "Pod", Namespace: "kagent-lab", Name: "evicted"},
		}}
}

func TestWitnessSignsWhatItRead(t *testing.T) {
	at := time.Date(2026, 12, 9, 10, 0, 0, 123456789, time.UTC)
	w := testWitness(t, fixtureClient(), func() time.Time { return at })
	s, err := w.Observe(ctx, observationRequest())
	if err != nil {
		t.Fatal(err)
	}
	id, key := w.Key()
	if s.KeyID != "w1" || id != "w1" || !ed25519.Verify(key.Key, s.Payload, s.Signature) || key.Identity != w.Identity() {
		t.Fatal("signature does not verify with the witness key")
	}
	canonical, err := jcs.Canonicalize(s.Payload)
	if err != nil || !bytes.Equal(canonical, s.Payload) {
		t.Fatal("payload is not canonical JSON")
	}
	var o engine.Observation
	dec := json.NewDecoder(bytes.NewReader(s.Payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&o); err != nil {
		t.Fatal(err)
	}
	if o.Schema != engine.ObservationSchema || o.Witness != "system:serviceaccount:kagent-execution:ok-witness" ||
		o.OperationID != "op-1" || o.ClusterUID != "cluster-1" || o.TargetUID != "uid-web" ||
		o.ObservedAt != store.Timestamp(at) || len(o.Observed) != 3 {
		t.Fatalf("observation %+v", o)
	}
	if len(o.Observed[0]) != 1 || len(o.Observed[1]) != 2 || o.Observed[2] == nil || len(o.Observed[2]) != 0 {
		t.Fatalf("observed %v", o.Observed)
	}
}

func TestWitnessReportsAMissingTarget(t *testing.T) {
	req := observationRequest()
	req.Target.Name = "gone"
	s, err := testWitness(t, fixtureClient(), time.Now).Observe(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(s.Payload), `"target_uid":""`) {
		t.Fatalf("missing target reported with a UID: %s", s.Payload)
	}
}

func TestWitnessRefusesAnotherClusterAndFailedReads(t *testing.T) {
	w := testWitness(t, fixtureClient(), time.Now)
	req := observationRequest()
	req.ClusterUID = "cluster-2"
	if _, err := w.Observe(ctx, req); err == nil {
		t.Fatal("observed for another cluster")
	}
	req = observationRequest()
	req.Objects = append(req.Objects, engine.ObjectRef{Kind: "Secret", Namespace: "kagent-lab", Name: "token"})
	if _, err := w.Observe(ctx, req); err == nil {
		t.Fatal("observed a Secret")
	}
	for _, verb := range []string{"get", "list"} {
		c := fixtureClient()
		c.PrependReactor(verb, "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
			if verb == "get" && a.GetResource().Resource != "pods" {
				return false, nil, nil
			}
			return true, nil, errors.New("apiserver unavailable")
		})
		if _, err := testWitness(t, c, time.Now).Observe(ctx, observationRequest()); err == nil {
			t.Fatalf("a failed %s was signed as an observation", verb)
		}
	}
	c := fixtureClient()
	c.PrependReactor("get", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("apiserver unavailable")
	})
	req = observationRequest()
	req.Objects = req.Objects[1:] // the target itself is not among the objects
	if _, err := testWitness(t, c, time.Now).Observe(ctx, req); err == nil {
		t.Fatal("a failed target read was signed as a missing target")
	}
}

func TestWitnessNeedsKeyIdentityAndCluster(t *testing.T) {
	r := NewReaderFor(fixtureClient())
	for name, f := range map[string]func() error{
		"short key": func() error {
			_, err := newWitness(r, WitnessConfig{Key: wkey[:10], KeyID: "w1"}, "id", "c")
			return err
		},
		"no key id":   func() error { _, err := newWitness(r, WitnessConfig{Key: wkey}, "id", "c"); return err },
		"no identity": func() error { _, err := newWitness(r, WitnessConfig{Key: wkey, KeyID: "w1"}, "", "c"); return err },
		"no cluster":  func() error { _, err := newWitness(r, WitnessConfig{Key: wkey, KeyID: "w1"}, "id", ""); return err },
	} {
		if f() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
