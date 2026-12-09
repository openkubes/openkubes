package policy

import (
	"strings"
	"testing"
)

const digestA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestNormalizeImage(t *testing.T) {
	cases := map[string]string{
		"busybox":                             "docker.io/library/busybox",
		"busybox:1.37.0":                      "docker.io/library/busybox:1.37.0",
		"acme/app:1":                          "docker.io/acme/app:1",
		"docker.io/library/busybox:1.37.0":    "docker.io/library/busybox:1.37.0",
		"ghcr.io/acme/app:v1":                 "ghcr.io/acme/app:v1",
		"localhost:5000/app":                  "localhost:5000/app",
		"registry:5000/team/app":              "registry:5000/team/app",
		"busybox@" + digestA:                  "docker.io/library/busybox@" + digestA,
		"ghcr.io/acme/app:v1@" + digestA:      "ghcr.io/acme/app:v1@" + digestA,
		"registry.example.com/a__b/c-d.e:x_y": "registry.example.com/a__b/c-d.e:x_y",
	}
	for in, want := range cases {
		if got, err := NormalizeImage(in); err != nil || got != want {
			t.Errorf("NormalizeImage(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "Busybox:1", "busybox:1;rm", "busybox:", "busybox@sha256:abc", "busybox@md5:" + strings.Repeat("a", 32),
		"a@b@" + digestA, "/busybox", "busybox/", "REGISTRY.io/app", "ghcr.io/acme/App", "busybox:" + strings.Repeat("a", 129), "bad host.io/app"} {
		if got, err := NormalizeImage(bad); err == nil {
			t.Errorf("NormalizeImage(%q) accepted as %q", bad, got)
		}
	}
}

func imagePolicy(t *testing.T, registries []any, requireDigest bool) *Policy {
	t.Helper()
	v := doc(t, "kagent-lab.policy.yaml")
	specOf(v)["images"] = map[string]any{"registries": registries, "requireDigest": requireDigest}
	return mustLoad(t, v, labRuntime)
}

func TestRegistryPrefixStopsAtBoundaries(t *testing.T) {
	p := imagePolicy(t, []any{"registry.example.com", "docker.io/acme/app"}, false)
	allowed := []string{"registry.example.com/x:1", "docker.io/acme/app:2", "acme/app@" + digestA, "docker.io/acme/app/sub:1"}
	denied := []string{"registry.example.com.evil.io/x:1", "registry.example.com:5000/x:1", "docker.io/acme/app-evil:1", "busybox:1"}
	for _, ref := range allowed {
		if err := p.CheckImage(ref); err != nil {
			t.Errorf("%s: %v", ref, err)
		}
	}
	for _, ref := range denied {
		if err := p.CheckImage(ref); err == nil {
			t.Errorf("%s accepted", ref)
		}
	}
}

func TestRequireDigest(t *testing.T) {
	p := imagePolicy(t, []any{"registry.example.com/shop/"}, true)
	if err := p.CheckImage("registry.example.com/shop/app@" + digestA); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"registry.example.com/shop/app:1", "registry.example.com/shop/app:1@" + digestA} {
		if err := p.CheckImage(ref); err == nil {
			t.Errorf("%s accepted without a bare digest reference", ref)
		}
	}
}
