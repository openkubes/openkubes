package labconsole

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"openkubes.org/research/ok-control-plane/internal/labcompat"
	"openkubes.org/research/ok236/executor/operatorui"
)

// Backend serializes operator actions and snapshots. An unconfirmed action
// is returned to the caller without replaying it.
type Backend struct {
	cluster *cluster
	client  client
	runtime string
	dir     string
	gate    chan struct{}
}

func New(lab string) (*Backend, error) {
	runtimeDir := filepath.Join(lab, ".runtime")
	dir := filepath.Join(runtimeDir, "operator-ui")
	for _, path := range []string{runtimeDir, dir} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return nil, errors.New("unsafe operator directory")
		}
	}
	c, err := openCluster(runtimeDir)
	if err != nil {
		return nil, err
	}
	key := func(name string) (string, error) {
		b, err := readPrivate(filepath.Join(runtimeDir, name), 128)
		value := strings.TrimSpace(string(b))
		if err != nil || !hexKey.MatchString(value) {
			return "", errors.New("lab operator credential unavailable")
		}
		return value, nil
	}
	hitl, err := key("keys/operator")
	if err != nil {
		return nil, err
	}
	hotl, err := key("repair-keys/operator")
	if err != nil {
		return nil, err
	}
	diagnose, err := key("keys/diagnose")
	if err != nil {
		return nil, err
	}
	return &Backend{cluster: c, client: client{forward: c.forward, uid: c.uid, hitlKey: hitl, hotlKey: hotl, diagnoseKey: diagnose},
		runtime: runtimeDir, dir: dir, gate: make(chan struct{}, 1)}, nil
}

func (b *Backend) OpenUI(ctx context.Context) (string, func(), error) {
	startup, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	return waitForNativeUI(ctx, startup, time.Second, b.cluster.forwardWithSetup)
}

