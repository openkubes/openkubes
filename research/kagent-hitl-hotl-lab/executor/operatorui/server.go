// Package operatorui serves a host-only human operator surface. Agent/model
// content is isolated in a different-origin native UI iframe, never trusted here.
package operatorui

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var assets embed.FS

var deploymentNamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)

type Command struct {
	Tier           string `json:"tier,omitempty"`
	OperationID    string `json:"operation_id,omitempty"`
	AttestationID  string `json:"attestation_id,omitempty"`
	PayloadDigest  string `json:"payload_digest,omitempty"`
	Classification string `json:"classification,omitempty"`
	Note           string `json:"note,omitempty"`
	IncidentID     string `json:"incident_id,omitempty"`
	TargetUID      string `json:"target_uid,omitempty"`
	AllowRestore   bool   `json:"allow_restore,omitempty"`
	Prompt         string `json:"prompt,omitempty"`
	Deployment     string `json:"deployment,omitempty"`
	ResourceKind   string `json:"resource_kind,omitempty"`
	ResourceName   string `json:"resource_name,omitempty"`
	Replicas       *int   `json:"replicas,omitempty"`
	Binding        string `json:"binding,omitempty"`
	Action         string `json:"action"`
	ProposalID     string `json:"proposal_id,omitempty"`
	Digest         string `json:"digest,omitempty"`
	ApprovalID     string `json:"approval_id,omitempty"`
	MandateID      string `json:"mandate_id,omitempty"`
	Reason         string `json:"reason,omitempty"`
	TTL            int    `json:"ttl_seconds,omitempty"`
	Uses           int    `json:"max_uses,omitempty"`
	Interval       int    `json:"min_interval_seconds,omitempty"`
}

// ReconciliationRefusal is a bounded error from the executor's private API.
type ReconciliationRefusal string

func (r ReconciliationRefusal) Error() string { return string(r) }

