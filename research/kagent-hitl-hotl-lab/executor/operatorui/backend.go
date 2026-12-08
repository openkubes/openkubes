package operatorui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// MakeBackend exposes only the fixed operator-ui-action target. Untrusted values
// are JSON data, not shell text or make variables. Calls serialize across tabs.
type MakeBackend struct {
	Lab string
	mu  sync.Mutex
}

func regularDir(p string) error {
	v, e := os.Lstat(p)
	if e != nil || !v.IsDir() || v.Mode()&os.ModeSymlink != 0 || v.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("private directory unavailable")
	}
	return nil
}
func (b *MakeBackend) Run(parent context.Context, c Command) (json.RawMessage, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	dir := filepath.Join(b.Lab, ".runtime", "operator-ui")
	if err := regularDir(filepath.Join(b.Lab, ".runtime")); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := regularDir(dir); err != nil {
		return nil, err
	}
	id := Token()[:32]
	request := filepath.Join(dir, "request-"+id+".json")
	response := filepath.Join(dir, "response-"+id+".json")
	if c.Action == "snapshot" || c.Action == "verify_incident" {
		defer os.Remove(request)
		defer os.Remove(response)
		defer os.Remove(filepath.Join(dir, "command-"+id+".log"))
	}
	data, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(request, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "make", "--no-print-directory", "operator-ui-action", "UI_REQUEST_ID="+id)
	cmd.Dir = b.Lab
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	log, err := os.OpenFile(filepath.Join(dir, "command-"+id+".log"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	defer log.Close()
	cmd.Stdout = log
	cmd.Stderr = log
	if err = cmd.Run(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(response)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() > 8<<20 {
		return nil, fmt.Errorf("invalid operator response")
	}
	data, err = os.ReadFile(response)
	if err != nil || !json.Valid(data) {
		return nil, fmt.Errorf("invalid operator result")
	}
	return data, nil
}
