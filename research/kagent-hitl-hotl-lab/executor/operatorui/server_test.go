package operatorui

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeBackend struct {
	mu    sync.Mutex
	calls []Command
}

func (b *fakeBackend) Run(_ context.Context, c Command) (json.RawMessage, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calls = append(b.calls, c)
	return json.RawMessage(`{"observed":true}`), nil
}

type testUI struct {
	s      *Server
	b      *fakeBackend
	cookie *http.Cookie
	csrf   string
	now    *time.Time
}

func newTestUI(t *testing.T) *testUI {
	t.Helper()
	now := time.Now()
	b := &fakeBackend{}
	s, e := New(Config{Origin: "http://127.0.0.1:8086", NativeOrigin: "http://localhost:40821", PairToken: strings.Repeat("a", 64), Backend: b, Now: func() time.Time { return now }})
	if e != nil {
		t.Fatal(e)
	}
	return &testUI{s: s, b: b, now: &now}
}
func (u *testUI) do(method, path, body, origin, csrf string, auth bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1:8086"+path, strings.NewReader(body))
	r.Host = "127.0.0.1:8086"
	if method == "POST" {
		r.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if csrf != "" {
		r.Header.Set("X-Operator-CSRF", csrf)
	}
	if auth && u.cookie != nil {
		r.AddCookie(u.cookie)
	}
	w := httptest.NewRecorder()
	u.s.Handler().ServeHTTP(w, r)
	return w
}
func (u *testUI) pair(t *testing.T) {
	t.Helper()
	w := u.do("POST", "/api/pair", `{"token":"`+strings.Repeat("a", 64)+`"}`, "http://127.0.0.1:8086", "", false)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	u.cookie = w.Result().Cookies()[0]
	var v struct {
		CSRF string `json:"csrf"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	u.csrf = v.CSRF
}
func TestPairingIsSingleUseAndCookieIsIsolated(t *testing.T) {
	u := newTestUI(t)
	u.pair(t)
	if !u.cookie.HttpOnly || u.cookie.SameSite != http.SameSiteStrictMode || u.cookie.Domain != "" || u.cookie.MaxAge > 1800 {
		t.Fatal("operator cookie scope weakened")
	}
	if len(u.csrf) != 64 {
		t.Fatal("missing unpredictable CSRF")
	}
	if w := u.do("POST", "/api/pair", `{"token":"`+strings.Repeat("a", 64)+`"}`, "http://127.0.0.1:8086", "", false); w.Code != 401 {
		t.Fatal("pairing link reused")
	}
	*u.now = u.now.Add(31 * time.Minute)
	if w := u.do("GET", "/api/state", "", "", u.csrf, true); w.Code != 401 {
		t.Fatal("expired operator session accepted")
	}
}
func TestNativeAgentOriginAndForgedActionsCannotAuthorize(t *testing.T) {
	u := newTestUI(t)
	u.pair(t)
	body := `{"action":"grant","ttl_seconds":600,"max_uses":2,"min_interval_seconds":60}`
	cases := []struct {
		name, origin, csrf string
		auth               bool
		status             int
	}{{"native iframe", "http://localhost:40821", u.csrf, true, 403}, {"foreign site", "https://evil.invalid", u.csrf, true, 403}, {"no origin", "", u.csrf, true, 403}, {"no CSRF", "http://127.0.0.1:8086", "", true, 403}, {"no cookie", "http://127.0.0.1:8086", u.csrf, false, 401}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := u.do("POST", "/api/action", body, c.origin, c.csrf, c.auth)
			if w.Code != c.status {
				t.Fatalf("untrusted operator request accepted: %s %d", c.name, w.Code)
			}
			if w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal("cross-origin authority exposed")
			}
		})
	}
	if len(u.b.calls) != 0 {
		t.Fatal("untrusted request reached authority backend")
	}
	w := u.do("POST", "/api/action", body, "http://127.0.0.1:8086", u.csrf, true)
	if w.Code != 200 || len(u.b.calls) != 1 {
		t.Fatalf("valid human grant did not reach independent backend: %d", w.Code)
	}
}
func TestOperatorHostAndFramingBoundary(t *testing.T) {
	u := newTestUI(t)
	r := httptest.NewRequest("GET", "http://evil.invalid/", nil)
	w := httptest.NewRecorder()
	u.s.Handler().ServeHTTP(w, r)
	if w.Code != 421 {
		t.Fatal("DNS-rebound host accepted")
	}
	w = u.do("GET", "/", "", "", "", false)
	if w.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatal("operator console can be framed")
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-src http://localhost:40821") {
		t.Fatal("native iframe origin not pinned")
	}
	if _, e := New(Config{Origin: "http://127.0.0.1:8086", NativeOrigin: "http://127.0.0.1:8087", PairToken: strings.Repeat("a", 64), Backend: u.b}); e == nil {
		t.Fatal("native iframe shares operator cookie host")
	}
}
func TestMandateLimitsAndTypedCommandsCannotWiden(t *testing.T) {
	u := newTestUI(t)
	u.pair(t)
	for _, body := range []string{`{"action":"grant","ttl_seconds":601,"max_uses":2,"min_interval_seconds":60}`, `{"action":"grant","ttl_seconds":600,"max_uses":3,"min_interval_seconds":60}`, `{"action":"grant","ttl_seconds":600,"max_uses":2,"min_interval_seconds":59}`, `{"action":"grant","ttl_seconds":600,"max_uses":2,"min_interval_seconds":61}`, `{"action":"stop","namespace":"default"}`, `{"action":"stop","action":"stop"}`, `{"action":"approve","proposal_id":"wrong","digest":"wrong"}`, `{"action":"exec","command":"touch /tmp/escaped"}`, `{"action":"stop"} {"action":"grant"}`, `{"action":"reject","proposal_id":"` + strings.Repeat("a", 32) + `","digest":"` + strings.Repeat("b", 64) + `","reason":""}`} {
		w := u.do("POST", "/api/action", body, "http://127.0.0.1:8086", u.csrf, true)
		if w.Code != 400 {
			t.Fatalf("out-of-scope console command accepted: %s %d", body, w.Code)
		}
	}
	if len(u.b.calls) != 0 {
		t.Fatal("invalid console command reached backend")
	}
}
func TestLockRevokesBeforeSessionRemoval(t *testing.T) {
	u := newTestUI(t)
	u.pair(t)
	w := u.do("POST", "/api/lock", `{}`, "http://127.0.0.1:8086", u.csrf, true)
	if w.Code != 200 || len(u.b.calls) != 1 || u.b.calls[0].Action != "stop" {
		t.Fatal("lock skipped durable stop")
	}
	w = u.do("GET", "/api/state", "", "", u.csrf, true)
	if w.Code != 401 {
		t.Fatal("locked operator session remained usable")
	}
}
func TestPrivateJSONProtocolNeverInterpolatesReasonIntoMake(t *testing.T) {
	lab := t.TempDir()
	if e := os.Mkdir(filepath.Join(lab, ".runtime"), 0700); e != nil {
		t.Fatal(e)
	}
	bin := t.TempDir()
	canary := filepath.Join(lab, "escaped")
	script := `#!/bin/sh
set -eu
[ "$1" = --no-print-directory ]
[ "$2" = operator-ui-action ]
id=${3#UI_REQUEST_ID=}
printf '%s\n' "$@" > arguments.txt
cp ".runtime/operator-ui/request-$id.json" ".runtime/operator-ui/response-$id.json"
`
	if e := os.WriteFile(filepath.Join(bin, "make"), []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	backend := &MakeBackend{Lab: lab}
	reason := "Literal $(shell touch " + canary + ") and `touch " + canary + "`"
	raw, e := backend.Run(context.Background(), Command{Action: "reject", ProposalID: strings.Repeat("a", 32), Digest: strings.Repeat("b", 64), Reason: reason})
	if e != nil {
		t.Fatal(e)
	}
	var got Command
	_ = json.Unmarshal(raw, &got)
	if got.Reason != reason {
		t.Fatal("reason data changed")
	}
	args, _ := os.ReadFile(filepath.Join(lab, "arguments.txt"))
	if strings.Contains(string(args), "touch") || strings.Contains(string(args), "REASON=") {
		t.Fatal("untrusted text interpolated into make")
	}
	if _, e = os.Stat(canary); !os.IsNotExist(e) {
		t.Fatal("reason executed as host code")
	}
}
func TestStaticUIHasNoHTMLInjectionOrExecutorKeys(t *testing.T) {
	b, e := assets.ReadFile("web/app.js")
	if e != nil {
		t.Fatal(e)
	}
	text := string(b)
	for _, bad := range []string{"innerHTML", "insertAdjacentHTML", "document.write", "eval(", "/keys/operator", "repair-keys/operator"} {
		if strings.Contains(text, bad) {
			t.Fatal("untrusted content or authority key entered browser code: " + bad)
		}
	}
	u := newTestUI(t)
	w := u.do("GET", "/", "", "", "", false)
	raw, _ := io.ReadAll(w.Result().Body)
	if strings.Contains(string(raw), strings.Repeat("a", 64)) {
		t.Fatal("pairing secret leaked in public HTML")
	}
}
