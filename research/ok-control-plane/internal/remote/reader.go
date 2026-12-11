package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"openkubes.org/research/ok-control-plane/internal/engine"
)

const ReadPath = "/v1/read"

type readRequest struct {
	Kind      string            `json:"kind"`
	Namespace string            `json:"namespace"`
	Name      string            `json:"name,omitempty"`
	Selector  map[string]string `json:"selector,omitempty"`
}

// ReaderHandler exposes only the LiveReader methods in the lab namespace.
// The Kubernetes reader and its Role restrict which resources can be read.
func ReaderHandler(reader engine.LiveReader, key, namespace string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !Authorized(r, key) {
			respond(w, http.StatusUnauthorized, wireError{"UNAUTHORIZED_CLIENT"})
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var request readRequest
		if err := DecodeStrict(r.Body, &request); err != nil || request.Namespace != namespace ||
			request.Kind == "" || (request.Name != "" && len(request.Selector) > 0) {
			respond(w, http.StatusBadRequest, wireError{"INVALID_READ_REQUEST"})
			return
		}
		var result any
		var err error
		if request.Name == "" {
			result, err = reader.List(r.Context(), request.Kind, request.Namespace, request.Selector)
		} else {
			result, err = reader.Get(r.Context(), request.Kind, request.Namespace, request.Name)
		}
		switch {
		case errors.Is(err, engine.ErrNotFound):
			respond(w, http.StatusNotFound, wireError{"OBJECT_NOT_FOUND"})
		case err != nil:
			respond(w, http.StatusConflict, wireError{"READ_REFUSED"})
		default:
			respond(w, http.StatusOK, result)
		}
	})
}

// Reader delegates live reads to a separate Pod with its own read-only ServiceAccount.
type Reader struct {
	url, key string
	client   *http.Client
}

func NewReader(url, key string) *Reader { return &Reader{url: url, key: key, client: newClient()} }

func (r *Reader) Get(ctx context.Context, kind, namespace, name string) (engine.Object, error) {
	if name == "" {
		return nil, errors.New("reader: empty object name")
	}
	var object engine.Object
	err := r.read(ctx, readRequest{Kind: kind, Namespace: namespace, Name: name}, &object)
	return object, err
}

func (r *Reader) List(ctx context.Context, kind, namespace string, selector map[string]string) ([]engine.Object, error) {
	var objects []engine.Object
	err := r.read(ctx, readRequest{Kind: kind, Namespace: namespace, Selector: selector}, &objects)
	return objects, err
}

func (r *Reader) read(ctx context.Context, req readRequest, out any) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url+ReadPath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+r.key)
	request.Header.Set("Content-Type", "application/json")
	res, err := r.client.Do(request)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return engine.ErrNotFound
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("reader refused request (HTTP %d)", res.StatusCode)
	}
	return DecodeStrict(res.Body, out)
}
