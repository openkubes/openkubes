// Package operatorui serves a host-only human operator surface. Agent/model
// content is isolated in a different-origin native UI iframe, never trusted here.
package operatorui

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var assets embed.FS

type Command struct {
	Action     string `json:"action"`
	ProposalID string `json:"proposal_id,omitempty"`
	Digest     string `json:"digest,omitempty"`
	ApprovalID string `json:"approval_id,omitempty"`
	Reason     string `json:"reason,omitempty"`
	TTL        int    `json:"ttl_seconds,omitempty"`
	Uses       int    `json:"max_uses,omitempty"`
	Interval   int    `json:"min_interval_seconds,omitempty"`
}
type Backend interface {
	Run(context.Context, Command) (json.RawMessage, error)
}
type Config struct {
	Origin, NativeOrigin, PairToken string
	Backend                         Backend
	Now                             func() time.Time
}
type session struct {
	csrf    string
	expires time.Time
}
type Server struct {
	config   Config
	mu       sync.Mutex
	pairUsed bool
	sessions map[string]session
	handler  http.Handler
}

func Token() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func New(c Config) (*Server, error) {
	u, e := url.Parse(c.Origin)
	if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("operator origin must be fixed HTTP loopback")
	}
	n, e := url.Parse(c.NativeOrigin)
	if e != nil || n.Scheme != "http" || n.Hostname() != "localhost" || n.Port() == "" || n.Path != "" || n.User != nil || n.RawQuery != "" || n.Fragment != "" {
		return nil, fmt.Errorf("native iframe must use separate localhost origin")
	}
	if !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(c.PairToken) || c.Backend == nil {
		return nil, fmt.Errorf("missing local pairing/backend")
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	s := &Server{config: c, sessions: map[string]session{}}
	s.handler = http.HandlerFunc(s.serve)
	return s, nil
}
func (s *Server) Handler() http.Handler { return s.handler }
func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	send(w, status, map[string]string{"error": msg})
}
func (s *Server) headers(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-src "+s.config.NativeOrigin+"; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
}
func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.headers(w)
	if r.Host != strings.TrimPrefix(s.config.Origin, "http://") || r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-Host") != "" {
		fail(w, 421, "Unexpected operator host")
		return
	}
	if r.Method == "OPTIONS" {
		fail(w, 403, "Cross-origin access is disabled")
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		if r.Method != "GET" || r.URL.RawQuery != "" {
			fail(w, 405, "Unsupported request")
			return
		}
		path := map[string]string{"/": "web/index.html", "/app.js": "web/app.js", "/app.css": "web/app.css"}[r.URL.Path]
		if path == "" {
			http.NotFound(w, r)
			return
		}
		b, e := assets.ReadFile(path)
		if e != nil {
			fail(w, 500, "Asset unavailable")
			return
		}
		content := map[string]string{"/": "text/html; charset=utf-8", "/app.js": "text/javascript; charset=utf-8", "/app.css": "text/css; charset=utf-8"}[r.URL.Path]
		w.Header().Set("Content-Type", content)
		_, _ = w.Write(b)
		return
	}
	if r.URL.RawQuery != "" || r.URL.EscapedPath() != r.URL.Path || strings.Contains(r.URL.Path, "//") {
		fail(w, 400, "Unsupported API path")
		return
	}
	origin := r.Header.Get("Origin")
	site := r.Header.Get("Sec-Fetch-Site")
	if (origin != "" && origin != s.config.Origin) || (site != "" && site != "same-origin" && site != "none") {
		fail(w, 403, "Operator origin required")
		return
	}
	if r.Method == "POST" {
		typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if origin != s.config.Origin || err != nil || typ != "application/json" {
			fail(w, 403, "Same-origin JSON required")
			return
		}
	}
	if r.URL.Path == "/api/pair" && r.Method == "POST" {
		s.pair(w, r)
		return
	}
	cookie, e := r.Cookie("ok236_operator")
	s.mu.Lock()
	sess, ok := s.sessions[cookieValue(cookie)]
	s.mu.Unlock()
	if e != nil || !ok || !s.config.Now().Before(sess.expires) {
		fail(w, 401, "Connect the local operator session first")
		return
	}
	if r.URL.Path == "/api/session" && r.Method == "GET" {
		send(w, 200, map[string]any{"csrf": sess.csrf, "expires_at": sess.expires, "native_origin": s.config.NativeOrigin})
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Operator-CSRF")), []byte(sess.csrf)) != 1 {
		fail(w, 403, "Operator CSRF token required")
		return
	}
	switch {
	case r.URL.Path == "/api/state" && r.Method == "GET":
		data, err := s.config.Backend.Run(r.Context(), Command{Action: "snapshot"})
		s.result(w, data, err)
	case r.URL.Path == "/api/action" && r.Method == "POST":
		var cmd Command
		keys, err := decode(r.Body, &cmd)
		if err != nil || validate(cmd, keys) != nil {
			fail(w, 400, "Invalid or out-of-scope operator action")
			return
		}
		data, err := s.config.Backend.Run(r.Context(), cmd)
		s.result(w, data, err)
	case r.URL.Path == "/api/lock" && r.Method == "POST":
		// Revoke authority before ending the operator session. Failure stays visible.
		_, err := s.config.Backend.Run(r.Context(), Command{Action: "stop"})
		if err != nil {
			s.result(w, nil, err)
			return
		}
		s.mu.Lock()
		delete(s.sessions, cookie.Value)
		s.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "ok236_operator", Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		send(w, 200, map[string]bool{"locked": true})
	default:
		fail(w, 404, "Unknown operator route")
	}
}
func cookieValue(c *http.Cookie) string {
	if c == nil {
		return ""
	}
	return c.Value
}
func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Token string `json:"token"`
	}
	keys, err := decode(r.Body, &v)
	if err != nil || len(keys) != 1 || !keys["token"] {
		fail(w, 400, "Invalid pairing request")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pairUsed || subtle.ConstantTimeCompare([]byte(v.Token), []byte(s.config.PairToken)) != 1 {
		fail(w, 401, "Invalid or already used local pairing link")
		return
	}
	s.pairUsed = true
	token := Token()
	sess := session{Token(), s.config.Now().Add(30 * time.Minute)}
	s.sessions[token] = sess
	http.SetCookie(w, &http.Cookie{Name: "ok236_operator", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 1800})
	send(w, 200, map[string]any{"csrf": sess.csrf, "expires_at": sess.expires, "native_origin": s.config.NativeOrigin})
}
func (s *Server) result(w http.ResponseWriter, b json.RawMessage, e error) {
	if e != nil {
		fail(w, 409, "Action not confirmed. Refresh authoritative state before proceeding; do not retry an uncertain mutation.")
		return
	}
	send(w, 200, b)
}

