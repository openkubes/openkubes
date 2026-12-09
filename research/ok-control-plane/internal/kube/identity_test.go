package kube

import (
	"errors"
	"strings"
	"testing"

	authnv1 "k8s.io/api/authentication/v1"
	authzv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// grants is what a fake identity may do: "verb resource.group/sub@namespace"
// ("@" alone for cluster-wide).
type grants map[string]bool

// identity is a fake clientset that authenticates as name and answers access
// reviews from g; reviewErr makes every review fail.
func identity(name string, g grants, reviewErr error) kubernetes.Interface {
	cs := fake.NewClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "kube-system", UID: "cluster-1"}})
	cs.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, &authnv1.SelfSubjectReview{Status: authnv1.SelfSubjectReviewStatus{UserInfo: authnv1.UserInfo{Username: name}}}, nil
	})
	cs.PrependReactor("create", "selfsubjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if reviewErr != nil {
			return true, nil, reviewErr
		}
		r := a.(k8stesting.CreateAction).GetObject().(*authzv1.SelfSubjectAccessReview)
		at := r.Spec.ResourceAttributes
		p := Permission{at.Verb, at.Group, at.Resource, at.Subresource}
		r.Status.Allowed = g[p.String()+"@"+at.Namespace] || (at.Namespace != "" && g[p.String()+"@"])
		return true, r, nil
	})
	return cs
}

var (
	readGrants  = grants{"get deployments.apps@kagent-lab": true, "list pods@kagent-lab": true}
	writeGrants = grants{"patch deployments.apps@kagent-lab": true, "patch ingresses.networking.k8s.io@kagent-lab": true,
		"create pods/eviction@kagent-lab": true}
)

func ids(reader, writer, witness kubernetes.Interface) Identities {
	return Identities{Reader: reader, Writer: writer, Witness: witness}
}

func separated() Identities {
	return ids(identity("ok-reader", readGrants, nil), identity("ok-writer", writeGrants, nil), identity("ok-witness", readGrants, nil))
}

var scope = []string{"kagent-lab"}

func TestSeparationAcceptsLeastPrivilege(t *testing.T) {
	n, err := CheckSeparation(ctx, separated(), scope)
	if err != nil || n != (Names{Reader: "ok-reader", Writer: "ok-writer", Witness: "ok-witness"}) {
		t.Fatalf("%+v %v", n, err)
	}
}

func TestSeparationRefusesSharedIdentities(t *testing.T) {
	for name, i := range map[string]Identities{
		"writer is witness": ids(identity("ok-reader", readGrants, nil), identity("ok-x", writeGrants, nil), identity("ok-x", readGrants, nil)),
		"reader is writer":  ids(identity("ok-x", readGrants, nil), identity("ok-x", writeGrants, nil), identity("ok-witness", readGrants, nil)),
		"reader is witness": ids(identity("ok-x", readGrants, nil), identity("ok-writer", writeGrants, nil), identity("ok-x", readGrants, nil)),
	} {
		if _, err := CheckSeparation(ctx, i, scope); err == nil || !strings.Contains(err.Error(), "not distinct") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSeparationRefusesExcessPermissions(t *testing.T) {
	with := func(g grants, extra string) grants {
		out := grants{extra: true}
		for k, v := range g {
			out[k] = v
		}
		return out
	}
	for name, tc := range map[string]struct {
		i    Identities
		want string
	}{
		"reader patches": {ids(identity("ok-reader", with(readGrants, "patch deployments.apps@kagent-lab"), nil),
			identity("ok-writer", writeGrants, nil), identity("ok-witness", readGrants, nil)), `reader "ok-reader" may patch deployments.apps in kagent-lab`},
		"witness evicts": {ids(identity("ok-reader", readGrants, nil), identity("ok-writer", writeGrants, nil),
			identity("ok-witness", with(readGrants, "create pods/eviction@kagent-lab"), nil)), `witness "ok-witness" may create pods/eviction in kagent-lab`},
		"witness patches ingress cluster-wide": {ids(identity("ok-reader", readGrants, nil), identity("ok-writer", writeGrants, nil),
			identity("ok-witness", with(readGrants, "patch ingresses.networking.k8s.io@"), nil)), `may patch ingresses.networking.k8s.io cluster-wide`},
		"writer reads secrets": {ids(identity("ok-reader", readGrants, nil), identity("ok-writer", with(writeGrants, "get secrets@"), nil),
			identity("ok-witness", readGrants, nil)), `writer "ok-writer" may get secrets cluster-wide`},
		"writer deletes": {ids(identity("ok-reader", readGrants, nil), identity("ok-writer", with(writeGrants, "delete pods@kagent-lab"), nil),
			identity("ok-witness", readGrants, nil)), `may delete pods in kagent-lab`},
		"writer is admin": {ids(identity("ok-reader", readGrants, nil), identity("ok-writer", with(writeGrants, "* *.*@"), nil),
			identity("ok-witness", readGrants, nil)), `may * *.* cluster-wide`},
		"writer impersonates": {ids(identity("ok-reader", readGrants, nil), identity("ok-writer", with(writeGrants, "impersonate serviceaccounts@"), nil),
			identity("ok-witness", readGrants, nil)), `may impersonate serviceaccounts`},
		"reader mints tokens": {ids(identity("ok-reader", with(readGrants, "create serviceaccounts/token@kagent-lab"), nil),
			identity("ok-writer", writeGrants, nil), identity("ok-witness", readGrants, nil)), `may create serviceaccounts/token`},
	} {
		_, err := CheckSeparation(ctx, tc.i, scope)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSeparationFailsClosed(t *testing.T) {
	broken := errors.New("authorization webhook unavailable")
	if _, err := CheckSeparation(ctx, ids(identity("ok-reader", readGrants, nil), identity("ok-writer", writeGrants, broken),
		identity("ok-witness", readGrants, nil)), scope); err == nil || !strings.Contains(err.Error(), "webhook unavailable") {
		t.Fatalf("unanswered access review accepted: %v", err)
	}
	if _, err := CheckSeparation(ctx, separated(), nil); err == nil {
		t.Fatal("empty scope accepted")
	}
	if _, err := CheckSeparation(ctx, ids(nil, identity("ok-writer", writeGrants, nil), identity("ok-witness", readGrants, nil)), scope); err == nil {
		t.Fatal("missing identity accepted")
	}
	if _, err := CheckSeparation(ctx, ids(identity("", readGrants, nil), identity("ok-writer", writeGrants, nil),
		identity("ok-witness", readGrants, nil)), scope); err == nil {
		t.Fatal("anonymous identity accepted")
	}
}

func TestClusterUID(t *testing.T) {
	uid, err := ClusterUID(ctx, identity("x", nil, nil))
	if err != nil || uid != "cluster-1" {
		t.Fatalf("%q %v", uid, err)
	}
	if _, err := ClusterUID(ctx, fake.NewClientset()); err == nil {
		t.Fatal("missing kube-system accepted")
	}
	if _, err := ClusterUID(ctx, fake.NewClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "kube-system"}})); err == nil {
		t.Fatal("kube-system without UID accepted")
	}
}
