package kube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"

	"openkubes.org/research/ok-control-plane/internal/engine"
)

// Writer is the engine's Writer on the write identity. It sends exactly one
// HTTP request per Do and reports what is known about it (spec/engine.md §6):
//
//   - an HTTP status from the API server: nil for 2xx, *engine.APIError otherwise;
//   - *engine.NotSentError only when the request was refused before sending or
//     the TCP connection could not be established;
//   - anything else (timeout, reset, EOF, TLS failure, cancellation) is returned
//     as is, which the engine classifies as UNKNOWN.
//
// Retries on Retry-After answers are disabled and redirects are not followed,
// so a request can never reach the API server twice.
type Writer struct{ c rest.Interface }

var _ engine.Writer = (*Writer)(nil)

// dialError marks a failure to establish the TCP connection: no byte of the
// request can have been sent.
type dialError struct{ err error }

func (e *dialError) Error() string { return "dial: " + e.err.Error() }
func (e *dialError) Unwrap() error { return e.err }

// NewWriter builds a Writer for cfg, which must carry the write identity.
func NewWriter(cfg *rest.Config) (*Writer, error) {
	cfg = rest.CopyConfig(cfg)
	cfg.NegotiatedSerializer = scheme.Codecs.WithoutConversion()
	// A custom Transport bypasses Dial; then no failure is known to be
	// "not sent" and every transport error stays UNKNOWN, which is safe.
	if cfg.Transport == nil {
		dial := cfg.Dial
		if dial == nil {
			dial = (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext
		}
		cfg.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := dial(ctx, network, address)
			if err != nil {
				return nil, &dialError{err: err}
			}
			return conn, nil
		}
	}
	hc, err := rest.HTTPClientFor(cfg)
	if err != nil {
		return nil, err
	}
	// A 307/308 would resend the body elsewhere; report the redirect instead.
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c, err := rest.UnversionedRESTClientForConfigAndClient(cfg, hc)
	if err != nil {
		return nil, err
	}
	return &Writer{c: c}, nil
}

// patchable maps the kinds a patch may target to their API path prefix.
var patchable = map[string][2]string{
	"Deployment": {"/apis/apps/v1", "deployments"},
	"Ingress":    {"/apis/networking.k8s.io/v1", "ingresses"},
}

type eviction struct {
	APIVersion    string            `json:"apiVersion"`
	Kind          string            `json:"kind"`
	Metadata      map[string]string `json:"metadata"`
	DeleteOptions struct {
		Preconditions map[string]string `json:"preconditions"`
	} `json:"deleteOptions"`
}

// encode checks call and returns its path and body. It refuses anything that
// is not one of the engine's two request shapes with server-side preconditions.
func encode(call engine.APICall) ([]string, []byte, error) {
	if errs := validation.IsDNS1123Label(call.Namespace); len(errs) > 0 {
		return nil, nil, fmt.Errorf("invalid namespace %q", call.Namespace)
	}
	if errs := validation.IsDNS1123Subdomain(call.Name); len(errs) > 0 {
		return nil, nil, fmt.Errorf("invalid name %q", call.Name)
	}
	switch call.Verb {
	case "patch":
		p, ok := patchable[call.Kind]
		if !ok {
			return nil, nil, fmt.Errorf("kind %q cannot be patched", call.Kind)
		}
		if call.UID != "" || call.Version != "" {
			return nil, nil, errors.New("a patch carries no eviction preconditions")
		}
		if !guarded(call.Patch) {
			return nil, nil, errors.New("a patch must test metadata.uid and metadata.resourceVersion")
		}
		body, err := json.Marshal(call.Patch)
		return []string{p[0], "namespaces", call.Namespace, p[1], call.Name}, body, err
	case "evict":
		if call.Kind != "Pod" || len(call.Patch) != 0 {
			return nil, nil, errors.New("only a Pod is evicted, without a patch")
		}
		if call.UID == "" || call.Version == "" {
			return nil, nil, errors.New("an eviction needs uid and resourceVersion preconditions")
		}
		e := eviction{APIVersion: "policy/v1", Kind: "Eviction", Metadata: map[string]string{"name": call.Name, "namespace": call.Namespace}}
		e.DeleteOptions.Preconditions = map[string]string{"uid": call.UID, "resourceVersion": call.Version}
		body, err := json.Marshal(e)
		return []string{"/api/v1", "namespaces", call.Namespace, "pods", call.Name, "eviction"}, body, err
	}
	return nil, nil, fmt.Errorf("unsupported verb %q", call.Verb)
}

// guarded reports whether ops test both metadata.uid and metadata.resourceVersion
// against non-empty values, so the API server refuses a changed object.
func guarded(ops []engine.PatchOp) bool {
	var uid, version bool
	for _, op := range ops {
		v, ok := op.Value.(string)
		if op.Op != "test" || !ok || v == "" {
			continue
		}
		uid = uid || op.Path == "/metadata/uid"
		version = version || op.Path == "/metadata/resourceVersion"
	}
	return uid && version
}

// Do sends call once.
func (w *Writer) Do(ctx context.Context, call engine.APICall) error {
	path, body, err := encode(call)
	if err != nil {
		return &engine.NotSentError{Err: fmt.Errorf("kube: refused before sending: %w", err)}
	}
	var req *rest.Request
	if call.Verb == "patch" {
		req = w.c.Patch(types.JSONPatchType)
	} else {
		req = w.c.Post().SetHeader("Content-Type", "application/json")
	}
	// Body must be []byte: a string would be read as a file name.
	res := req.AbsPath(path...).Body(body).MaxRetries(0).Do(ctx)
	var code int
	res.StatusCode(&code)
	err = res.Error()
	switch {
	case code >= 200 && code < 300:
		return nil
	case code != 0:
		msg := http.StatusText(code)
		if err != nil {
			msg = err.Error()
		}
		return &engine.APIError{Code: code, Message: msg}
	case err == nil:
		return errors.New("kube: no response and no error")
	}
	var d *dialError
	if errors.As(err, &d) {
		return &engine.NotSentError{Err: err}
	}
	return err
}
