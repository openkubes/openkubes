package operatorui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

type events struct {
	mu     sync.Mutex
	latest []byte
	update chan struct{}
	wake   chan struct{}
	active atomic.Int32
	done   chan struct{}
}

func (e *events) refresh() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// RunEvents samples once for all connected browsers. Reconnects receive the
// latest full snapshot, so a slow browser never queues obsolete updates.
func (s *Server) RunEvents(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	e := &s.events
	defer close(e.done)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-e.wake:
		}
		if e.active.Load() == 0 {
			continue
		}
		read, cancel := context.WithTimeout(ctx, 12*time.Second)
		state, err := s.config.Backend.Run(read, Command{Action: "snapshot"})
		cancel()
		var view struct {
			State      json.RawMessage `json:"state,omitempty"`
			Operations *OperationsView `json:"operations,omitempty"`
			Error      string          `json:"error,omitempty"`
		}
		if err == nil && json.Valid(state) {
			view.State = state
		} else {
			view.Error = "Operator state unavailable. Showing the last valid snapshot."
		}
		if s.config.Operations != nil {
			ops := s.config.Operations.Snapshot()
			view.Operations = &ops
		}
		data, err := json.Marshal(view)
		if err != nil {
			continue
		}
		e.mu.Lock()
		e.latest = data
		close(e.update)
		e.update = make(chan struct{})
		e.mu.Unlock()
	}
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request, token string) {
	if _, ok := w.(http.Flusher); !ok {
		fail(w, 503, "Event streaming unavailable")
		return
	}
	response := http.NewResponseController(w)
	write := func(format string, args ...any) bool {
		_ = response.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_, err := fmt.Fprintf(w, format, args...)
		flushed := err == nil && response.Flush() == nil
		_ = response.SetWriteDeadline(time.Time{})
		return flushed
	}
	w.Header().Set("Content-Type", "text/event-stream")
	e := &s.events
	e.active.Add(1)
	defer e.active.Add(-1)
	e.refresh()
	w.WriteHeader(http.StatusOK)
	if !write("") {
		return
	}
	heartbeat := time.NewTicker(10 * time.Second)
	defer heartbeat.Stop()
	var last <-chan struct{}
	for {
		s.mu.Lock()
		session, present := s.sessions[token]
		s.mu.Unlock()
		if !present || !s.config.Now().Before(session.expires) {
			write("event: expired\ndata: {}\n\n")
			return
		}
		e.mu.Lock()
		data, update := e.latest, e.update
		e.mu.Unlock()
		if update != last && len(data) > 0 {
			if !write("event: snapshot\ndata: %s\n\n", data) {
				return
			}
			last = update
		}
		select {
		case <-e.done:
			return
		case <-r.Context().Done():
			return
		case <-update:
		case <-heartbeat.C:
			if !write(": heartbeat\n\n") {
				return
			}
		}
	}
}
