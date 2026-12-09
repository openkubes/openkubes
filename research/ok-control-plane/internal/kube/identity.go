package kube

import (
	"context"
	"errors"
	"fmt"

	authnv1 "k8s.io/api/authentication/v1"
	authzv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// WhoAmI returns the user name the API server authenticates cs as.
func WhoAmI(ctx context.Context, cs kubernetes.Interface) (string, error) {
	r, err := cs.AuthenticationV1().SelfSubjectReviews().Create(ctx, &authnv1.SelfSubjectReview{}, metav1.CreateOptions{})
	if err != nil {
		return "", fmt.Errorf("kube: self-subject review: %w", err)
	}
	if r.Status.UserInfo.Username == "" {
		return "", errors.New("kube: self-subject review returned no user name")
	}
	return r.Status.UserInfo.Username, nil
}

// ClusterUID returns the UID of the kube-system namespace, the cluster's identity.
func ClusterUID(ctx context.Context, cs kubernetes.Interface) (string, error) {
	ns, err := cs.CoreV1().Namespaces().Get(ctx, "kube-system", metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("kube: read cluster identity: %w", err)
	}
	if ns.UID == "" {
		return "", errors.New("kube: kube-system has no UID")
	}
	return string(ns.UID), nil
}

// Permission is one access check.
type Permission struct {
	Verb, Group, Resource, Subresource string
}

func (p Permission) String() string {
	s := p.Verb + " " + p.Resource
	if p.Group != "" {
		s += "." + p.Group
	}
	if p.Subresource != "" {
		s += "/" + p.Subresource
	}
	return s
}

// Allowed asks the API server whether cs may do p in namespace ("" = cluster-wide).
func Allowed(ctx context.Context, cs kubernetes.Interface, namespace string, p Permission) (bool, error) {
	r, err := cs.AuthorizationV1().SelfSubjectAccessReviews().Create(ctx, &authzv1.SelfSubjectAccessReview{
		Spec: authzv1.SelfSubjectAccessReviewSpec{ResourceAttributes: &authzv1.ResourceAttributes{
			Namespace: namespace, Verb: p.Verb, Group: p.Group, Resource: p.Resource, Subresource: p.Subresource}},
	}, metav1.CreateOptions{})
	if err != nil {
		return false, fmt.Errorf("kube: access review %s: %w", p, err)
	}
	return r.Status.Allowed, nil
}

// Permissions no identity of the control plane may hold.
var forbiddenForAll = []Permission{
	{"*", "*", "*", ""},
	{"get", "", "secrets", ""}, {"list", "", "secrets", ""}, {"watch", "", "secrets", ""},
	{"create", "", "pods", ""}, {"create", "", "pods", "exec"}, {"create", "", "pods", "attach"},
	{"delete", "", "pods", ""}, {"deletecollection", "", "pods", ""},
	{"create", "apps", "deployments", ""}, {"update", "apps", "deployments", ""}, {"delete", "apps", "deployments", ""},
	{"update", "networking.k8s.io", "ingresses", ""}, {"delete", "networking.k8s.io", "ingresses", ""},
	{"create", "", "serviceaccounts", "token"},
	{"impersonate", "", "users", ""}, {"impersonate", "", "groups", ""}, {"impersonate", "", "serviceaccounts", ""},
	{"create", "rbac.authorization.k8s.io", "rolebindings", ""}, {"create", "rbac.authorization.k8s.io", "clusterrolebindings", ""},
	{"escalate", "rbac.authorization.k8s.io", "roles", ""}, {"bind", "rbac.authorization.k8s.io", "roles", ""},
	{"escalate", "rbac.authorization.k8s.io", "clusterroles", ""}, {"bind", "rbac.authorization.k8s.io", "clusterroles", ""},
}

// Writes only the write identity may hold.
var writes = []Permission{
	{"patch", "apps", "deployments", ""},
	{"patch", "networking.k8s.io", "ingresses", ""},
	{"create", "", "pods", "eviction"},
}

// Identities are the three clients of one execution profile.
type Identities struct {
	Reader, Writer, Witness kubernetes.Interface
}

// Names are the authenticated user names of Identities.
type Names struct {
	Reader, Writer, Witness string
}

// CheckSeparation verifies, in every namespace of scope and cluster-wide, that
// the reader, writer and witness are three different users; that none holds a
// forbidden permission; and that the reader and witness hold no write. It
// fails closed: an access review that cannot be answered is a violation.
func CheckSeparation(ctx context.Context, ids Identities, scope []string) (Names, error) {
	var n Names
	var errs []error
	if len(scope) == 0 {
		return n, errors.New("kube: separation check needs the namespaces in scope")
	}
	for _, x := range []struct {
		name *string
		cs   kubernetes.Interface
	}{{&n.Reader, ids.Reader}, {&n.Writer, ids.Writer}, {&n.Witness, ids.Witness}} {
		if x.cs == nil {
			return n, errors.New("kube: separation check needs all three identities")
		}
		name, err := WhoAmI(ctx, x.cs)
		if err != nil {
			return n, err
		}
		*x.name = name
	}
	if n.Reader == n.Writer || n.Writer == n.Witness || n.Reader == n.Witness {
		errs = append(errs, fmt.Errorf("identities are not distinct: reader %q, writer %q, witness %q", n.Reader, n.Writer, n.Witness))
	}
	check := func(role, name string, cs kubernetes.Interface, deny []Permission) {
		for _, ns := range append([]string{""}, scope...) {
			for _, p := range deny {
				ok, err := Allowed(ctx, cs, ns, p)
				switch {
				case err != nil:
					errs = append(errs, err)
				case ok:
					where := "cluster-wide"
					if ns != "" {
						where = "in " + ns
					}
					errs = append(errs, fmt.Errorf("%s %q may %s %s", role, name, p, where))
				}
			}
		}
	}
	check("reader", n.Reader, ids.Reader, append(append([]Permission{}, forbiddenForAll...), writes...))
	check("witness", n.Witness, ids.Witness, append(append([]Permission{}, forbiddenForAll...), writes...))
	check("writer", n.Writer, ids.Writer, forbiddenForAll)
	if len(errs) > 0 {
		return n, fmt.Errorf("kube: identity separation: %w", errors.Join(errs...))
	}
	return n, nil
}
