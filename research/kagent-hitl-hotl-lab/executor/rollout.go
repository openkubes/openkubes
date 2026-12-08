package main

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const restoreAction = "restore_deployment_rollout"
const imageAction = "set_deployment_image"

type rolloutRevision struct {
	Number  string         `json:"revision"`
	Ready   int            `json:"ready"`
	Images  []string       `json:"images"`
	Spec    map[string]any `json:"-"`
	Current bool           `json:"current"`
}

type rolloutFacts struct {
	Name            string            `json:"name"`
	Desired         int               `json:"desired"`
	Ready           int               `json:"ready"`
	Updated         int               `json:"updated"`
	Images          []string          `json:"current_images"`
	ManagedByGitOps bool              `json:"gitops_managed"`
	Pods            []repairObject    `json:"-"`
	PodIssues       []string          `json:"pod_issues"`
	Revisions       []rolloutRevision `json:"revisions"`
	blocked         bool
	currentRevision string
	object          repairObject
	path            string
}

func workloadPath(name string) string {
	return "/apis/apps/v1/namespaces/" + namespace + "/deployments/" + name
}

func currentImages(template map[string]any) []string {
	var images []string
	containers, _ := mapped(template["spec"])["containers"].([]any)
	for _, item := range containers {
		container := mapped(item)
		images = append(images, fmt.Sprint(container["name"])+"="+fmt.Sprint(container["image"]))
	}
	return images
}

func normalizeRolloutTemplate(template map[string]any) map[string]any {
	meta := mapped(template["metadata"])
	delete(mapped(meta["labels"]), "pod-template-hash")
	return template
}

func (k *KubeAPI) rolloutFacts(ctx context.Context, name string) (rolloutFacts, error) {
	var result rolloutFacts
	if !repairResourceName.MatchString(name) {
		return result, fmt.Errorf("invalid deployment name")
	}
	path := workloadPath(name)
	raw, err := k.request(ctx, http.MethodGet, path, nil)
	if err != nil {
		return result, err
	}
	d, err := objectFrom(raw)
	if err != nil || d.Metadata.Name != name || d.Metadata.Deleting != nil || d.Spec["paused"] == true {
		return result, fmt.Errorf("deployment is unavailable or paused")
	}
	template := mapped(d.Spec["template"])
	replicas, ok := d.Spec["replicas"].(float64)
	selector, labelsOK := repairLabelSelector(mapped(d.Spec["selector"]))
	if !ok || !labelsOK {
		return result, fmt.Errorf("deployment replica count or selector is unavailable")
	}
	result = rolloutFacts{Name: name, Desired: int(replicas), Ready: d.Status.ReadyReplicas,
		Updated: d.Status.UpdatedReplicas, ManagedByGitOps: gitOpsObject(d.Metadata), Images: currentImages(template), object: d, path: path}
	sets, err := k.request(ctx, http.MethodGet, "/apis/apps/v1/namespaces/"+namespace+"/replicasets?labelSelector="+selector, nil)
	if err != nil {
		return result, err
	}
	items, ok := sets["items"].([]any)
	if !ok {
		return result, fmt.Errorf("invalid ReplicaSet list")
	}
	owned := map[string]string{}
	for _, rawSet := range items {
		rs, err := objectFrom(rawSet)
		if err != nil {
			return result, err
		}
		for _, owner := range rs.Metadata.Owners {
			if owner.Controller && owner.Kind == "Deployment" && owner.Name == name && owner.UID == d.Metadata.UID {
				revision := rs.Metadata.Annotations["deployment.kubernetes.io/revision"]
				rsTemplate := normalizeRolloutTemplate(mapped(rs.Spec["template"]))
				owned[rs.Metadata.UID] = revision
				if digest(rsTemplate) == digest(template) {
					result.currentRevision = revision
				}
				result.Revisions = append(result.Revisions, rolloutRevision{
					Number: revision, Ready: rs.Status.ReadyReplicas, Images: currentImages(rsTemplate),
					Spec: rsTemplate, Current: digest(rsTemplate) == digest(template),
				})
			}
		}
	}
	pods, err := k.request(ctx, http.MethodGet, "/api/v1/namespaces/"+namespace+"/pods?labelSelector="+selector, nil)
	if err != nil {
		return result, err
	}
	items, ok = pods["items"].([]any)
	if !ok {
		return result, fmt.Errorf("invalid Pod list")
	}
	for _, rawPod := range items {
		pod, err := objectFrom(rawPod)
		if err != nil {
			return result, err
		}
		for _, owner := range pod.Metadata.Owners {
			revision := owned[owner.UID]
			if !owner.Controller || owner.Kind != "ReplicaSet" || revision == "" {
				continue
			}
			result.Pods = append(result.Pods, pod)
			for _, c := range pod.Status.Containers {
				if c.State.Waiting != nil && c.State.Waiting.Reason != "" {
					result.PodIssues = append(result.PodIssues, pod.Metadata.Name+" (revision "+revision+"): "+c.State.Waiting.Reason)
					if revision == result.currentRevision && (c.State.Waiting.Reason == "ImagePullBackOff" || c.State.Waiting.Reason == "ErrImagePull" || c.State.Waiting.Reason == "CrashLoopBackOff") {
						result.blocked = true
					}
				}
			}
			for _, c := range pod.Status.Conditions {
				if c.Type == "Ready" && c.Status == "False" {
					result.PodIssues = append(result.PodIssues, pod.Metadata.Name+" (revision "+revision+"): Not Ready")
					if revision == result.currentRevision && !c.LastTransitionTime.IsZero() && time.Since(c.LastTransitionTime) >= 2*time.Minute {
						result.blocked = true
					}
				}
			}
		}
	}
	return result, nil
}

