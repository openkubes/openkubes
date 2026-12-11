package remote

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"openkubes.org/research/ok-control-plane/internal/engine"
)

type fixtureReader struct{}

func (fixtureReader) Get(_ context.Context, kind, namespace, name string) (engine.Object, error) {
	if kind != "Deployment" || namespace != "kagent-lab" {
		return nil, errors.New("unexpected read")
	}
	if name != "fixture" {
		return nil, engine.ErrNotFound
	}
	return engine.Object{"kind": kind, "metadata": map[string]any{"name": name}}, nil
}

func (fixtureReader) List(context.Context, string, string, map[string]string) ([]engine.Object, error) {
	return []engine.Object{}, nil
}

func TestReaderTransportPreservesRefusalsAndScope(t *testing.T) {
	ctx := context.Background()
	key := strings.Repeat("r", 32)
	mux := http.NewServeMux()
	mux.Handle(ReadPath, ReaderHandler(fixtureReader{}, key, "kagent-lab"))
	server := httptest.NewServer(mux)
	defer server.Close()
	reader := NewReader(server.URL, key)
	obj, err := reader.Get(ctx, "Deployment", "kagent-lab", "fixture")
	if err != nil || obj["kind"] != "Deployment" {
		t.Fatalf("read %v: %v", obj, err)
	}
	if _, err := reader.Get(ctx, "Deployment", "kagent-lab", "missing"); !errors.Is(err, engine.ErrNotFound) {
		t.Fatalf("expected object's not-found error, got %v", err)
	}
	if _, err := reader.List(ctx, "Pod", "another-namespace", nil); err == nil {
		t.Fatal("reader served a namespace outside the lab")
	}
	if _, err := NewReader(server.URL, "wrong-credential").Get(ctx, "Deployment", "kagent-lab", "fixture"); err == nil {
		t.Fatal("reader served an unauthenticated caller")
	}
}
