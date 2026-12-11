package labconsole

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batch "k8s.io/api/batch/v1"
	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"openkubes.org/research/ok-control-plane/internal/labcompat"
	"openkubes.org/research/ok236/executor/operatorui"
)

const eviction = "evict_unhealthy_owned_pod"
const restore = "restore_deployment_rollout"

func (b *Backend) repairRequest(ctx context.Context, path string, body any, out any) error {
	return b.client.exchange(ctx, hotlAdmin, http.MethodPost, path, b.client.hotlKey, body, out)
}

func (b *Backend) hotlAction(ctx context.Context, cmd operatorui.Command) error {
	switch cmd.Action {
	case "stop":
		return b.stop(ctx)
	case "grant", "select_repair", "prepare_pdb":
		if !deploymentPattern.MatchString(cmd.Deployment) {
			return errors.New("invalid repair selection")
		}
		if _, err := b.cluster.reader.AppsV1().Deployments(labNamespace).Get(ctx, cmd.Deployment, metav1.GetOptions{}); err != nil {
			return err
		}
		switch cmd.Action {
		case "grant":
			if !hexKey.MatchString(cmd.Binding) || cmd.TTL < 60 || cmd.TTL > 3600 || cmd.Uses < 1 || cmd.Uses > 10 || cmd.Interval != 60 {
				return errors.New("invalid mandate limits or binding")
			}
			g := labcompat.GrantRequest{Deployment: cmd.Deployment, Binding: cmd.Binding, AllowRestore: cmd.AllowRestore, TTL: cmd.TTL, Uses: cmd.Uses, Interval: cmd.Interval}
			var receipt labcompat.RepairMandate
			if err := b.repairRequest(ctx, "/grant", g, &receipt); err != nil {
				return err
			}
			if !idPattern.MatchString(receipt.ID) || receipt.Status != "ACTIVE" || receipt.DeploymentName != cmd.Deployment {
				return errors.New("repair mandate unconfirmed")
			}
		case "prepare_pdb":
			if err := b.preparePDB(ctx, cmd.Deployment, cmd.Binding); err != nil {
				return err
			}
		}
		return b.save("repair-selection", cmd.Deployment)
	case "revoke_mandate":
		if err := requireID(cmd.MandateID); err != nil {
			return err
		}
		var receipt labcompat.RepairMandate
		if err := b.repairRequest(ctx, "/revoke", map[string]string{"mandate_id": cmd.MandateID}, &receipt); err != nil {
			return err
		}
		if receipt.ID != cmd.MandateID || !receipt.Revoked {
			return errors.New("repair revocation unconfirmed")
		}
		l, err := b.client.hotlState(ctx)
		if err != nil {
			return err
		}
		if m := l.Mandates[cmd.MandateID]; m == nil || !m.Revoked {
			return errors.New("repair revocation missing from ledger")
		}
		for _, m := range l.Mandates {
			if active(m, time.Now()) {
				return nil
			}
		}
		return b.setScheduler(ctx, true)
	}
	l, err := b.client.hotlState(ctx)
	if err != nil {
		return err
	}
	switch cmd.Action {
	case "start":
		now := time.Now()
		valid := false
		for _, m := range l.Mandates {
			if m == nil || m.Revoked {
				continue
			}
			validAction := m.Action == eviction && !m.AllowRestore || m.Action == restore && m.AllowRestore
			if !validAction || m.Mode != "standing" || m.Namespace != labNamespace || m.MinIntervalSeconds != 60 ||
				m.MaxUses < 1 || m.MaxUses > 10 || m.Expires.Sub(m.Issued) > time.Hour {
				return errors.New("a live mandate exceeds the operator limits")
			}
			valid = valid || active(m, now)
		}
		if l.Stopped || !valid {
			return errors.New("a fresh valid mandate is required")
		}
		return b.setScheduler(ctx, false)
	case "fault":
		return b.fault(ctx, b.repairSelection(l))
	case "tick":
		if l.Stopped && l.Active != "" {
			m := l.Mandates[l.Active]
			if m == nil || !deploymentPattern.MatchString(m.DeploymentName) {
				return errors.New("invalid revocation baseline target")
			}
			o, err := b.client.observeHOTL(ctx, m.DeploymentName)
			if err != nil {
				return err
			}
			if err := b.save("revocation-baseline.json", revocationBaseline{Mandate: m.ID, Observation: o}); err != nil {
				return err
			}
		}
		return b.tick(ctx)
	case "proof_repair":
		return b.proofRepair(l, b.repairSelection(l))
	case "proof_revocation":
		return b.proofRevocation(ctx, l)
	}
	return errors.New("unsupported repair action")
}

func active(m *labcompat.RepairMandate, now time.Time) bool {
	return m != nil && m.Status == "ACTIVE" && !m.Revoked && m.Uses < m.MaxUses && now.Before(m.Expires)
}

