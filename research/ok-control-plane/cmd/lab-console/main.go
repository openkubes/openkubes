package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"openkubes.org/research/ok-control-plane/internal/labconsole"
	"openkubes.org/research/ok236/executor/operatorui"
)

func main() {
	lab := flag.String("lab", "", "owned lab directory")
	port := flag.Int("port", 8086, "operator loopback port")
	flag.Parse()
	if *port < 1025 || *port > 65535 || *lab == "" {
		panic("invalid local console configuration")
	}
	runtimeDir := filepath.Join(*lab, ".runtime")
	dir := filepath.Join(runtimeDir, "operator-ui")
	if e := os.MkdirAll(dir, 0700); e != nil {
		panic(e)
	}
	for _, privateDir := range []string{runtimeDir, dir} {
		info, e := os.Lstat(privateDir)
		if e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			panic("unsafe operator directory")
		}
	}
	listener, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if e != nil {
		panic(e)
	}
	defer listener.Close()

	// A host-only socket allows a second terminal to close this exact console.
	// Use a relative path to fit the Unix socket limit on macOS.
	wd, e := os.Getwd()
	if e != nil {
		panic(e)
	}
	controlPath, e := filepath.Rel(wd, filepath.Join(runtimeDir, "ui.sock"))
	if e != nil {
		panic(e)
	}
	control, e := listenControl(controlPath)
	if e != nil {
		panic(e)
	}
	defer control.Close()
	stop := make(chan struct{}, 1)
	controlServer := &http.Server{ReadHeaderTimeout: 3 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/shutdown" {
			http.NotFound(w, r)
			return
		}
		select {
		case stop <- struct{}{}:
		default:
		}
		w.WriteHeader(http.StatusAccepted)
	})}
	defer controlServer.Close()

	origin := fmt.Sprintf("http://127.0.0.1:%d", *port)
	key, e := loadLocalKey(filepath.Join(dir, "connect.key"))
	if e != nil {
		panic(e)
	}
	ctxOps, cancelOps := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelOps()
	operations, e := operatorui.NewOperations(*lab)
	if e != nil {
		panic(e)
	}
	backend, e := labconsole.New(*lab)
	if e != nil {
		panic(e)
	}
	fmt.Println("Waiting for the owned kagent controller and UI to become reachable…")
	native, closeTunnel, e := backend.OpenUI(ctxOps)
	if e != nil {
		panic(e)
	}
	defer closeTunnel()
	native = strings.Replace(native, "127.0.0.1", "localhost", 1)
	ui, e := operatorui.New(operatorui.Config{Origin: origin, NativeOrigin: native, LocalKey: key, Backend: backend, Operations: operations})

	if e != nil {
		panic(e)
	}
	go operations.Run(ctxOps, backend, backend)
	go ui.RunEvents(ctxOps)
	// A fragment keeps the key out of HTTP requests and referrer logs.
	if e = writePrivateFile(dir, "connect.url", origin+"/#connect="+key+"\n"); e != nil {
		panic(e)
	}
	fmt.Printf("Operator console: %s\nNew browser? Open the private .runtime/operator-ui/connect.url once, or run make local-open.\n", origin)
	srv := &http.Server{Handler: ui.Handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	serveResult := make(chan error, 2)
	go func() { serveResult <- srv.Serve(listener) }()
	go func() { serveResult <- controlServer.Serve(control) }()
	select {
	case <-ctxOps.Done():
	case <-stop:
	case err := <-serveResult:
		if err != http.ErrServerClosed {
			panic(err)
		}
	}
	cancelOps()
	// Stop accepting decisions and drain active requests before revoking HOTL.
	drain, cancelDrain := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancelDrain()
	if err := srv.Shutdown(drain); err != nil {
		fmt.Fprintln(os.Stderr, "Console requests did not drain:", err)
		_ = srv.Close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if _, err := backend.Run(ctx, operatorui.Command{Action: "stop"}); err != nil {
		fmt.Fprintln(os.Stderr, "Durable repair stop was not confirmed; inspect the bounded mandate.")
	}
}

func loadLocalKey(path string) (string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		key := operatorui.Token()
		return key, writePrivateFile(filepath.Dir(path), filepath.Base(path), key)
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() != 64 {
		return "", fmt.Errorf("unsafe local connection key file")
	}
	b, err := os.ReadFile(path)
	return string(b), err
}

func writePrivateFile(dir, name, content string) error {
	f, err := os.CreateTemp(dir, ".connect-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.WriteString(content)
	if err = errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}

func listenControl(path string) (net.Listener, error) {
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("console control path is not a socket")
		}
		conn, err := net.DialTimeout("unix", path, time.Second)
		if err == nil {
			_ = conn.Close()
			return nil, fmt.Errorf("a console is already running in this checkout")
		}
		if !errors.Is(err, syscall.ECONNREFUSED) {
			return nil, err
		}
		if err = os.Remove(path); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return net.Listen("unix", path)
}