func (b *Backend) Run(parent context.Context, command operatorui.Command) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	select {
	case b.gate <- struct{}{}:
		defer func() { <-b.gate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := b.cluster.owned(ctx); err != nil {
		return nil, err
	}
	var err error
	switch command.Action {
	case "snapshot":
	case "inspect_resource":
		evidence, err := b.client.inspectResource(ctx, command.ResourceKind, command.ResourceName)
		if err != nil {
			return nil, err
		}
		return json.Marshal(evidence)
	case "collect_reconciliation", "acknowledge_reconciliation":
		return b.reconcile(ctx, command)
	case "verify_incident":
		if err := b.verifyIncident(ctx, command.IncidentID); err != nil {
			return nil, err
		}
		return json.RawMessage(`{"confirmed":true}`), nil
	case "approve", "reject", "proof_hitl", "revoke_approval", "ask_hitl", "baseline_scale", "baseline_ingress":
		err = b.hitlAction(ctx, command)
	case "grant", "start", "stop", "fault", "tick", "revoke_mandate", "prepare_pdb", "select_repair", "proof_repair", "proof_revocation":
		err = b.hotlAction(ctx, command)
	default:
		err = errors.New("unsupported operator action")
	}
	if err != nil {
		return nil, err
	}
	return b.snapshot(ctx)
}

func (b *Backend) save(name string, v any) error {
	f, err := os.CreateTemp(b.dir, ".operator-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(v)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(b.dir, name))
}

func load(path string, v any) error {
	data, err := readPrivate(path, 8<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func (b *Backend) repairSelection(l labcompat.RepairLedger) string {
	data, err := readPrivate(filepath.Join(b.dir, "repair-selection"), 256)
	if err == nil {
		value := strings.TrimSpace(string(data))
		// The shell console wrote a plain line. The native console writes JSON.
		if value != "" && value[0] == '"' {
			_ = json.Unmarshal(data, &value)
		}
		if deploymentPattern.MatchString(value) {
			return value
		}
	}
	if m := l.Mandates[l.Active]; m != nil && deploymentPattern.MatchString(m.DeploymentName) {
		return m.DeploymentName
	}
	return "repair-once"
}

func (b *Backend) snapshot(ctx context.Context) (json.RawMessage, error) {
	hitl, err := b.client.hitlState(ctx)
	if err != nil {
		return nil, err
	}
	hotl, err := b.client.hotlState(ctx)
	if err != nil {
		return nil, err
	}
	host := b.cluster.host
	cron, err := host.BatchV1().CronJobs(execNamespace).Get(ctx, repairCron, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	jobs, err := host.BatchV1().Jobs(execNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	deployments, err := b.cluster.reader.AppsV1().Deployments(labNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	selection := b.repairSelection(hotl)
	observed, witnessErr := b.client.observeHOTL(ctx, selection)
	var witness any = observed
	if witnessErr != nil {
		msg := "The independent verifier could not read this workload."
		var denied *refusal
		if errors.As(witnessErr, &denied) {
			msg = denied.message
		}
		view := map[string]string{"error": msg}
		if strings.HasPrefix(msg, "PDB_MISSING:") {
			for i := range deployments.Items {
				d := &deployments.Items[i]
				if d.Namespace == labNamespace && d.Name == selection && d.UID != "" {
					view["pdb_setup_binding"] = pdbSetupBinding(d)
					view["deployment_uid"] = string(d.UID)
					break
				}
			}
		}
		witness = view
	}
	type scaleTarget struct {
		Name    string `json:"name"`
		Desired int    `json:"desired"`
		Ready   int32  `json:"ready"`
	}
	names := make([]string, 0, len(deployments.Items))
	targets := make([]scaleTarget, 0, len(deployments.Items))
	healthy := map[string]any{"desired": "unavailable", "ready": "unavailable"}
	for _, d := range deployments.Items {
		if d.Namespace != labNamespace {
			continue
		}
		names = append(names, d.Name)
		targets = append(targets, scaleTarget{d.Name, replicas(d), d.Status.ReadyReplicas})
		if d.Name == "healthy" {
			healthy = map[string]any{"desired": replicas(d), "ready": d.Status.ReadyReplicas, "generation": d.Generation}
		}
	}
	slices.Sort(names)
	sort.Slice(targets, func(i, j int) bool { return targets[i].Name < targets[j].Name })
	ingress := map[string]any{"backend": "unavailable"}
	in, err := host.NetworkingV1().Ingresses(labNamespace).Get(ctx, "lab-ingress", metav1.GetOptions{})
	if err == nil {
		ingress["generation"] = in.Generation
		if len(in.Spec.Rules) > 0 && in.Spec.Rules[0].HTTP != nil && len(in.Spec.Rules[0].HTTP.Paths) > 0 {
			if svc := in.Spec.Rules[0].HTTP.Paths[0].Backend.Service; svc != nil {
				ingress["backend"] = svc.Name
			}
		}
	} else if !apierrors.IsNotFound(err) {
		return nil, err
	}
	active := []string{}
	sort.Slice(jobs.Items, func(i, j int) bool {
		return jobs.Items[i].CreationTimestamp.After(jobs.Items[j].CreationTimestamp.Time)
	})
	latest := ""
	checked := 0
	for _, job := range jobs.Items {
		if job.Status.Active > 0 {
			active = append(active, job.Name)
		}
		if latest != "" || checked >= 2 || job.Status.Succeeded == 0 || !strings.HasPrefix(job.Name, "lab-repair-") {
			continue
		}
		checked++
		latest = b.jobSession(ctx, job.Name)
	}
	state := map[string]any{"observed_at": time.Now().UTC(), "cluster": "ok-hitl-hotl-lab", "namespace": labNamespace,
		"hitl": hitl, "hitl_demo": b.hitlView(ctx, hitl), "repair": hotl, "witness": witness,
		"repair_selection": selection, "repair_targets": names, "scale_targets": targets, "healthy": healthy, "ingress": ingress,
		"cron":        map[string]any{"suspended": cron.Spec.Suspend != nil && *cron.Spec.Suspend, "schedule": cron.Spec.Schedule},
		"active_jobs": active, "latest_hotl_session": latest}
	var proof json.RawMessage
	if err := load(filepath.Join(b.dir, "latest-proof.json"), &proof); err == nil {
		state["last_proof"] = proof
	}
	return json.Marshal(state)
}

func (b *Backend) decide(ctx context.Context, body labcompat.DecisionRequest, out any) error {
	return b.client.exchange(ctx, hitlAdmin, http.MethodPost, "/decision", b.client.hitlKey, body, out)
}

func requireID(id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("invalid operator record ID")
	}
	return nil
}
