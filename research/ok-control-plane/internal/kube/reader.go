// Package kube implements the engine's Kubernetes interfaces with client-go
// (spec/engine.md §1, §6): a Reader for the read identity, a Writer for the
// write identity and a Witness that observes with its own read-only identity
// and signs what it saw. CheckSeparation verifies at start that the three
// identities are distinct and hold no more than they need.
//
// Only a fixed set of kinds can be read (no Secrets, no ConfigMaps), and only
// the two request shapes the engine produces can be written. Nothing here
// retries a write.
package kube

import (
	"context"
	"errors"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"

	"openkubes.org/research/ok-control-plane/internal/engine"
)

// Kinds are the only kinds the Reader and Witness read for actions and
// diagnosis. Secrets and ConfigMaps are deliberately absent.
var Kinds = map[string]schema.GroupVersionResource{
	"Deployment":              {Group: "apps", Version: "v1", Resource: "deployments"},
	"ReplicaSet":              {Group: "apps", Version: "v1", Resource: "replicasets"},
	"DaemonSet":               {Group: "apps", Version: "v1", Resource: "daemonsets"},
	"Pod":                     {Version: "v1", Resource: "pods"},
	"Service":                 {Version: "v1", Resource: "services"},
	"EndpointSlice":           {Group: "discovery.k8s.io", Version: "v1", Resource: "endpointslices"},
	"PodDisruptionBudget":     {Group: "policy", Version: "v1", Resource: "poddisruptionbudgets"},
	"HorizontalPodAutoscaler": {Group: "autoscaling", Version: "v2", Resource: "horizontalpodautoscalers"},
	"Ingress":                 {Group: "networking.k8s.io", Version: "v1", Resource: "ingresses"},
}

// Reader is the engine's LiveReader on the read identity. Every read goes to
// the API server with an empty resourceVersion (a quorum read), never to a
// cache, so revalidation sees the current state.
type Reader struct{ c dynamic.Interface }

var _ engine.LiveReader = (*Reader)(nil)

// NewReader builds a Reader for cfg, which must carry the read identity.
func NewReader(cfg *rest.Config) (*Reader, error) {
	c, err := dynamic.NewForConfig(rest.CopyConfig(cfg))
	if err != nil {
		return nil, err
	}
	return &Reader{c: c}, nil
}

// NewReaderFor wraps an existing dynamic client (tests use the fake client).
func NewReaderFor(c dynamic.Interface) *Reader { return &Reader{c: c} }

func (r *Reader) resource(kind, namespace string) (dynamic.ResourceInterface, error) {
	gvr, ok := Kinds[kind]
	if !ok {
		return nil, fmt.Errorf("kube: kind %q is not readable", kind)
	}
	if errs := validation.IsDNS1123Label(namespace); len(errs) > 0 {
		return nil, fmt.Errorf("kube: invalid namespace %q", namespace)
	}
	return r.c.Resource(gvr).Namespace(namespace), nil
}

// Get reads one object; a missing object is engine.ErrNotFound.
func (r *Reader) Get(ctx context.Context, kind, namespace, name string) (engine.Object, error) {
	res, err := r.resource(kind, namespace)
	if err != nil {
		return nil, err
	}
	if errs := validation.IsDNS1123Subdomain(name); len(errs) > 0 {
		return nil, fmt.Errorf("kube: invalid name %q", name)
	}
	u, err := res.Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if u.GetNamespace() != namespace || u.GetName() != name {
		return nil, fmt.Errorf("kube: asked for %s %s/%s, got %s/%s", kind, namespace, name, u.GetNamespace(), u.GetName())
	}
	return u.Object, nil
}

// List reads the objects of kind in namespace whose labels include selector.
func (r *Reader) List(ctx context.Context, kind, namespace string, selector map[string]string) ([]engine.Object, error) {
	res, err := r.resource(kind, namespace)
	if err != nil {
		return nil, err
	}
	sel, err := labels.ValidatedSelectorFromSet(selector)
	if err != nil {
		return nil, fmt.Errorf("kube: invalid selector: %w", err)
	}
	list, err := res.List(ctx, metav1.ListOptions{LabelSelector: sel.String()})
	if err != nil {
		return nil, err
	}
	out := make([]engine.Object, 0, len(list.Items))
	for i := range list.Items {
		u := &list.Items[i]
		// The server filtered already; a mismatch means the answer cannot be trusted.
		if u.GetNamespace() != namespace || !sel.Matches(labels.Set(u.GetLabels())) {
			return nil, errors.New("kube: list returned an object outside the namespace or selector")
		}
		out = append(out, u.Object)
	}
	return out, nil
}
