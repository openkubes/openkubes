package modeleval

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExplicitPullValidatesWholeListBeforeNetwork(t *testing.T) {
	requests := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests++; w.WriteHeader(500) }))
	defer s.Close()
	c, _ := NewClient(s.URL, time.Second)
	for _, names := range [][]string{nil, {"candidate:3b", "candidate:3b"}, {"candidate:3b", "bad"}, {"candidate:3b", "other:cloud"}, {"candidate:3b", "other:3b-cloud"}} {
		if _, e := c.PullModels(context.Background(), names, func(string) {}); e == nil {
			t.Fatal("accepted invalid or cloud download list")
		}
	}
	if requests != 0 {
		t.Fatal("download began before complete input validation")
	}
}
func TestPullRequiresTerminalSuccessAndLocalToolCapability(t *testing.T) {
	for _, scenario := range []string{"valid", "stream-error", "incomplete", "remote", "no-tools"} {
		t.Run(scenario, func(t *testing.T) {
			chats := 0
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/pull":
					if scenario == "stream-error" {
						fmt.Fprintln(w, `{"error":"unsupported architecture"}`)
						return
					}
					fmt.Fprintln(w, `{"status":"pulling","total":100,"completed":50}`)
					if scenario != "incomplete" {
						fmt.Fprintln(w, `{"status":"success"}`)
					}
				case "/api/tags":
					fmt.Fprintf(w, `{"models":[{"name":"candidate:3b","digest":"%s","size":2100000000}]}`, strings.Repeat("a", 64))
				case "/api/show":
					if scenario == "remote" {
						fmt.Fprint(w, `{"capabilities":["tools"],"remote_host":"upstream"}`)
						return
					}
					if scenario == "no-tools" {
						fmt.Fprint(w, `{"capabilities":["completion"]}`)
						return
					}
					fmt.Fprint(w, `{"capabilities":["completion","tools"]}`)
				default:
					chats++
					w.WriteHeader(500)
				}
			}))
			defer s.Close()
			c, _ := NewClient(s.URL, time.Second)
			models, e := c.PullModels(context.Background(), []string{"candidate:3b"}, func(string) {})
			if scenario == "valid" {
				if e != nil || len(models) != 1 {
					t.Fatalf("valid pull failed: %v", e)
				}
			} else if e == nil {
				t.Fatal("accepted failed, incomplete, remote or unsupported download")
			}
			if chats != 0 {
				t.Fatal("download activated inference")
			}
		})
	}
}