func (b *Backend) stop(ctx context.Context) error {
	var receipt struct {
		Stopped bool `json:"stopped"`
	}
	if err := b.repairRequest(ctx, "/stop", nil, &receipt); err != nil {
		return err
	}
	if !receipt.Stopped {
		return errors.New("durable repair stop unconfirmed")
	}
	if err := b.setScheduler(ctx, true); err != nil {
		return err
	}
	l, err := b.client.hotlState(ctx)
	if err != nil {
		return err
	}
	if !l.Stopped {
		return errors.New("repair ledger still active")
	}
	for _, m := range l.Mandates {
		if m == nil || !m.Revoked || m.Status == "ACTIVE" {
			return errors.New("repair mandate still active")
		}
	}
	err = os.Remove(filepath.Join(b.dir, "revocation-baseline.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (b *Backend) setScheduler(ctx context.Context, suspend bool) error {
	if err := b.cluster.owned(ctx); err != nil {
		return err
	}
	cron, err := b.cluster.host.BatchV1().CronJobs(execNamespace).Get(ctx, repairCron, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if cron.Spec.Suspend != nil && *cron.Spec.Suspend == suspend {
		return nil
	}
	body, err := json.Marshal([]map[string]any{
		{"op": "test", "path": "/metadata/uid", "value": cron.UID},
		{"op": "test", "path": "/metadata/resourceVersion", "value": cron.ResourceVersion},
		{"op": "add", "path": "/spec/suspend", "value": suspend},
	})
	if err != nil {
		return err
	}
	return b.cluster.host.BatchV1().RESTClient().Patch(types.JSONPatchType).Namespace(execNamespace).Resource("cronjobs").Name(repairCron).Body(body).MaxRetries(0).Do(ctx).Error()
}

func (b *Backend) tick(ctx context.Context) error {
	if err := b.cluster.owned(ctx); err != nil {
		return err
	}
	cron, err := b.cluster.host.BatchV1().CronJobs(execNamespace).Get(ctx, repairCron, metav1.GetOptions{})
	if err != nil {
		return err
	}
	job := &batch.Job{
		ObjectMeta: *cron.Spec.JobTemplate.ObjectMeta.DeepCopy(),
		Spec:       *cron.Spec.JobTemplate.Spec.DeepCopy(),
	}
	job.Name = fmt.Sprintf("lab-repair-manual-%d-%s", time.Now().Unix(), operatorui.Token()[:8])
	job.Namespace = execNamespace
	if job.Annotations == nil {
		job.Annotations = map[string]string{}
	}
	job.Annotations["cronjob.kubernetes.io/instantiate"] = "manual"
	job.OwnerReferences = []metav1.OwnerReference{*metav1.NewControllerRef(cron, batch.SchemeGroupVersion.WithKind("CronJob"))}
	_, err = b.cluster.host.BatchV1().Jobs(execNamespace).Create(ctx, job, metav1.CreateOptions{})
	return err
}

func (b *Backend) jobSession(ctx context.Context, name string) string {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	pods, err := b.cluster.host.CoreV1().Pods(execNamespace).List(ctx, metav1.ListOptions{LabelSelector: "batch.kubernetes.io/job-name=" + name})
	if err != nil {
		return ""
	}
	for _, pod := range pods.Items {
		o := metav1.GetControllerOf(&pod)
		if o == nil || o.Kind != "Job" || o.Name != name || pod.Namespace != execNamespace {
			continue
		}
		reader, err := b.cluster.host.CoreV1().Pods(execNamespace).GetLogs(pod.Name, nil).Stream(ctx)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(reader, (32<<10)+1))
		reader.Close()
		if err != nil || len(data) > 32<<10 {
			continue
		}
		var report struct {
			Result task `json:"result"`
		}
		if json.Unmarshal(data, &report) == nil && validUUID(report.Result.Session) {
			return report.Result.Session
		}
	}
	return ""
}

func (b *Backend) fault(ctx context.Context, name string) error {
	o, err := b.client.observeHOTL(ctx, name)
	if err != nil {
		return err
	}
	pods := o.Observed.Pods
	if !o.Observed.DemoFault || len(pods) < 2 {
		return errors.New("this is not a healthy disposable fault fixture")
	}
	var target labcompat.RepairPod
	for _, p := range pods {
		if !p.Ready || p.Deleting || p.Phase != "Running" {
			return errors.New("the test fixture is not healthy")
		}
		if p.Name > target.Name {
			target = p
		}
	}
	p, err := b.cluster.reader.CoreV1().Pods(labNamespace).Get(ctx, target.Name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if string(p.UID) != target.UID || p.DeletionTimestamp != nil || !podReady(*p) {
		return errors.New("fault target changed")
	}
	return b.cluster.injectFault(ctx, p.Name)
}

func pdbSetupBinding(d *appsv1.Deployment) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%d", d.UID, d.Generation))))
}

func (b *Backend) preparePDB(ctx context.Context, name, binding string) error {
	if !hexKey.MatchString(binding) {
		return errors.New("review the exact disruption protection target")
	}
	_, err := b.client.observeHOTL(ctx, name)
	var denied *refusal
	if !errors.As(err, &denied) || !strings.HasPrefix(denied.message, "PDB_MISSING:") {
		return errors.New("verifier did not establish a missing disruption budget")
	}
	if err := b.cluster.owned(ctx); err != nil {
		return err
	}
	d, err := b.cluster.reader.AppsV1().Deployments(labNamespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if pdbSetupBinding(d) != binding {
		return errors.New("deployment changed since disruption protection was reviewed")
	}
	desired := int32(replicas(*d))
	if d.UID == "" || d.DeletionTimestamp != nil || d.Spec.Paused || desired < 2 || d.Status.ObservedGeneration != d.Generation ||
		d.Status.ReadyReplicas < 1 || (d.Status.UpdatedReplicas == desired && d.Status.ReadyReplicas != desired) || d.Spec.Selector == nil ||
		len(d.Spec.Selector.MatchLabels) == 0 || len(d.Spec.Selector.MatchExpressions) > 0 {
		return errors.New("deployment is not eligible for disruption protection")
	}
	// A percentage uses the Deployment's desired scale during surge. Rounding
	// up still preserves at least one healthy Pod at every positive scale.
	minimum := intstr.FromString("1%")
	evictionPolicy := policyv1.IfHealthyBudget
	p := &policyv1.PodDisruptionBudget{ObjectMeta: metav1.ObjectMeta{Name: d.Name, Namespace: labNamespace,
		OwnerReferences: []metav1.OwnerReference{{APIVersion: "apps/v1", Kind: "Deployment", Name: d.Name, UID: d.UID}}},
		Spec: policyv1.PodDisruptionBudgetSpec{MinAvailable: &minimum, Selector: d.Spec.Selector.DeepCopy(), UnhealthyPodEvictionPolicy: &evictionPolicy}}
	_, err = b.cluster.host.PolicyV1().PodDisruptionBudgets(labNamespace).Create(ctx, p, metav1.CreateOptions{})
	return err
}

type revocationBaseline struct {
	Label       string                  `json:"label,omitempty"`
	Mandate     string                  `json:"mandate_id"`
	Observation labcompat.RepairWitness `json:"observation"`
}

func (b *Backend) proofRevocation(ctx context.Context, l labcompat.RepairLedger) error {
	var before revocationBaseline
	if err := load(filepath.Join(b.dir, "revocation-baseline.json"), &before); err != nil {
		return err
	}
	if before.Observation.At.IsZero() && before.Label != "" {
		if err := b.legacyObservation("repair-observation-", before.Label, &before.Observation); err != nil {
			return err
		}
	}
	if !l.Stopped || !idPattern.MatchString(before.Mandate) || before.Mandate != l.Active {
		return errors.New("revocation baseline is not current")
	}
	m := l.Mandates[before.Mandate]
	if m == nil {
		return errors.New("baseline mandate missing")
	}
	after, err := b.client.observeHOTL(ctx, m.DeploymentName)
	if err != nil {
		return err
	}
	if !validRevocation(l, before.Observation, after) {
		return errors.New("revocation evidence does not match")
	}
	return b.save("latest-proof.json", map[string]any{"result": "PASS", "kind": "revocation", "mandate_id": m.ID, "checked_at": time.Now().UTC(), "independent_before_after_required": true})
}

func validRevocation(l labcompat.RepairLedger, before, after labcompat.RepairWitness) bool {
	if !l.Stopped || before.Identity != repairWitnessIdentity || after.Identity != before.Identity ||
		before.Cluster != l.Cluster || after.Cluster != l.Cluster || !after.At.After(before.At) {
		return false
	}
	for _, m := range l.Mandates {
		if m == nil || !m.Revoked || m.Status == "ACTIVE" {
			return false
		}
	}
	for _, e := range l.Events {
		if e.Kind == "AUTHORIZED_INTENT" && !e.At.Before(before.At) {
			return false
		}
	}
	left, right := before.Observed, after.Observed
	if left.DeploymentUID == "" || left.DeploymentName != right.DeploymentName || left.DeploymentUID != right.DeploymentUID ||
		left.Generation != right.Generation || left.SpecDigest != right.SpecDigest || left.TemplateDigest != right.TemplateDigest ||
		left.PDBUID != right.PDBUID || left.PDBDigest != right.PDBDigest {
		return false
	}
	normalized := func(pods []labcompat.RepairPod) []byte {
		pods = slices.Clone(pods)
		slices.SortFunc(pods, func(a, b labcompat.RepairPod) int { return strings.Compare(a.UID, b.UID) })
		for i := range pods {
			pods[i].Version = ""
			pods[i].Failure = ""
		}
		raw, _ := json.Marshal(pods)
		return raw
	}
	return bytes.Equal(normalized(left.Pods), normalized(right.Pods))
}
