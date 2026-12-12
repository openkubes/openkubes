package main

// Lab cut-over (productization Step 9a, D10): `lab hitl-executor` serves the
// OK-236 lab's executor wire formats on the engine, and `lab witness` is the
// separate signing witness. Both run in the lab's kagent-execution namespace
// with in-cluster credentials of their own ServiceAccounts.

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"k8s.io/client-go/rest"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/kube"
	"openkubes.org/research/ok-control-plane/internal/labcompat"
	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/remote"
	"openkubes.org/research/ok-control-plane/internal/store"
)

func lab(args []string, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: ok-control-plane lab hitl-executor|hotl-executor|reader|witness|keygen [flags]")
		return 2
	}
	if args[0] == "keygen" {
		if len(args) != 2 {
			fmt.Fprintln(stderr, "usage: ok-control-plane lab keygen DIR")
			return 2
		}
		if err := keygen(args[1]); err != nil {
			fmt.Fprintf(stderr, "FAIL: %v\n", err)
			return 1
		}
		return 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	var err error
	switch args[0] {
	case "hitl-executor":
		err = executor(ctx, "hitl", args[1:], stderr)
	case "hotl-executor":
		err = executor(ctx, "hotl", args[1:], stderr)
	case "reader":
		err = readOnly(ctx, args[1:], stderr)
	case "witness":
		err = witness(ctx, args[1:], stderr)
	default:
		fmt.Fprintln(stderr, "usage: ok-control-plane lab hitl-executor|hotl-executor|reader|witness|keygen [flags]")
		return 2
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintf(stderr, "FAIL: %v\n", err)
		return 1
	}
	return 0
}

// readKey reads a shared bearer key (at least 32 bytes after trimming).
func readKey(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	k := strings.TrimSpace(string(data))
	if len(k) < 32 {
		return "", fmt.Errorf("%s: key shorter than 32 bytes", path)
	}
	return k, nil
}

func pemBlock(path, want string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	b, rest := pem.Decode(data)
	if b == nil || b.Type != want || len(strings.TrimSpace(string(rest))) != 0 {
		return nil, fmt.Errorf("%s: expected one %s PEM block", path, want)
	}
	return b.Bytes, nil
}

// privateKey reads an Ed25519 PKCS#8 key (openssl genpkey -algorithm ed25519).
func privateKey(path string) (ed25519.PrivateKey, error) {
	der, err := pemBlock(path, "PRIVATE KEY")
	if err != nil {
		return nil, err
	}
	k, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	ed, ok := k.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%s: not an Ed25519 key", path)
	}
	return ed, nil
}

// publicKey reads an Ed25519 PKIX public key (openssl pkey -pubout).
func publicKey(path string) (ed25519.PublicKey, error) {
	der, err := pemBlock(path, "PUBLIC KEY")
	if err != nil {
		return nil, err
	}
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	ed, ok := k.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("%s: not an Ed25519 key", path)
	}
	return ed, nil
}

