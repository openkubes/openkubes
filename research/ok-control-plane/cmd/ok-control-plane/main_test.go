package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func runCLI(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestServingStillRefuses(t *testing.T) {
	if code, _, stderr := runCLI(); code != 2 || !strings.Contains(stderr, "refusing to start") {
		t.Fatalf("code %d: %s", code, stderr)
	}
	if code, _, _ := runCLI("serve"); code != 2 {
		t.Fatalf("serve must refuse, got %d", code)
	}
}

func TestPolicyCheckPrintsDigest(t *testing.T) {
	code, stdout, stderr := runCLI("policy", "check", "--control-plane-namespaces", "kagent-execution,kagent", "../../spec/examples/kagent-lab.policy.yaml")
	if code != 0 || !regexp.MustCompile(`^PASS: policy kagent-lab \(lab, 5 rules\) digest sha256:[0-9a-f]{64}\n$`).MatchString(stdout) {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
}

func TestPolicyCheckRefuses(t *testing.T) {
	// The lab policy governs kagent-lab; naming it as the control plane's own
	// namespace must trip rule P3.
	code, _, stderr := runCLI("policy", "check", "--control-plane-namespaces", "kagent-lab", "../../spec/examples/kagent-lab.policy.yaml")
	if code != 1 || !strings.Contains(stderr, "P3 /spec/namespaces/0") {
		t.Fatalf("code %d stderr %q", code, stderr)
	}
	if code, _, _ := runCLI("policy", "check", "../../spec/examples/kagent-lab.policy.yaml"); code != 2 {
		t.Fatalf("missing control-plane namespaces must be a usage error, got %d", code)
	}
	big := filepath.Join(t.TempDir(), "big.yaml")
	if err := os.WriteFile(big, bytes.Repeat([]byte("#"), maxPolicyBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCLI("policy", "check", "--control-plane-namespaces", "x", big); code != 1 || !strings.Contains(stderr, "1 MiB") {
		t.Fatalf("oversized file: code %d stderr %q", code, stderr)
	}
}

func TestKeygen(t *testing.T) {
	dir := t.TempDir()
	var stderr strings.Builder
	if code := lab([]string{"keygen", dir}, &stderr); code != 0 {
		t.Fatalf("keygen: %d %s", code, stderr.String())
	}
	priv, err := privateKey(dir + "/witness.key")
	if err != nil {
		t.Fatal(err)
	}
	pub, err := publicKey(dir + "/witness.pub")
	if err != nil {
		t.Fatal(err)
	}
	if !pub.Equal(priv.Public()) {
		t.Fatal("public key does not match the witness key")
	}
	if _, err := privateKey(dir + "/audit.key"); err != nil {
		t.Fatal(err)
	}
	if code := lab([]string{"keygen", dir}, &stderr); code != 1 {
		t.Fatal("keygen overwrote existing keys")
	}
	if _, err := privateKey(dir + "/witness.pub"); err == nil {
		t.Fatal("a public key was accepted as private")
	}
}
