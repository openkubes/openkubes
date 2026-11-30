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

func TestRemoteModelMetadataRefusedBeforeInference(t *testing.T) {
	for _, field := range []string{"remote_host", "remote_model"} {
		t.Run(field, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"models":[{"name":"candidate","digest":"%s","size":10000000,"%s":"upstream"}]}`, strings.Repeat("a", 64), field)
			}))
			defer s.Close()
			c, _ := NewClient(s.URL, time.Second)
			if _, err := c.Discover(context.Background(), []string{"candidate"}); err == nil {
				t.Fatal("accepted remote model behind loopback Ollama")
			}
		})
	}
}

func TestRemoteShowAndResponseRefused(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/show" {
			fmt.Fprint(w, `{"capabilities":["tools"],"remote_model":"cloud-model"}`)
			return
		}
		fmt.Fprint(w, `{"done":true,"message":{"role":"assistant","content":"{}"},"remote_host":"upstream"}`)
	}))
	defer s.Close()
	c, _ := NewClient(s.URL, time.Second)
	if err := c.Show(context.Background(), &Model{Name: "candidate"}); err == nil {
		t.Fatal("accepted remote show metadata")
	}
	if _, err := c.Chat(context.Background(), "candidate", nil, nil, Settings{}, 42); err == nil {
		t.Fatal("accepted remote inference response")
	}
}
