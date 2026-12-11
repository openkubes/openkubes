// Package remote connects the executor to the read-only reader and witness. The witness
// runs with its own identity and signing key in its own Pod, and the executor
// reaches it over HTTP. The transport adds nothing to trust: the engine checks
// every signature against a configured public key.
package remote

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"openkubes.org/research/ok-control-plane/internal/engine"
)

// ObservePath is the witness endpoint.
const ObservePath = "/v1/observe"

// maxBody bounds requests and answers.
const maxBody = 4 << 20

// wireObservation is a SignedObservation on the wire ([]byte is base64).
type wireObservation struct {
	Payload   []byte `json:"payload"`
	KeyID     string `json:"key_id"`
	Signature []byte `json:"signature"`
}

type wireError struct {
	Error string `json:"error"`
}

// Authorized reports whether r carries "Bearer key"; keys shorter than 32
// bytes never authorize.
func Authorized(r *http.Request, key string) bool {
	return len(key) >= 32 && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) == 1
}

// DecodeStrict decodes exactly one JSON value without unknown fields.
func DecodeStrict(r io.Reader, out any) error {
	d := json.NewDecoder(io.LimitReader(r, maxBody))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("unexpected trailing data")
	}
	return nil
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WitnessHandler serves ObservePath for w to callers holding key.
func WitnessHandler(w engine.Witness, key string) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if !Authorized(r, key) {
			respond(rw, http.StatusUnauthorized, wireError{"UNAUTHORIZED_CLIENT"})
			return
		}
		if r.URL.Path != ObservePath {
			rw.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method != http.MethodPost {
			rw.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var req engine.ObservationRequest
		if err := DecodeStrict(r.Body, &req); err != nil {
			respond(rw, http.StatusBadRequest, wireError{"INVALID_REQUEST: " + err.Error()})
			return
		}
		s, err := w.Observe(r.Context(), req)
		if err != nil {
			respond(rw, http.StatusConflict, wireError{err.Error()})
			return
		}
		respond(rw, http.StatusOK, wireObservation{Payload: s.Payload, KeyID: s.KeyID, Signature: s.Signature})
	})
}

// Witness is an engine.Witness that asks a WitnessHandler.
type Witness struct {
	URL    string // base URL, e.g. http://lab-verifier.kagent-execution:8081
	Key    string
	Client *http.Client
}

// NewWitness returns a client with a bounded timeout and no redirects.
func NewWitness(url, key string) *Witness {
	return &Witness{URL: url, Key: key, Client: newClient()}
}

func newClient() *http.Client {
	return &http.Client{Timeout: 20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Observe implements engine.Witness. The answer is only transported here; the
// engine verifies its signature, cluster, target, purpose and time.
func (c *Witness) Observe(ctx context.Context, req engine.ObservationRequest) (engine.SignedObservation, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return engine.SignedObservation{}, err
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+ObservePath, bytes.NewReader(body))
	if err != nil {
		return engine.SignedObservation{}, err
	}
	hr.Header.Set("Authorization", "Bearer "+c.Key)
	hr.Header.Set("Content-Type", "application/json")
	res, err := c.Client.Do(hr)
	if err != nil {
		return engine.SignedObservation{}, fmt.Errorf("witness unreachable: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		var e wireError
		data, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		if json.Unmarshal(data, &e) != nil || e.Error == "" {
			e.Error = http.StatusText(res.StatusCode)
		}
		return engine.SignedObservation{}, fmt.Errorf("witness refused (%d): %s", res.StatusCode, e.Error)
	}
	var o wireObservation
	if err := DecodeStrict(res.Body, &o); err != nil {
		return engine.SignedObservation{}, fmt.Errorf("witness answer: %w", err)
	}
	return engine.SignedObservation{Payload: o.Payload, KeyID: o.KeyID, Signature: o.Signature}, nil
}
