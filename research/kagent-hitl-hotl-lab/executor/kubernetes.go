package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"time"
)

type KubeAPI struct {
	client    *http.Client
	base      string
	tokenFile string
}

type APIStatusError struct{ Code int }

func (e APIStatusError) Error() string { return fmt.Sprintf("Kubernetes API status %d", e.Code) }

func inClusterAPI() (*KubeAPI, error) {
	ca, err := os.ReadFile("/var/run/secrets/kubernetes.io/serviceaccount/ca.crt")
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, fmt.Errorf("invalid cluster CA")
	}
	return &KubeAPI{client: &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}, base: "https://kubernetes.default.svc", tokenFile: "/var/run/secrets/kubernetes.io/serviceaccount/token"}, nil
}

func apiPath(c Change) string {
	if c.Action == "set_ingress_backend" {
		return "/apis/networking.k8s.io/v1/namespaces/" + namespace + "/ingresses/lab-ingress"
	}
	return "/apis/apps/v1/namespaces/" + namespace + "/deployments/" + c.Name + "/scale"
}

func (k *KubeAPI) response(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	r, err := http.NewRequestWithContext(ctx, method, k.base+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	token, err := os.ReadFile(k.tokenFile)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Authorization", "Bearer "+string(token))
	r.Header.Set("Accept", "application/json")
	if method == http.MethodPatch {
		r.Header.Set("Content-Type", "application/json-patch+json")
	} else if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	resp, err := k.client.Do(r)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, APIStatusError{resp.StatusCode}
	}
	return resp, nil
}

func (k *KubeAPI) request(ctx context.Context, method, path string, body any) (map[string]any, error) {
	resp, err := k.response(ctx, method, path, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var result map[string]any
	err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&result)
	return result, err
}

