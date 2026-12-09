package remote

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"openkubes.org/research/ok-control-plane/internal/engine"
)

const key = "witness-client-key-0123456789abcdef0123"

type fakeWitness struct {
	got engine.ObservationRequest
	err error
}

func (f *fakeWitness) Observe(_ context.Context, req engine.ObservationRequest) (engine.SignedObservation, error) {
	f.got = req
	if f.err != nil {
		return engine.SignedObservation{}, f.err
	}
	k := ed25519.NewKeyFromSeed(make([]byte, 32))
	return engine.SignObservation(k, "k1", engine.Observation{Schema: engine.ObservationSchema, OperationID: req.OperationID, Purpose: req.Purpose})
}

func TestRoundTrip(t *testing.T) {
	fw := &fakeWitness{}
	srv := httptest.NewServer(WitnessHandler(fw, key))
	defer srv.Close()
	req := engine.ObservationRequest{OperationID: "op1", Purpose: "verification", ClusterUID: "c1",
		Target: engine.TargetRef{Namespace: "ns", Kind: "Deployment", Name: "web"}, Objects: []engine.ObjectRef{{Kind: "Deployment", Namespace: "ns", Name: "web"}}}
	s, err := NewWitness(srv.URL, key).Observe(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := fw.Observe(context.Background(), req)
	if string(s.Payload) != string(want.Payload) || s.KeyID != "k1" || string(s.Signature) != string(want.Signature) {
		t.Fatalf("observation changed in transit: %+v", s)
	}
	if fw.got.Target.Name != "web" || len(fw.got.Objects) != 1 {
		t.Fatalf("request changed in transit: %+v", fw.got)
	}
}

func TestRefusals(t *testing.T) {
	fw := &fakeWitness{}
	srv := httptest.NewServer(WitnessHandler(fw, key))
	defer srv.Close()
	ctx := context.Background()
	if _, err := NewWitness(srv.URL, "another-key-0123456789abcdef01234567").Observe(ctx, engine.ObservationRequest{}); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("wrong key: %v", err)
	}
	if _, err := NewWitness(srv.URL, "short").Observe(ctx, engine.ObservationRequest{}); err == nil {
		t.Fatal("short key accepted")
	}
	fw.err = errors.New("kube: witness refuses to observe for cluster c2")
	if _, err := NewWitness(srv.URL, key).Observe(ctx, engine.ObservationRequest{}); err == nil || !strings.Contains(err.Error(), "refuses to observe") {
		t.Fatalf("witness error: %v", err)
	}
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, ObservePath, "", 405},
		{http.MethodPost, "/v1/other", "{}", 404},
		{http.MethodPost, ObservePath, `{"operation_id":"x","surprise":1}`, 400},
		{http.MethodPost, ObservePath, `{} {}`, 400},
	} {
		r, _ := http.NewRequest(tc.method, srv.URL+tc.path, strings.NewReader(tc.body))
		r.Header.Set("Authorization", "Bearer "+key)
		res, err := http.DefaultClient.Do(r)
		if err != nil || res.StatusCode != tc.want {
			t.Errorf("%s %s %s: %v %v", tc.method, tc.path, tc.body, res.StatusCode, err)
		}
	}
	// A redirect is not followed.
	redirect := httptest.NewServer(http.RedirectHandler(srv.URL+ObservePath, http.StatusTemporaryRedirect))
	defer redirect.Close()
	if _, err := NewWitness(redirect.URL, key).Observe(ctx, engine.ObservationRequest{}); err == nil || !strings.Contains(err.Error(), "307") {
		t.Fatalf("redirect: %v", err)
	}
	// A malformed answer is an error, not an empty observation.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"payload":"!!"}`)) }))
	defer bad.Close()
	if _, err := NewWitness(bad.URL, key).Observe(ctx, engine.ObservationRequest{}); err == nil {
		t.Fatal("malformed answer accepted")
	}
}

func TestShortKeysNeverAuthorize(t *testing.T) {
	for _, key := range []string{"", "short", strings.Repeat("k", 31)} {
		r := httptest.NewRequest(http.MethodPost, ObservePath, nil)
		r.Header.Set("Authorization", "Bearer "+key)
		if Authorized(r, key) {
			t.Errorf("a %d-byte key authorized", len(key))
		}
	}
	key := strings.Repeat("k", 32)
	r := httptest.NewRequest(http.MethodPost, ObservePath, nil)
	r.Header.Set("Authorization", "Bearer "+key)
	if !Authorized(r, key) {
		t.Fatal("a 32-byte key was refused")
	}
}
