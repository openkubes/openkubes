package policy

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	imageDomain    = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:[0-9]{1,5})?$`)
	imagePathPart  = regexp.MustCompile(`^[a-z0-9]+((\.|_|__|-+)[a-z0-9]+)*$`)
	imageTag       = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
	imageDigest    = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
	imageDomainish = regexp.MustCompile(`[.:]|^localhost$`)
)

// NormalizeImage returns the fully qualified form of an image reference
// (docker.io/library/busybox:1.37.0 for busybox:1.37.0) or an error. It accepts
// only lowercase repositories, at most one tag and one sha256 digest.
func NormalizeImage(ref string) (string, error) {
	if ref == "" || len(ref) > 512 {
		return "", fmt.Errorf("invalid image reference length")
	}
	name, digest, hasDigest := strings.Cut(ref, "@")
	if hasDigest && !imageDigest.MatchString(digest) {
		return "", fmt.Errorf("invalid image digest %q", digest)
	}
	tag := ""
	if i := strings.LastIndexByte(name, ':'); i > strings.LastIndexByte(name, '/') {
		name, tag = name[:i], name[i+1:]
		if !imageTag.MatchString(tag) {
			return "", fmt.Errorf("invalid image tag %q", tag)
		}
	}
	parts := strings.Split(name, "/")
	domain := "docker.io"
	if len(parts) > 1 && imageDomainish.MatchString(parts[0]) {
		domain, parts = parts[0], parts[1:]
		if !imageDomain.MatchString(domain) {
			return "", fmt.Errorf("invalid registry %q", domain)
		}
	} else if len(parts) == 1 {
		parts = []string{"library", parts[0]}
	}
	for _, p := range parts {
		if !imagePathPart.MatchString(p) {
			return "", fmt.Errorf("invalid repository component %q", p)
		}
	}
	out := domain + "/" + strings.Join(parts, "/")
	if len(out) > 255 {
		return "", fmt.Errorf("repository name too long")
	}
	if tag != "" {
		out += ":" + tag
	}
	if hasDigest {
		out += "@" + digest
	}
	return out, nil
}

// CheckImage enforces spec.images (rule P8) on a proposed image reference.
func (p *Policy) CheckImage(ref string) error {
	if p.Spec.Images == nil {
		return fmt.Errorf("PARAMETER_DENIED: policy has no image allow-list")
	}
	norm, err := NormalizeImage(ref)
	if err != nil {
		return fmt.Errorf("PARAMETER_DENIED: %v", err)
	}
	if p.Spec.Images.RequireDigest {
		name, digest, ok := strings.Cut(norm, "@")
		if !ok || !imageDigest.MatchString(digest) || strings.LastIndexByte(name, ':') > strings.LastIndexByte(name, '/') {
			return fmt.Errorf("PARAMETER_DENIED: image must be name@sha256:<64 hex>")
		}
	}
	for _, reg := range p.Spec.Images.Registries {
		if registryAllows(reg, norm) {
			return nil
		}
	}
	return fmt.Errorf("PARAMETER_DENIED: image %s is not in an allowed registry", norm)
}

// registryAllows matches a registry prefix only at a component boundary, so
// "registry.example.com" never admits "registry.example.com.evil.io/x" and,
// before the first '/', never a different port.
func registryAllows(prefix, norm string) bool {
	if !strings.HasPrefix(norm, prefix) {
		return false
	}
	if strings.HasSuffix(prefix, "/") || len(norm) == len(prefix) {
		return true
	}
	switch norm[len(prefix)] {
	case '/':
		return true
	case ':', '@':
		return strings.Contains(prefix, "/")
	}
	return false
}
