package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"openkubes.org/research/ok236/executor/operatorui"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	lab := flag.String("lab", "", "owned lab directory")
	port := flag.Int("port", 8086, "operator loopback port")
	native := flag.String("native", "", "separate native localhost origin")
	flag.Parse()
	if *port < 1025 || *port > 65535 || *lab == "" {
		panic("invalid local console configuration")
	}
	dir := filepath.Join(*lab, ".runtime", "operator-ui")
	if e := os.MkdirAll(dir, 0700); e != nil {
		panic(e)
	}
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 {
		panic("unsafe operator directory")
	}
	token := operatorui.Token()
	origin := fmt.Sprintf("http://127.0.0.1:%d", *port)
	// A one-time fragment avoids query/referrer/server-log credential disclosure.
	link := origin + "/#pair=" + token
	f, e := os.OpenFile(filepath.Join(dir, "connect-"+token[:12]+".url"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		panic(e)
	}
	_, e = f.WriteString(link + "\n")
	_ = f.Close()
	if e != nil {
		panic(e)
	}
	backend := &operatorui.MakeBackend{Lab: *lab}
	ui, e := operatorui.New(operatorui.Config{Origin: origin, NativeOrigin: *native, PairToken: token, Backend: backend})
	if e != nil {
		panic(e)
	}
	listener, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if e != nil {
		panic(e)
	}
	fmt.Printf("Operator console: %s\nOne-time local connection link is in .runtime/operator-ui/connect-%s.url\n", origin, token[:12])
	srv := &http.Server{Handler: ui.Handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		_, err := backend.Run(ctx, operatorui.Command{Action: "stop"})
		if err != nil {
			fmt.Fprintln(os.Stderr, "Durable repair stop was not confirmed; inspect the bounded mandate.")
		}
		_ = srv.Shutdown(ctx)
	}()
	if e = srv.Serve(listener); e != nil && e != http.ErrServerClosed {
		panic(e)
	}
}
