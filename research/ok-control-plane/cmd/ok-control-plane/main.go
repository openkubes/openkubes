// Command ok-control-plane will host the ADR-Platform-036 control plane.
//
// Subcommands: `policy check` validates a CapabilityPolicy file and prints its
// digest (Step 4); `lab hitl-executor` and `lab witness` run the OK-236 lab's
// HITL tier on the engine (Step 9a). The general control-plane server is not
// implemented.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"openkubes.org/research/ok-control-plane/internal/policy"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "0.0.0-scaffold"

const maxPolicyBytes = 1 << 20

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 1 && args[0] == "--version":
		fmt.Fprintln(stdout, version)
		return 0
	case len(args) >= 2 && args[0] == "policy" && args[1] == "check":
		return policyCheck(args[2:], stdout, stderr)
	case len(args) >= 1 && args[0] == "lab":
		return lab(args[1:], stderr)
	}
	fmt.Fprintln(stderr, "ok-control-plane: the general server is not implemented; refusing to start")
	fmt.Fprintln(stderr, "usage: ok-control-plane policy check --control-plane-namespaces NS[,NS...] FILE")
	return 2
}

func policyCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("policy check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	namespaces := fs.String("control-plane-namespaces", "", "comma-separated namespaces the control plane runs in (never governable, rule P3)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 || *namespaces == "" {
		fmt.Fprintln(stderr, "usage: ok-control-plane policy check --control-plane-namespaces NS[,NS...] FILE")
		return 2
	}
	data, err := readLimited(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "FAIL: %v\n", err)
		return 1
	}
	p, err := policy.Load(data, policy.Runtime{ControlPlaneNamespaces: strings.Split(*namespaces, ",")})
	if err != nil {
		fmt.Fprintln(stderr, "FAIL: policy refused")
		for _, line := range strings.Split(err.Error(), "\n") {
			fmt.Fprintln(stderr, "  "+line)
		}
		return 1
	}
	fmt.Fprintf(stdout, "PASS: policy %s (%s, %d rules) digest sha256:%s\n", p.Metadata.Name, p.Spec.Environment, len(p.Spec.Rules), p.Digest())
	return 0
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxPolicyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPolicyBytes {
		return nil, errors.New("policy file exceeds 1 MiB")
	}
	return data, nil
}
