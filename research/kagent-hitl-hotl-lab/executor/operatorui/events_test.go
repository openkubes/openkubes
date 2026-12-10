package operatorui

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEventStreamOrigin(t *testing.T) {
	ui := newTestUI(t)
	ui.connect(t)
	for _, test := range []struct {
		name, origin, site string
		auth               bool
		status             int
	}{
		{"missing cookie", "", "same-origin", false, 401},
		{"foreign origin", "http://localhost:40821", "same-site", true, 403},
		{"native iframe", "", "same-site", true, 403},
		{"missing fetch site", "", "", true, 403},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel() // A guard mutation must fail without waiting for a stream.
			r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8086/api/events", nil).WithContext(ctx)
			r.Header.Set("Origin", test.origin)
			r.Header.Set("Sec-Fetch-Site", test.site)
			if test.auth {
				r.AddCookie(ui.cookie)
			}
			w := httptest.NewRecorder()
			ui.s.Handler().ServeHTTP(w, r)
			if w.Code != test.status {
				t.Fatalf("untrusted event stream accepted: %d want %d", w.Code, test.status)
			}
		})
	}
}

func TestEventStreamSnapshotsAndReconnect(t *testing.T) {
	ui := newTestUI(t)
	ui.connect(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go ui.s.RunEvents(ctx)
	server := httptest.NewServer(ui.s.Handler())
	defer server.Close()
	for range 2 {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/events", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "127.0.0.1:8086"
		req.AddCookie(ui.cookie)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		response, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(response.Body)
		if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream" ||
			response.Header.Get("Cache-Control") != "no-store" ||
			!scanner.Scan() || scanner.Text() != "event: snapshot" ||
			!scanner.Scan() || !strings.Contains(scanner.Text(), `"state":{"observed":true}`) {
			response.Body.Close()
			t.Fatalf("invalid event stream: %d %q %v", response.StatusCode, scanner.Text(), scanner.Err())
		}
		response.Body.Close()
	}
}