// Reject duplicates as well as unknown fields; all command data travels through
// a private JSON file, never through make's recursively expanded variables.
func decode(r io.Reader, v any) (map[string]bool, error) {
	b, e := io.ReadAll(io.LimitReader(r, 8193))
	if e != nil || len(b) > 8192 {
		return nil, fmt.Errorf("body limit")
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("object required")
	}
	keys := map[string]bool{}
	for d.More() {
		t, e = d.Token()
		key, ok := t.(string)
		if e != nil || !ok || keys[key] {
			return nil, fmt.Errorf("duplicate key")
		}
		keys[key] = true
		var raw json.RawMessage
		if e = d.Decode(&raw); e != nil {
			return nil, e
		}
	}
	if _, e = d.Token(); e != nil {
		return nil, e
	}
	if _, e = d.Token(); e != io.EOF {
		return nil, fmt.Errorf("trailing JSON")
	}
	d = json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	e = d.Decode(v)
	return keys, e
}

var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func validate(c Command, keys map[string]bool) error {
	allowed := map[string]bool{"action": true}
	add := func(names ...string) {
		for _, n := range names {
			allowed[n] = true
		}
	}
	switch c.Action {
	case "approve", "reject", "proof_hitl":
		add("proposal_id", "digest")
		if !idPattern.MatchString(c.ProposalID) || !digestPattern.MatchString(c.Digest) {
			return fmt.Errorf("binding")
		}
		if c.Action == "reject" {
			add("reason")
			if strings.TrimSpace(c.Reason) == "" || len(c.Reason) > 512 || strings.ContainsRune(c.Reason, 0) {
				return fmt.Errorf("reason")
			}
		}
	case "revoke_approval":
		add("approval_id")
		if !idPattern.MatchString(c.ApprovalID) {
			return fmt.Errorf("approval")
		}
	case "grant":
		add("ttl_seconds", "max_uses", "min_interval_seconds")
		if c.TTL < 1 || c.TTL > 600 || c.Uses < 1 || c.Uses > 2 || c.Interval != 60 {
			return fmt.Errorf("mandate limits")
		}
	case "start", "stop", "fault", "tick", "baseline_scale", "baseline_ingress", "proof_repair", "proof_revocation":
	default:
		return fmt.Errorf("unsupported action")
	}
	for k := range keys {
		if !allowed[k] {
			return fmt.Errorf("unexpected field")
		}
	}
	return nil
}
