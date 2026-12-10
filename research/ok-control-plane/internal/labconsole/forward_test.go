package labconsole

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	core "k8s.io/api/core/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/streaming/pkg/httpstream"
	"k8s.io/streaming/pkg/httpstream/spdy"
)

func TestNativeForwardThroughOwnedKubernetesEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/namespaces/kube-system":
			fmt.Fprint(w, `{"apiVersion":"v1","kind":"Namespace","metadata":{"name":"kube-system","uid":"owned"}}`)
		case "/api/v1/namespaces/kagent/services/kagent-controller":
			fmt.Fprint(w, `{"apiVersion":"v1","kind":"Service","metadata":{"name":"kagent-controller","namespace":"kagent"},"spec":{"selector":{"app":"controller"}}}`)
		case "/api/v1/namespaces/kagent/pods":
			if r.URL.Query().Get("labelSelector") != "app=controller" {
				t.Error("service selector not applied")
			}
			fmt.Fprint(w, `{"apiVersion":"v1","kind":"PodList","items":[{"metadata":{"name":"controller","namespace":"kagent","labels":{"app":"controller"}},"status":{"phase":"Running","conditions":[{"type":"Ready","status":"True"}]}}]}`)
		case "/api/v1/namespaces/kagent/pods/controller/portforward":
			if _, err := httpstream.Handshake(r, w, []string{portforward.PortForwardProtocolV1Name}); err != nil {
				return
			}
			conn := spdy.NewResponseUpgrader().UpgradeResponse(w, r, func(stream httpstream.Stream, replied <-chan struct{}) error {
				if stream.Headers().Get(core.PortHeader) != "8083" {
					t.Error("unexpected port")
				}
				go func() {
					<-replied
					defer stream.Close()
					if stream.Headers().Get(core.StreamType) == core.StreamTypeData {
						request, err := http.ReadRequest(bufio.NewReader(stream))
						if err != nil || request.URL.Path != "/test" {
							t.Errorf("forwarded request invalid: %v", err)
							return
						}
						fmt.Fprint(stream, "HTTP/1.1 200 OK\r\nContent-Length: 5\r\nConnection: close\r\n\r\nowned")
					}
				}()
				return nil
			})
			if conn != nil {
				<-conn.CloseChan()
			}
		default:
			t.Errorf("unexpected Kubernetes request: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	config := &rest.Config{Host: server.URL}
	api, err := kubeClient(config)
	if err != nil {
		t.Fatal(err)
	}
	c := cluster{config: config, host: api, uid: "owned"}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	endpoint, closeForward, err := c.forward(ctx, controller)
	if err != nil {
		t.Fatal(err)
	}
	defer closeForward()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/test", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	if err != nil || string(out) != "owned" {
		t.Fatalf("unexpected tunneled response %q: %v", out, err)
	}
}
