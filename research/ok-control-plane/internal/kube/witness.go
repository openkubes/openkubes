package kube

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/store"
)

// Witness observes live state with its own read-only identity and signs what
// it saw (ok.attestation/v1). It reports the identity the API server
// authenticated it as and the UID of the cluster it reads, never values taken
// from the request.
type Witness struct {
	read       *Reader
	key        ed25519.PrivateKey
	keyID      string
	identity   string
	clusterUID string
	now        func() time.Time
}

var _ engine.Witness = (*Witness)(nil)

// WitnessConfig is the witness's signing key.
type WitnessConfig struct {
	Key   ed25519.PrivateKey
	KeyID string
	Now   func() time.Time // default time.Now
}

// NewWitness builds a Witness for cfg, which must carry the witness identity.
// It asks the API server who it is (SelfSubjectReview) and which cluster it is
// (the kube-system namespace UID).
func NewWitness(ctx context.Context, cfg *rest.Config, wc WitnessConfig) (*Witness, error) {
	cs, err := kubernetes.NewForConfig(rest.CopyConfig(cfg))
	if err != nil {
		return nil, err
	}
	identity, err := WhoAmI(ctx, cs)
	if err != nil {
		return nil, err
	}
	uid, err := ClusterUID(ctx, cs)
	if err != nil {
		return nil, err
	}
	r, err := NewReader(cfg)
	if err != nil {
		return nil, err
	}
	return newWitness(r, wc, identity, uid)
}

func newWitness(r *Reader, wc WitnessConfig, identity, clusterUID string) (*Witness, error) {
	if len(wc.Key) != ed25519.PrivateKeySize || wc.KeyID == "" {
		return nil, errors.New("kube: witness needs an Ed25519 key and a key ID")
	}
	if identity == "" || clusterUID == "" {
		return nil, errors.New("kube: witness needs its identity and cluster UID")
	}
	now := wc.Now
	if now == nil {
		now = time.Now
	}
	return &Witness{read: r, key: wc.Key, keyID: wc.KeyID, identity: identity, clusterUID: clusterUID, now: now}, nil
}

// Identity is the authenticated user name the witness signs for.
func (w *Witness) Identity() string { return w.identity }

// ClusterUID is the UID of the cluster the witness reads.
func (w *Witness) ClusterUID() string { return w.clusterUID }

// Key returns the trusted-key entry an engine configures for this witness.
func (w *Witness) Key() (string, engine.WitnessKey) {
	return w.keyID, engine.WitnessKey{Identity: w.identity, Key: w.key.Public().(ed25519.PublicKey)}
}

// Observe reads the target and the requested objects and signs the result.
// observed_at is taken before the first read, so nothing observed is older.
func (w *Witness) Observe(ctx context.Context, req engine.ObservationRequest) (engine.SignedObservation, error) {
	if req.ClusterUID != w.clusterUID {
		return engine.SignedObservation{}, fmt.Errorf("kube: witness reads cluster %s, not %s", w.clusterUID, req.ClusterUID)
	}
	o := engine.Observation{Schema: engine.ObservationSchema, Witness: w.identity, OperationID: req.OperationID,
		Purpose: req.Purpose, ClusterUID: w.clusterUID, Target: req.Target, ObservedAt: store.Timestamp(w.now()),
		Objects: req.Objects, Observed: make([][]engine.Object, 0, len(req.Objects))}
	t, err := w.read.Get(ctx, req.Target.Kind, req.Target.Namespace, req.Target.Name)
	switch {
	case err == nil:
		meta, _ := t["metadata"].(map[string]any)
		o.TargetUID, _ = meta["uid"].(string)
	case !errors.Is(err, engine.ErrNotFound):
		return engine.SignedObservation{}, err
	}
	for _, ref := range req.Objects {
		found := []engine.Object{}
		if ref.Name != "" {
			x, err := w.read.Get(ctx, ref.Kind, ref.Namespace, ref.Name)
			if err != nil && !errors.Is(err, engine.ErrNotFound) {
				return engine.SignedObservation{}, err
			}
			if err == nil {
				found = append(found, x)
			}
		} else {
			if found, err = w.read.List(ctx, ref.Kind, ref.Namespace, ref.Selector); err != nil {
				return engine.SignedObservation{}, err
			}
		}
		o.Observed = append(o.Observed, found)
	}
	return engine.SignObservation(w.key, w.keyID, o)
}
