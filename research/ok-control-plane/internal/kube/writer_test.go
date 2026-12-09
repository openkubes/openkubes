package kube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/store"
)

var ctx = context.Background()

func patchCall() engine.APICall {
	return engine.APICall{Verb: "patch", Kind: "Deployment", Namespace: "kagent-lab", Name: "web", Patch: []engine.PatchOp{
		{Op: "test", Path: "/metadata/uid", Value: "u1"},
		{Op: "test", Path: "/metadata/resourceVersion", Value: "7"},
		{Op: "replace", Path: "/spec/replicas", Value: 3},
		{Op: "add", Path: "/metadata/annotations/ops.openkubes.io~1transition-id", Value: "ok-tx-1"},
	}}
}

func evictCall() engine.APICall {
	return engine.APICall{Verb: "evict", Kind: "Pod", Namespace: "kagent-lab", Name: "web-1", UID: "u2", Version: "9"}
}

// server is an API server stand-in that counts requests and records the last one.
type server struct {
	*httptest.Server
	n    atomic.Int32
	last struct {
		method, path, contentType string
		body                      []byte
	}
}

func newServer(t *testing.T, h func(w http.ResponseWriter, r *http.Request)) *server {
	t.Helper()
	s := &server{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.n.Add(1)
		body, _ := io.ReadAll(r.Body)
		s.last.method, s.last.path, s.last.contentType, s.last.body = r.Method, r.URL.Path, r.Header.Get("Content-Type"), body
		h(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func writerFor(t *testing.T, host string) *Writer {
	t.Helper()
	w, err := NewWriter(&rest.Config{Host: host})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func status(code int, extra ...string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i+1 < len(extra); i += 2 {
			w.Header().Set(extra[i], extra[i+1])
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"kind":"Status","apiVersion":"v1","status":"Failure","message":"answer","code":` + strconv.Itoa(code) + `}`))
	}
}

func TestWriterClassifiesEveryAnswer(t *testing.T) {
	for _, tc := range []struct {
		code int
		want store.Status
	}{
		{200, store.StatusAppliedUnverified}, {201, store.StatusAppliedUnverified},
		{400, store.StatusRefused}, {403, store.StatusRefused}, {404, store.StatusRefused}, {409, store.StatusRefused},
		{410, store.StatusRefused}, {422, store.StatusRefused}, {429, store.StatusRefused},
		{500, store.StatusUnknown}, {502, store.StatusUnknown}, {503, store.StatusUnknown}, {504, store.StatusUnknown},
	} {
		s := newServer(t, status(tc.code))
		err := writerFor(t, s.URL).Do(ctx, patchCall())
		if got := engine.Classify(err); got != tc.want {
			t.Errorf("HTTP %d: %s (%v), want %s", tc.code, got, err, tc.want)
		}
		var api *engine.APIError
		if tc.code >= 300 && (!errors.As(err, &api) || api.Code != tc.code) {
			t.Errorf("HTTP %d: error %v carries no status", tc.code, err)
		}
		if s.n.Load() != 1 {
			t.Errorf("HTTP %d: %d requests", tc.code, s.n.Load())
		}
	}
}

func TestWriterNeverRetries(t *testing.T) {
	// client-go retries Retry-After answers up to ten times by default.
	for _, code := range []int{429, 500, 503} {
		s := newServer(t, status(code, "Retry-After", "1"))
		err := writerFor(t, s.URL).Do(ctx, evictCall())
		if s.n.Load() != 1 {
			t.Fatalf("HTTP %d with Retry-After: %d requests", code, s.n.Load())
		}
		var api *engine.APIError
		if !errors.As(err, &api) || api.Code != code {
			t.Fatalf("HTTP %d: %v", code, err)
		}
	}
}

func TestWriterDoesNotFollowRedirects(t *testing.T) {
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere.Add(1) }))
	defer other.Close()
	for _, code := range []int{307, 308} {
		s := newServer(t, status(code, "Location", other.URL+"/apis/apps/v1/namespaces/kagent-lab/deployments/web"))
		err := writerFor(t, s.URL).Do(ctx, patchCall())
		if engine.Classify(err) != store.StatusUnknown || elsewhere.Load() != 0 {
			t.Fatalf("redirect %d: %v, %d requests elsewhere", code, err, elsewhere.Load())
		}
	}
}

func TestWriterSendsTheExactRequest(t *testing.T) {
	s := newServer(t, status(200))
	call := patchCall()
	if err := writerFor(t, s.URL).Do(ctx, call); err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(call.Patch)
	if s.last.method != http.MethodPatch || s.last.path != "/apis/apps/v1/namespaces/kagent-lab/deployments/web" ||
		s.last.contentType != "application/json-patch+json" || !bytes.Equal(s.last.body, want) {
		t.Fatalf("patch request %+v", s.last)
	}
	call.Kind, call.Name = "Ingress", "shop"
	if err := writerFor(t, s.URL).Do(ctx, call); err != nil || s.last.path != "/apis/networking.k8s.io/v1/namespaces/kagent-lab/ingresses/shop" {
		t.Fatalf("ingress request %v %+v", err, s.last)
	}
	if err := writerFor(t, s.URL).Do(ctx, evictCall()); err != nil {
		t.Fatal(err)
	}
	var e map[string]any
	if err := json.Unmarshal(s.last.body, &e); err != nil {
		t.Fatal(err)
	}
	pre, _ := e["deleteOptions"].(map[string]any)["preconditions"].(map[string]any)
	if s.last.method != http.MethodPost || s.last.path != "/api/v1/namespaces/kagent-lab/pods/web-1/eviction" ||
		s.last.contentType != "application/json" || e["apiVersion"] != "policy/v1" || e["kind"] != "Eviction" ||
		pre["uid"] != "u2" || pre["resourceVersion"] != "9" {
		t.Fatalf("eviction request %+v %s", s.last, s.last.body)
	}
}

func TestWriterRefusesUnguardedRequestsBeforeSending(t *testing.T) {
	s := newServer(t, status(200))
	w := writerFor(t, s.URL)
	edit := func(base engine.APICall, f func(*engine.APICall)) engine.APICall { f(&base); return base }
	for name, call := range map[string]engine.APICall{
		"namespace traversal":   edit(patchCall(), func(c *engine.APICall) { c.Namespace = "../kube-system" }),
		"empty namespace":       edit(patchCall(), func(c *engine.APICall) { c.Namespace = "" }),
		"name with slash":       edit(patchCall(), func(c *engine.APICall) { c.Name = "web/status" }),
		"unknown verb":          edit(patchCall(), func(c *engine.APICall) { c.Verb = "delete" }),
		"patch a Pod":           edit(patchCall(), func(c *engine.APICall) { c.Kind = "Pod" }),
		"patch a Secret":        edit(patchCall(), func(c *engine.APICall) { c.Kind = "Secret" }),
		"no uid test":           edit(patchCall(), func(c *engine.APICall) { c.Patch = c.Patch[1:] }),
		"no version test":       edit(patchCall(), func(c *engine.APICall) { c.Patch = append(c.Patch[:1:1], c.Patch[2:]...) }),
		"empty uid test":        edit(patchCall(), func(c *engine.APICall) { c.Patch[0].Value = "" }),
		"uid as add":            edit(patchCall(), func(c *engine.APICall) { c.Patch[0].Op = "add" }),
		"patch with uid":        edit(patchCall(), func(c *engine.APICall) { c.UID = "u1" }),
		"patch with version":    edit(patchCall(), func(c *engine.APICall) { c.Version = "7" }),
		"evict without uid":     edit(evictCall(), func(c *engine.APICall) { c.UID = "" }),
		"evict without version": edit(evictCall(), func(c *engine.APICall) { c.Version = "" }),
		"evict a Deployment":    edit(evictCall(), func(c *engine.APICall) { c.Kind = "Deployment" }),
		"evict with a patch":    edit(evictCall(), func(c *engine.APICall) { c.Patch = patchCall().Patch }),
	} {
		err := w.Do(ctx, call)
		var ns *engine.NotSentError
		if !errors.As(err, &ns) || engine.Classify(err) != store.StatusNotSubmitted {
			t.Errorf("%s: %v", name, err)
		}
	}
	if s.n.Load() != 0 {
		t.Fatalf("%d refused requests reached the server", s.n.Load())
	}
}

func TestWriterDialFailureIsNotSent(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close() // nothing listens: the connection is refused
	err = writerFor(t, "http://"+addr).Do(ctx, patchCall())
	if engine.Classify(err) != store.StatusNotSubmitted {
		t.Fatalf("dial failure classified %s: %v", engine.Classify(err), err)
	}
}

func TestWriterFailuresAfterSendingAreUnknown(t *testing.T) {
	// The server reads the whole request, then drops the connection.
	reset := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close()
		}
	})
	err := writerFor(t, reset.URL).Do(ctx, patchCall())
	var ns *engine.NotSentError
	if engine.Classify(err) != store.StatusUnknown || errors.As(err, &ns) || reset.n.Load() != 1 {
		t.Fatalf("reset after send: %s %v (%d requests)", engine.Classify(err), err, reset.n.Load())
	}

	// The server never answers; the caller's deadline passes.
	release := make(chan struct{})
	hang := newServer(t, func(http.ResponseWriter, *http.Request) { <-release })
	defer close(release)
	tctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	err = writerFor(t, hang.URL).Do(tctx, evictCall())
	if engine.Classify(err) != store.StatusUnknown || errors.As(err, &ns) {
		t.Fatalf("timeout after send: %s %v", engine.Classify(err), err)
	}

	// A truncated 2xx body is still an acknowledged write, never NOT_SUBMITTED.
	partial := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"kind":`))
	})
	if err := writerFor(t, partial.URL).Do(ctx, patchCall()); engine.Classify(err) != store.StatusAppliedUnverified {
		t.Fatalf("2xx with a bad body: %v", err)
	}
}

func TestWriterReportsTheServerMessage(t *testing.T) {
	s := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(422)
		_, _ = w.Write([]byte(`{"kind":"Status","apiVersion":"v1","status":"Failure","message":"the server rejected our request due to an error in our request: testing value /metadata/resourceVersion failed","reason":"Invalid","code":422}`))
	})
	err := writerFor(t, s.URL).Do(ctx, patchCall())
	var api *engine.APIError
	if !errors.As(err, &api) || api.Code != 422 || !strings.Contains(api.Message, "resourceVersion") {
		t.Fatalf("%v", err)
	}
}