type Backend interface {
	Run(context.Context, Command) (json.RawMessage, error)
}
type Config struct {
	Origin, NativeOrigin, LocalKey string
	Backend                        Backend
	Operations                     *Operations
	Now                            func() time.Time
}
type session struct {
	csrf    string
	expires time.Time
}
type Server struct {
	config   Config
	mu       sync.Mutex
	sessions map[string]session
	handler  http.Handler
	events   events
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
	if !digestPattern.MatchString(c.LocalKey) || c.Backend == nil {
		return nil, fmt.Errorf("missing local connection key/backend")
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	s := &Server{config: c, sessions: map[string]session{}}
	s.events.update = make(chan struct{})
	s.events.done = make(chan struct{})
	s.events.wake = make(chan struct{}, 1)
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
	if r.URL.Path == connectPath && r.Method == "POST" {
		s.connect(w, r)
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
	// EventSource cannot send a CSRF header. Require browser-provided
	// same-origin metadata in addition to the authenticated session cookie.
	if r.URL.Path == "/api/events" && r.Method == http.MethodGet {
		if site != "same-origin" {
			fail(w, 403, "Same-origin event stream required")
			return
		}
		s.stream(w, r, cookie.Value)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Operator-CSRF")), []byte(sess.csrf)) != 1 {
		fail(w, 403, "Operator CSRF token required")
		return
	}
	switch {
	case r.URL.Path == "/api/operations" && r.Method == "GET" && s.config.Operations != nil:
		send(w, 200, s.config.Operations.Snapshot())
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
		if cmd.Action == "review_incident" {
			incident, ok := s.config.Operations.review(cmd.IncidentID)
			if !ok {
				fail(w, 409, "Select an active incident with fresh Kubernetes evidence.")
				return
			}
			cmd.Action, cmd.Deployment, cmd.TargetUID = "ask_hitl", incident.Name, incident.UID
			cmd.Prompt = "Diagnose Deployment " + incident.Name + " in kagent-lab from current evidence. Propose a repair only for this Deployment. Prefer an observed healthy revision if the current rollout is failing."
		}
		data, err := s.config.Backend.Run(r.Context(), cmd)
		s.events.refresh()
		var refusal ReconciliationRefusal
		if errors.As(err, &refusal) {
			fail(w, http.StatusConflict, refusal.Error())
			return
		}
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
		setRememberCookie(w, "", -1)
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

const (
	connectPath    = "/api/connect"
	rememberCookie = "ok236_local_browser"
	rememberFor    = 30 * 24 * time.Hour
)

func setRememberCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: rememberCookie, Value: value, Path: connectPath,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}

func (s *Server) rememberSignature(payload string) string {
	mac := hmac.New(sha256.New, []byte(s.config.LocalKey))
	_, _ = io.WriteString(mac, "ok236-browser-v1:"+s.config.Origin+":"+payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Server) canReconnect(r *http.Request, now time.Time) bool {
	c, err := r.Cookie(rememberCookie)
	payload, sig, _ := strings.Cut(cookieValue(c), ".")
	expiry, nonce, _ := strings.Cut(payload, "-")
	until, parseErr := strconv.ParseInt(expiry, 10, 64)
	return err == nil && parseErr == nil && digestPattern.MatchString(nonce) &&
		now.Before(time.Unix(until, 0)) && hmac.Equal([]byte(sig), []byte(s.rememberSignature(payload)))
}

func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Key string `json:"key"`
	}
	keys, err := decode(r.Body, &v)
	if err != nil || len(keys) > 1 || (len(keys) == 1 && !keys["key"]) {
		fail(w, 400, "Invalid local connection request")
		return
	}
	now := s.config.Now()
	if keys["key"] {
		if subtle.ConstantTimeCompare([]byte(v.Key), []byte(s.config.LocalKey)) != 1 {
			fail(w, 401, "Invalid local connection link")
			return
		}
		payload := strconv.FormatInt(now.Add(rememberFor).Unix(), 10) + "-" + Token()
		setRememberCookie(w, payload+"."+s.rememberSignature(payload), int(rememberFor/time.Second))
	} else if !s.canReconnect(r, now) {
		fail(w, 401, "Open the private local connection link once in this browser")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for token, session := range s.sessions {
		if !now.Before(session.expires) {
			delete(s.sessions, token)
		}
	}
	previous, _ := r.Cookie("ok236_operator")
	delete(s.sessions, cookieValue(previous))
	token := Token()
	sess := session{Token(), now.Add(30 * time.Minute)}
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
	case "inspect_resource":
		add("resource_kind", "resource_name")
		if !deploymentNamePattern.MatchString(c.ResourceName) {
			return fmt.Errorf("resource name")
		}
		switch c.ResourceKind {
		case "ReplicaSet", "DaemonSet", "Service", "Ingress":
		default:
			return fmt.Errorf("unsupported diagnostic resource")
		}
	case "collect_reconciliation", "acknowledge_reconciliation":
		add("tier", "operation_id")
		if (c.Tier != "hitl" && c.Tier != "hotl") || !idPattern.MatchString(c.OperationID) {
			return fmt.Errorf("invalid reconciliation scope")
		}
		if c.Action == "acknowledge_reconciliation" {
			add("attestation_id", "payload_digest", "classification", "note")
			if !idPattern.MatchString(c.AttestationID) || !digestPattern.MatchString(c.PayloadDigest) ||
				strings.TrimSpace(c.Note) == "" || len(c.Note) > 2000 || strings.ContainsRune(c.Note, 0) {
				return fmt.Errorf("invalid reconciliation binding")
			}
			switch c.Classification {
			case "MATCHES_INTENDED", "MATCHES_BEFORE", "DIVERGED", "TARGET_GONE":
			default:
				return fmt.Errorf("invalid reconciliation classification")
			}
		}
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
	case "revoke_mandate":
		add("mandate_id")
		if !idPattern.MatchString(c.MandateID) {
			return fmt.Errorf("mandate")
		}
	case "review_incident":
		add("incident_id")
		if !idPattern.MatchString(c.IncidentID) {
			return fmt.Errorf("invalid incident")
		}
	case "ask_hitl":
		add("prompt")
		if strings.TrimSpace(c.Prompt) == "" || len(c.Prompt) > 2000 || strings.ContainsRune(c.Prompt, 0) {
			return fmt.Errorf("invalid workload request")
		}
	case "baseline_scale":
		add("deployment", "replicas")
		if (c.Deployment != "" || c.Replicas != nil) &&
			(!deploymentNamePattern.MatchString(c.Deployment) || c.Replicas == nil || *c.Replicas < 1 || *c.Replicas > 10) {
			return fmt.Errorf("select a deployment and 1–10 replicas")
		}
	case "select_repair", "prepare_pdb", "grant":
		add("deployment")
		if !deploymentNamePattern.MatchString(c.Deployment) {
			return fmt.Errorf("deployment name")
		}
		if c.Action == "select_repair" {
			break
		}
		if c.Action == "prepare_pdb" {
			add("binding")
			if !digestPattern.MatchString(c.Binding) {
				return fmt.Errorf("disruption protection review binding")
			}
			break
		}
		add("ttl_seconds", "max_uses", "min_interval_seconds", "binding", "allow_restore")
		if !digestPattern.MatchString(c.Binding) || c.TTL < 60 || c.TTL > 3600 || c.Uses < 1 || c.Uses > 10 || c.Interval != 60 {
			return fmt.Errorf("mandate limits")
		}
	case "baseline_ingress":
		add("resource_name")
		if c.ResourceName != "" && !deploymentNamePattern.MatchString(c.ResourceName) {
			return fmt.Errorf("Ingress name")
		}
	case "start", "stop", "fault", "tick", "proof_repair", "proof_revocation":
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