func (k *KubeAPI) rolloutChange(ctx context.Context, c Change) (Snapshot, error) {
	f, err := k.rolloutFacts(ctx, c.Name)
	if err != nil {
		return Snapshot{}, err
	}
	d := f.object
	if f.ManagedByGitOps {
		return Snapshot{}, fmt.Errorf("GITOPS_MANAGED: repair the declared state in the source repository")
	}
	template := mapped(d.Spec["template"])
	if !safeRepairSpec(mapped(template["spec"])) {
		return Snapshot{}, fmt.Errorf("template is outside the unprivileged stateless lab profile")
	}
	s := Snapshot{UID: d.Metadata.UID, Version: d.Metadata.Version, Generation: d.Metadata.Generation, SpecDigest: digest(d.Spec)}
	if c.Action == imageAction {
		containerName, image, _ := strings.Cut(c.Parameter, "=")
		containers, _ := mapped(template["spec"])["containers"].([]any)
		for index, item := range containers {
			if container := mapped(item); container["name"] == containerName {
				s.Value, s.WriteValue = container["image"], image
				s.WritePath = "/spec/template/spec/containers/" + strconv.Itoa(index) + "/image"
				return s, nil
			}
		}
		return Snapshot{}, fmt.Errorf("container %s not found in deployment", containerName)
	}
	for _, revision := range f.Revisions {
		if revision.Number == c.Parameter && safeRepairSpec(mapped(revision.Spec["spec"])) {
			if !revision.Current && revision.Ready < 1 {
				return Snapshot{}, fmt.Errorf("revision %s has no observed Ready Pod", c.Parameter)
			}
			s.Value, s.WriteValue, s.WritePath = template, revision.Spec, "/spec/template"
			return s, nil
		}
	}
	return Snapshot{}, fmt.Errorf("no eligible owned ReplicaSet for revision %s", c.Parameter)
}

type rolloutRestore struct {
	Revision         string   `json:"revision"`
	Before           Snapshot `json:"before"`
	RestoredSpec     string   `json:"restored_spec_digest"`
	RestoredTemplate string   `json:"restored_template_digest"`
}

type rolloutRepairAPI interface {
	rollbackFacts(context.Context, string) (rolloutFacts, error)
	planRestore(context.Context, string, string, RepairMandate) (RepairSnapshot, *rolloutRestore, error)
	submitRestore(context.Context, string, *rolloutRestore) error
}

func (k *RepairKube) rollbackFacts(ctx context.Context, name string) (rolloutFacts, error) {
	return k.rolloutFacts(ctx, name)
}

func matchesHealthyRevision(revision rolloutRevision, desired int, g RepairMandate) bool {
	return revisionPattern.MatchString(revision.Number) && !revision.Current && revision.Ready == desired &&
		safeRepairSpec(mapped(revision.Spec["spec"])) && digest(revision.Spec) == g.TemplateDigest
}

