package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"strings"
)

var runtimePath = regexp.MustCompile(`^/api/(sessions(/[A-Za-z0-9_-]+(/events)?)?|tasks(/[A-Za-z0-9_-]+)?)$`)

func runtimeAllowed(r *http.Request) bool {
	if strings.Contains(r.URL.EscapedPath(), "%") || strings.Contains(r.URL.Path, "//") || !runtimePath.MatchString(r.URL.Path) {
		return false
	}
	if r.URL.Path == "/api/sessions" || r.URL.Path == "/api/tasks" {
		return r.Method == "POST"
	}
	if strings.HasSuffix(r.URL.Path, "/events") {
		return r.Method == "POST"
	}
	return r.Method == "GET"
}

func guardedProxy(target string, allowed func(*http.Request) bool) http.Handler {
	u, err := url.Parse(target)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		log.Fatal("invalid fixed upstream")
	}
	p := httputil.NewSingleHostReverseProxy(u)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" && r.Method == "GET" {
			w.WriteHeader(200)
			return
		}
		if !allowed(r) {
			respond(w, 403, map[string]string{"error": "RUNTIME_ROUTE_DENIED"})
			return
		}
		// No request-selected upstream or management route is accepted.
		for _, h := range []string{"X-Original-URL", "X-Rewrite-URL", "X-Forwarded-Host", "Forwarded"} {
			r.Header.Del(h)
		}
		p.ServeHTTP(w, r)
	})
}

func gateway() {
	go serve(":8083", guardedProxy("http://kagent-controller.kagent.svc.cluster.local:8083", runtimeAllowed))
	serveStreaming(":8091", hotlFinalJSON(guardedProxy(os.Getenv("LAB_MODEL_UPSTREAM"), func(r *http.Request) bool {
		if r.URL.EscapedPath() != r.URL.Path {
			return false
		}
		return (r.Method == "POST" && (r.URL.Path == "/api/chat" || r.URL.Path == "/api/show" || r.URL.Path == "/chat/completions" || r.URL.Path == "/v1/chat/completions")) || (r.Method == "GET" && (r.URL.Path == "/api/tags" || r.URL.Path == "/models"))
	})))
}
