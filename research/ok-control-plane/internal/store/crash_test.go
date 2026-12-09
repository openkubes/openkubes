package store

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// The crash tests kill a real child process with SIGKILL: no deferred
// rollback, no Close, no commit. The parent then reopens the file.

const crashEnv = "OK_STORE_CRASH"

// TestCrashChild is the child side; it does nothing in a normal run.
func TestCrashChild(t *testing.T) {
	mode := os.Getenv(crashEnv)
	if mode == "" {
		t.Skip("child process only")
	}
	clk := &fakeClock{t: time.Now().UTC()}
	s, err := Open(ctx, Options{Path: os.Getenv("OK_STORE_PATH"), Now: clk.Now})
	if err != nil {
		t.Fatal(err)
	}
	kill := func(string) { _ = syscall.Kill(os.Getpid(), syscall.SIGKILL) }
	req := ClaimRequest{ProposalID: os.Getenv("OK_PROPOSAL"), AuthorizationID: os.Getenv("OK_AUTHORIZATION"),
		ExecutorIdentity: "sa:executor-hitl", Profile: "hitl", Holder: "exec-1"}
	switch mode {
	case "inside-claim": // killed after every claim write, before COMMIT
		s.hookFn = kill
		_, err = s.Claim(ctx, req)
	case "after-claim": // killed after COMMIT, before the result is recorded
		if _, err = s.Claim(ctx, req); err == nil {
			kill("")
		}
	}
	t.Fatalf("child survived: %v", err)
}

func crashChild(t *testing.T, f *fx, mode string, p Proposal, a Authorization) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrashChild$", "-test.count=1")
	cmd.Env = append(os.Environ(), crashEnv+"="+mode, "OK_STORE_PATH="+f.path, "OK_PROPOSAL="+p.ID, "OK_AUTHORIZATION="+a.ID)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("child did not die: %v\n%s", err, out)
	}
	if ws, ok := exit.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGKILL {
		t.Fatalf("child was not SIGKILLed: %v\n%s", err, out)
	}
}

func crashFx(t *testing.T) (*fx, Proposal, Authorization) {
	f := newFx(t)
	f.clk.t = time.Now().UTC() // the child runs on the real clock
	p, a := f.authorized(web())
	f.must(f.s.Close())
	return f, p, a
}

func TestCrashInsideClaimLeavesNothing(t *testing.T) {
	f, p, a := crashFx(t)
	crashChild(t, f, "inside-claim", p, a)
	f.s = open(t, f.path, f.clk)
	for q, want := range map[string]string{
		`SELECT status FROM authorizations`:                    "ISSUED",
		`SELECT status FROM proposals`:                         "AUTHORIZED",
		`SELECT count(*) FROM operations`:                      "0",
		`SELECT count(*) FROM blocks`:                          "0",
		`SELECT count(*) FROM events WHERE kind = 'EXECUTING'`: "0",
	} {
		if got := f.q(q); got != want {
			t.Fatalf("after a crash inside the claim: %s = %s, want %s", q, got, want)
		}
	}
	if ops, _ := f.s.RecoverCrash(ctx); len(ops) != 0 {
		t.Fatalf("recovered %d operations from a rolled-back claim", len(ops))
	}
	if _, err := f.s.Claim(ctx, hitlReq(p, a)); err != nil {
		t.Fatalf("the authority was lost in the crash: %v", err)
	}
}

func TestCrashAfterClaimBecomesUnknown(t *testing.T) {
	f, p, a := crashFx(t)
	crashChild(t, f, "after-claim", p, a)
	f.s = open(t, f.path, f.clk)
	if got := f.q(`SELECT status FROM operations`); got != "EXECUTING" {
		t.Fatalf("operation after the crash: %s", got)
	}
	ops, err := f.s.RecoverCrash(ctx)
	f.must(err)
	if len(ops) != 1 || ops[0].Status != StatusUnknown {
		t.Fatalf("recovered %+v", ops)
	}
	if got := f.q(`SELECT status FROM authorizations`); got != "CONSUMED" {
		t.Fatalf("consumed authority was restored: %s", got)
	}
	q, b := f.authorized(web())
	_, err = f.s.Claim(ctx, hitlReq(q, b))
	wantCode(t, err, CodeTargetBlocked)
	f.must(f.s.VerifyChain(ctx, 0))
}