func (k *KubeAPI) Get(ctx context.Context, c Change) (Snapshot, error) {
	if err := validateChange(c); err != nil {
		return Snapshot{}, err
	}
	if c.Action == imageAction || c.Action == restoreAction {
		return k.rolloutChange(ctx, c)
	}
	obj, err := k.request(ctx, http.MethodGet, apiPath(c), nil)
	if err != nil {
		return Snapshot{}, err
	}
	meta, ok := obj["metadata"].(map[string]any)
	if !ok {
		return Snapshot{}, fmt.Errorf("missing metadata")
	}
	spec, ok := obj["spec"].(map[string]any)
	if !ok {
		return Snapshot{}, fmt.Errorf("missing spec")
	}
	if gitOpsMetadata(meta) {
		return Snapshot{}, fmt.Errorf("GITOPS_MANAGED: repair the declared state in the source repository")
	}
	s := Snapshot{SpecDigest: digest(spec)}
	s.UID, _ = meta["uid"].(string)
	s.Version, _ = meta["resourceVersion"].(string)
	if n, ok := meta["generation"].(float64); ok {
		s.Generation = int64(n)
	}
	if s.UID == "" || s.Version == "" {
		return Snapshot{}, fmt.Errorf("missing identity/version")
	}
	if c.Action == "set_deployment_replicas" {
		deployment, err := k.request(ctx, http.MethodGet, "/apis/apps/v1/namespaces/"+namespace+"/deployments/"+c.Name, nil)
		if err != nil {
			return Snapshot{}, err
		}
		dm, _ := deployment["metadata"].(map[string]any)
		ds, ok := deployment["spec"].(map[string]any)
		if !ok || dm["uid"] != s.UID || dm["resourceVersion"] != s.Version {
			return Snapshot{}, fmt.Errorf("TARGET_CHANGED_DURING_OBSERVATION")
		}
		if gitOpsMetadata(dm) {
			return Snapshot{}, fmt.Errorf("GITOPS_MANAGED: repair the declared state in the source repository")
		}
		s.SpecDigest = digest(ds)
		if gen, ok := dm["generation"].(float64); ok {
			s.Generation = int64(gen)
		} else {
			return Snapshot{}, fmt.Errorf("missing deployment generation")
		}
		hpas, err := k.request(ctx, http.MethodGet, "/apis/autoscaling/v2/namespaces/"+namespace+"/horizontalpodautoscalers", nil)
		if err != nil {
			return Snapshot{}, err
		}
		items, ok := hpas["items"].([]any)
		if !ok {
			return Snapshot{}, fmt.Errorf("invalid HPA list")
		}
		for _, raw := range items {
			item, _ := raw.(map[string]any)
			hs, _ := item["spec"].(map[string]any)
			ref, _ := hs["scaleTargetRef"].(map[string]any)
			if ref["kind"] == "Deployment" && ref["name"] == c.Name {
				return Snapshot{}, fmt.Errorf("AUTOSCALER_OWNS_TARGET")
			}
		}
		n, ok := spec["replicas"].(float64)
		if !ok || n < 0 || math.Trunc(n) != n {
			return Snapshot{}, fmt.Errorf("missing replicas")
		}
		s.Value = int(n)
	} else {
		rules, ok := spec["rules"].([]any)
		if !ok || len(rules) != 1 {
			return Snapshot{}, fmt.Errorf("UNEXPECTED_INGRESS_SHAPE")
		}
		rule, _ := rules[0].(map[string]any)
		if rule["host"] != "lab.example.test" {
			return Snapshot{}, fmt.Errorf("UNEXPECTED_INGRESS_HOST")
		}
		h, _ := rule["http"].(map[string]any)
		paths, ok := h["paths"].([]any)
		if !ok || len(paths) != 1 {
			return Snapshot{}, fmt.Errorf("UNEXPECTED_INGRESS_SHAPE")
		}
		path, _ := paths[0].(map[string]any)
		if path["path"] != "/" || path["pathType"] != "Prefix" {
			return Snapshot{}, fmt.Errorf("UNEXPECTED_INGRESS_PATH")
		}
		backend, _ := path["backend"].(map[string]any)
		service, _ := backend["service"].(map[string]any)
		name, ok := service["name"].(string)
		if !ok || (name != "healthy" && name != "healthy-alt") {
			return Snapshot{}, fmt.Errorf("UNEXPECTED_INGRESS_BACKEND")
		}
		port, _ := service["port"].(map[string]any)
		if port["number"] != float64(80) {
			return Snapshot{}, fmt.Errorf("UNEXPECTED_INGRESS_PORT")
		}
		dependencies := map[string]any{}
		for _, serviceName := range []string{"healthy", "healthy-alt"} {
			svc, err := k.request(ctx, http.MethodGet, "/api/v1/namespaces/"+namespace+"/services/"+serviceName, nil)
			if err != nil {
				return Snapshot{}, err
			}
			ss, _ := svc["spec"].(map[string]any)
			selector, _ := ss["selector"].(map[string]any)
			if ss["type"] != "ClusterIP" || selector["app"] != "healthy" {
				return Snapshot{}, fmt.Errorf("UNEXPECTED_SERVICE_SCOPE")
			}
			dependencies[serviceName] = map[string]any{"metadata": svc["metadata"], "spec": ss}
		}
		s.SpecDigest = digest(map[string]any{"ingress": spec, "services": dependencies})
		s.Value = name
	}
	return s, nil
}

func (k *KubeAPI) Patch(ctx context.Context, c Change, patch []map[string]any) error {
	if err := validateChange(c); err != nil {
		return err
	}
	if len(patch) != 3 {
		return fmt.Errorf("UNEXPECTED_PATCH")
	}
	uid, _ := patch[0]["value"].(string)
	version, _ := patch[1]["value"].(string)
	snapshot := Snapshot{UID: uid, Version: version}
	path := apiPath(c)
	if c.Action == imageAction || c.Action == restoreAction {
		current, err := k.rolloutChange(ctx, c)
		if err != nil {
			return err
		}
		if current.UID != uid || current.Version != version {
			return fmt.Errorf("TARGET_CHANGED")
		}
		snapshot = current
		path = workloadPath(c.Name)
	}
	field, value := changeValue(c, snapshot)
	if uid == "" || version == "" || field == "" || digest(patch) != digest(checkedPatch(snapshot, field, value)) {
		return fmt.Errorf("UNEXPECTED_PATCH")
	}
	_, err := k.request(ctx, http.MethodPatch, path, patch)
	return err
}