func eligibleRestoreRevision(f rolloutFacts, g RepairMandate) string {
	if f.ManagedByGitOps || !f.blocked || f.Desired < 2 || f.Updated == f.Desired ||
		f.object.Metadata.UID != g.OwnerUID || f.object.Status.ObservedGeneration != f.object.Metadata.Generation {
		return ""
	}
	revision := ""
	for _, old := range f.Revisions {
		if !matchesHealthyRevision(old, f.Desired, g) {
			continue
		}
		if revision != "" {
			return ""
		}
		revision = old.Number
	}
	return revision
}

func (k *RepairKube) planRestore(ctx context.Context, name, revision string, g RepairMandate) (RepairSnapshot, *rolloutRestore, error) {
	var s RepairSnapshot
	if !g.AllowRestore || repairDeployment(g.DeploymentName) != name {
		return s, nil, fmt.Errorf("HITL_REQUIRED: standing mandate does not include restoring a rollout")
	}
	f, err := k.rolloutFacts(ctx, name)
	if err != nil {
		return s, nil, err
	}
	if f.ManagedByGitOps {
		return s, nil, fmt.Errorf("GITOPS_MANAGED: repair the declared state in the source repository")
	}
	d := f.object
	if !f.blocked || f.Updated == f.Desired || f.Desired < 2 || d.Metadata.UID != g.OwnerUID || d.Status.ObservedGeneration != d.Metadata.Generation {
		return s, nil, fmt.Errorf("ROLLOUT_RESTORE_NOT_PROVEN")
	}
	raw, err := k.request(ctx, http.MethodGet, "/apis/policy/v1/namespaces/"+namespace+"/poddisruptionbudgets/"+name, nil)
	if err != nil {
		return s, nil, err
	}
	pdb, err := objectFrom(raw)
	if err != nil || pdb.Metadata.UID != g.PDBUID || digest(pdb.Spec) != g.PDBDigest ||
		pdb.Status.ObservedGeneration != pdb.Metadata.Generation || pdb.Status.DesiredHealthy < 1 || pdb.Status.CurrentHealthy < pdb.Status.DesiredHealthy {
		return s, nil, fmt.Errorf("DISRUPTION_PROTECTION_NOT_PROVEN")
	}
	autoscalers, err := k.request(ctx, http.MethodGet, "/apis/autoscaling/v2/namespaces/"+namespace+"/horizontalpodautoscalers", nil)
	if err != nil {
		return s, nil, err
	}
	items, ok := autoscalers["items"].([]any)
	if !ok {
		return s, nil, fmt.Errorf("invalid HPA list")
	}
	for _, item := range items {
		ref := mapped(mapped(mapped(item)["spec"])["scaleTargetRef"])
		if ref["kind"] == "Deployment" && ref["name"] == name {
			return s, nil, fmt.Errorf("AUTOSCALER_OWNS_REPAIR_BASELINE")
		}
	}
	for _, old := range f.Revisions {
		if old.Number != revision || !matchesHealthyRevision(old, f.Desired, g) {
			continue
		}
		restored := make(map[string]any, len(d.Spec))
		for key, val := range d.Spec {
			restored[key] = val
		}
		restored["template"] = old.Spec
		if digest(restored) != g.SpecDigest {
			return s, nil, fmt.Errorf("HITL_REQUIRED: drift outside the reviewed Pod template")
		}
		s = RepairSnapshot{At: time.Now().UTC(), DeploymentName: name, DeploymentUID: d.Metadata.UID, Generation: d.Metadata.Generation,
			SpecDigest: digest(d.Spec), TemplateDigest: digest(d.Spec["template"]), PDBUID: pdb.Metadata.UID, PDBDigest: digest(pdb.Spec),
			DeploymentReplicas: f.Desired, DesiredHealthy: pdb.Status.DesiredHealthy, CurrentHealthy: pdb.Status.CurrentHealthy}
		before := Snapshot{UID: d.Metadata.UID, Version: d.Metadata.Version, Generation: d.Metadata.Generation, SpecDigest: s.SpecDigest,
			Value: d.Spec["template"], WritePath: "/spec/template", WriteValue: old.Spec}
		return s, &rolloutRestore{Revision: revision, Before: before, RestoredSpec: g.SpecDigest, RestoredTemplate: g.TemplateDigest}, nil
	}
	return s, nil, fmt.Errorf("HITL_REQUIRED: no healthy owned revision matches the standing mandate")
}

func (k *RepairKube) submitRestore(ctx context.Context, name string, plan *rolloutRestore) error {
	_, err := k.request(ctx, http.MethodPatch, workloadPath(name), checkedPatch(plan.Before, "/spec/template", plan.Before.WriteValue))
	return err
}