// keygen writes the witness signing key pair and the audit signing key as PEM
// files into dir. It never overwrites a file.
func keygen(dir string) error {
	write := func(name, typ string, der []byte, mode os.FileMode) error {
		f, err := os.OpenFile(dir+"/"+name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		if err := pem.Encode(f, &pem.Block{Type: typ, Bytes: der}); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
	witnessPub, witnessKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	_, auditKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	for _, k := range []struct {
		name string
		key  ed25519.PrivateKey
	}{{"witness.key", witnessKey}, {"audit.key", auditKey}} {
		der, err := x509.MarshalPKCS8PrivateKey(k.key)
		if err != nil {
			return err
		}
		if err := write(k.name, "PRIVATE KEY", der, 0o600); err != nil {
			return err
		}
	}
	der, err := x509.MarshalPKIXPublicKey(witnessPub)
	if err != nil {
		return err
	}
	return write("witness.pub", "PUBLIC KEY", der, 0o644)
}

func serve(ctx context.Context, addr string, h http.Handler) error {
	s := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second,
		WriteTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	errc := make(chan error, 1)
	go func() { errc <- s.ListenAndServe() }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.Shutdown(shut)
		return ctx.Err()
	}
}

func readOnly(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("lab reader", flag.ContinueOnError)
	fs.SetOutput(stderr)
	keyPath := fs.String("client-key", "/keys/reader-client", "executor bearer key")
	if err := fs.Parse(args); err != nil {
		return err
	}
	key, err := readKey(*keyPath)
	if err != nil {
		return err
	}
	cfg, err := rest.InClusterConfig()
	if err != nil {
		return err
	}
	reader, err := kube.NewReader(cfg)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle(remote.ReadPath, remote.ReaderHandler(reader, key, "kagent-lab"))
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	return serve(ctx, ":8082", mux)
}

func witness(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("lab witness", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("listen", ":8081", "address of the observe endpoint")
	keyFile := fs.String("signing-key", "/keys/witness.key", "Ed25519 PKCS#8 PEM signing key")
	keyID := fs.String("key-id", "lab-verifier-1", "key ID named in signatures")
	clientKey := fs.String("client-key", "/keys/witness-client", "bearer key of the executor")
	operatorKey := fs.String("operator-key", "/keys/operator", "bearer key of the operator's ad hoc /observe on 127.0.0.1:9090")
	fixture := fs.String("fixture-image", os.Getenv("LAB_FIXTURE_IMAGE"), "image of the disposable repair fixture (demo fault marker)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	operator, err := readKey(*operatorKey)
	if err != nil {
		return err
	}
	key, err := privateKey(*keyFile)
	if err != nil {
		return err
	}
	bearer, err := readKey(*clientKey)
	if err != nil {
		return err
	}
	cfg, err := rest.InClusterConfig()
	if err != nil {
		return err
	}
	w, err := kube.NewWitness(ctx, cfg, kube.WitnessConfig{Key: key, KeyID: *keyID})
	if err != nil {
		return err
	}
	reader, err := kube.NewReader(cfg)
	if err != nil {
		return err
	}
	log.Printf("witness %s for cluster %s, key %s, listening on %s", w.Identity(), w.ClusterUID(), *keyID, *addr)
	mux := http.NewServeMux()
	mux.Handle(remote.ObservePath, remote.WitnessHandler(w, bearer))
	mux.HandleFunc("/health", func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write([]byte("ok")) })
	errc := make(chan error, 2)
	change := (&labcompat.Observer{Live: reader, Identity: w.Identity()}).Handler(operator)
	repair := (&labcompat.RepairObserver{Live: reader, Identity: w.Identity(), ClusterUID: w.ClusterUID(), FixtureImage: *fixture}).Handler(operator)
	go func() {
		// The operator's unsigned ad hoc reads: POST /observe (HITL change),
		// GET /observe?deployment= (repair).
		errc <- serve(ctx, "127.0.0.1:9090", http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				repair.ServeHTTP(rw, r)
				return
			}
			change.ServeHTTP(rw, r)
		}))
	}()
	go func() { errc <- serve(ctx, *addr, mux) }()
	return <-errc
}

// executor runs one lab tier on the engine: "hitl" (lab-executor) or "hotl"
// (lab-repair-executor, D11: the detector loop repairs, the agent only reads).
func executor(ctx context.Context, tier string, args []string, stderr io.Writer) error {
	sa, verifier, readerName, keyNames := "lab-executor", "lab-verifier", "lab-reader", []string{"client", "operator", "diagnose", "witness-client", "reader-client"}
	if tier == "hotl" {
		sa, verifier, readerName, keyNames = "lab-repair-executor", "lab-repair-verifier", "lab-repair-reader", []string{"client", "operator", "witness-client", "reader-client"}
	}
	fs := flag.NewFlagSet("lab "+tier+"-executor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	db := fs.String("db", "/state/control-plane.db", "SQLite ledger")
	coordPath := fs.String("coordination", "/coordination/targets.db", "shared target coordination database")
	policyFile := fs.String("policy", "/policy/policy.yaml", "CapabilityPolicy")
	cpNamespaces := fs.String("control-plane-namespaces", "kagent-execution,kagent", "namespaces the control plane runs in")
	keys := fs.String("keys", "/keys", "directory with "+strings.Join(keyNames, ", ")+", witness.pub, audit.key")
	identity := fs.String("identity", "system:serviceaccount:kagent-execution:"+sa, "executor identity recorded on operations")
	witnessURL := fs.String("witness-url", "http://"+verifier+".kagent-execution.svc:8081", "witness base URL")
	witnessIdentity := fs.String("witness-identity", "system:serviceaccount:kagent-execution:"+verifier, "identity the witness signs for")
	witnessKeyID := fs.String("witness-key-id", verifier+"-1", "witness key ID")
	readerURL := fs.String("reader-url", "http://"+readerName+".kagent-execution.svc:8082", "read-only Kubernetes reader")
	diagnoseURL := fs.String("diagnose-url", "http://lab-reader.kagent-execution.svc:8090/diagnose", "read-only diagnostic endpoint (hitl)")
	fixture := fs.String("fixture-image", os.Getenv("LAB_FIXTURE_IMAGE"), "image of the disposable repair fixture (hotl)")
	every := fs.Duration("interval", 5*time.Second, "detector and verifier interval (hotl)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cluster := os.Getenv("LAB_CLUSTER_UID")
	holder := os.Getenv("HOSTNAME")
	if cluster == "" || holder == "" {
		return errors.New("LAB_CLUSTER_UID and HOSTNAME are required")
	}
	k := func(name string) string { return *keys + "/" + name }
	var bearer = map[string]string{}
	for _, name := range keyNames {
		v, err := readKey(k(name))
		if err != nil {
			return err
		}
		bearer[name] = v
	}
	witnessPub, err := publicKey(k("witness.pub"))
	if err != nil {
		return err
	}
	auditKey, err := privateKey(k("audit.key"))
	if err != nil {
		return err
	}
	raw, err := readLimited(*policyFile)
	if err != nil {
		return err
	}
	pol, err := policy.Load(raw, policy.Runtime{ControlPlaneNamespaces: strings.Split(*cpNamespaces, ",")})
	if err != nil {
		return fmt.Errorf("policy refused: %w", err)
	}
	ledger, err := store.Open(ctx, store.Options{Path: *db, AuditKey: auditKey, AuditKeyID: "lab-executor-audit"})
	if err != nil {
		return err
	}
	var st store.Store = ledger
	defer func() { _ = st.Close() }()
	if b, bound, err := ledger.Cluster(ctx); err != nil {
		return err
	} else if !bound {
		if err := ledger.BindCluster(ctx, pol.Spec.Cluster.Name, cluster); err != nil {
			return err
		}
	} else if b.UID != cluster {
		return fmt.Errorf("ledger is bound to cluster %s, not %s", b.UID, cluster)
	}
	coordinated, err := ledger.Coordinate(ctx, *coordPath, cluster, tier)
	if err != nil {
		return err
	}
	st = coordinated
	cfg, err := rest.InClusterConfig()
	if err != nil {
		return err
	}
	reader := remote.NewReader(*readerURL, bearer["reader-client"])
	writer, err := kube.NewWriter(cfg)
	if err != nil {
		return err
	}
	e, err := engine.New(engine.Config{Store: st, Policy: pol, Live: reader, Writer: writer,
		Witness:     remote.NewWitness(*witnessURL, bearer["witness-client"]),
		WitnessKeys: map[string]engine.WitnessKey{*witnessKeyID: {Identity: *witnessIdentity, Key: witnessPub}},
		ClusterUID:  cluster, Executor: *identity, Profile: tier, Holder: holder})
	if err != nil {
		return err
	}
	if err := e.ActivatePolicy(ctx, "lab-install"); err != nil {
		return err
	}
	const leaseTTL = 30 * time.Second
	if ok, err := st.AcquireLease(ctx, tier, holder, leaseTTL); err != nil || !ok {
		return fmt.Errorf("executor lease for %s not acquired (held elsewhere?): %v", tier, err)
	}
	recovered, err := e.Start(ctx)
	if err != nil {
		return err
	}
	for _, op := range recovered {
		log.Printf("crash recovery: operation %s is UNKNOWN and blocks its target until reconciled", op.ID)
	}
	var admin, agent http.Handler
	var loop func(context.Context)
	if tier == "hotl" {
		h := &labcompat.HOTL{Engine: e, Store: st, Executor: *identity, Cluster: cluster, Operator: labcompat.RepairOperatorPrincipal(),
			Observer: &labcompat.RepairObserver{Live: reader, Identity: *identity, ClusterUID: cluster, FixtureImage: *fixture}}
		admin, agent = h.Admin(bearer["operator"]), h.Handler(bearer["client"])
		loop = func(ctx context.Context) { h.Loop(ctx, *every, log.Printf) }
	} else {
		h := &labcompat.HITL{Engine: e, Store: st, Diagnoser: labcompat.NewRemoteDiagnoser(*diagnoseURL, bearer["diagnose"]),
			ResourceReader: reader, Cluster: cluster, Agent: labcompat.AgentPrincipal(), Operator: labcompat.OperatorPrincipal()}
		admin, agent = h.Admin(bearer["operator"]), h.Handler(bearer["client"], bearer["diagnose"])
		loop = func(ctx context.Context) { h.Verifier(ctx, 3*time.Second, log.Printf) }
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errc := make(chan error, 3)
	go func() {
		t := time.NewTicker(leaseTTL / 3)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if ok, err := st.RenewLease(ctx, tier, holder, leaseTTL); err != nil || !ok {
					errc <- fmt.Errorf("executor lease lost: %v", err)
					return
				}
			}
		}
	}()
	go loop(ctx)
	go func() { errc <- serve(ctx, "127.0.0.1:9090", admin) }()
	go func() { errc <- serve(ctx, ":8080", agent) }()
	log.Printf("%s executor %s on the engine: cluster %s, policy %s", tier, *identity, cluster, pol.Digest())
	err = <-errc
	cancel()
	_ = st.ReleaseLease(context.Background(), tier, holder)
	return err
}
