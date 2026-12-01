package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"time"
)

const repairName = "repair-once"
const repairAction = "evict_unhealthy_owned_pod"
const repairCommand = "while [ ! -f /lab/fault ]; do sleep 1; done; exit 23"
const repairIdentity = "system:serviceaccount:kagent-execution:lab-repair-executor"
const repairVerifierIdentity = "system:serviceaccount:kagent-execution:lab-repair-verifier"

var repairPodName = regexp.MustCompile(`^repair-once-[a-z0-9]+-[a-z0-9]+$`)

type repairMeta struct {
	Name       string            `json:"name"`
	Namespace  string            `json:"namespace"`
	UID        string            `json:"uid"`
	Version    string            `json:"resourceVersion"`
	Generation int64             `json:"generation"`
	Deleting   *time.Time        `json:"deletionTimestamp"`
	Labels     map[string]string `json:"labels"`
	Owners     []struct {
		Kind, Name, UID string
		Controller      bool
	} `json:"ownerReferences"`
}
type repairObject struct {
	Metadata repairMeta     `json:"metadata"`
	Spec     map[string]any `json:"spec"`
	Status   struct {
		Phase              string                          `json:"phase"`
		ObservedGeneration int64                           `json:"observedGeneration"`
		UpdatedReplicas    int                             `json:"updatedReplicas"`
		CurrentHealthy     int                             `json:"currentHealthy"`
		DesiredHealthy     int                             `json:"desiredHealthy"`
		ExpectedPods       int                             `json:"expectedPods"`
		Conditions         []struct{ Type, Status string } `json:"conditions"`
		Containers         []struct {
			State struct {
				Waiting    *struct{ Reason string }
				Terminated *struct{ ExitCode int }
			} `json:"state"`
			Last struct{ Terminated *struct{ ExitCode int } } `json:"lastState"`
		} `json:"containerStatuses"`
	} `json:"status"`
}
type RepairPod struct {
	Name     string `json:"name"`
	UID      string `json:"uid"`
	Version  string `json:"resource_version"`
	Owner    string `json:"replicaset_uid"`
	Ready    bool   `json:"ready"`
	Fault    bool   `json:"fault_exit_23"`
	Deleting bool   `json:"deleting"`
	Phase    string `json:"phase"`
}
type RepairSnapshot struct {
	At                 time.Time   `json:"at"`
	DeploymentUID      string      `json:"deployment_uid"`
	Generation         int64       `json:"generation"`
	SpecDigest         string      `json:"spec_digest"`
	TemplateDigest     string      `json:"template_digest"`
	PDBUID             string      `json:"pdb_uid"`
	PDBDigest          string      `json:"pdb_digest"`
	DeploymentReplicas int         `json:"deployment_desired_replicas,omitempty"`
	CurrentHealthy     int         `json:"current_healthy"`
	DesiredHealthy     int         `json:"desired_healthy"`
	Pods               []RepairPod `json:"pods"`
}
type RepairAPI interface {
	Observe(context.Context) (RepairSnapshot, error)
	Evict(context.Context, RepairPod) error
}
type RepairKube struct {
	*KubeAPI
	image string
}

func objectFrom(v any) (repairObject, error) {
	var o repairObject
	data, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(data, &o)
	}
	if err != nil || o.Metadata.UID == "" || o.Metadata.Version == "" || o.Metadata.Namespace != namespace || o.Spec == nil {
		return o, fmt.Errorf("MALFORMED_REPAIR_OBJECT")
	}
	return o, nil
}
func mapped(v any) map[string]any { m, _ := v.(map[string]any); return m }

func safeRepairSpec(s map[string]any, image string) bool {
	if s["serviceAccountName"] != "repair-workload" || s["automountServiceAccountToken"] != false {
		return false
	}
	for _, k := range []string{"hostNetwork", "hostPID", "hostIPC"} {
		if s[k] != nil && s[k] != false {
			return false
		}
	}
	for _, k := range []string{"initContainers", "ephemeralContainers", "imagePullSecrets"} {
		if a, ok := s[k].([]any); ok && len(a) > 0 {
			return false
		}
	}
	volumes, ok := s["volumes"].([]any)
	if !ok || len(volumes) != 1 {
		return false
	}
	vol := mapped(volumes[0])
	if len(vol) != 2 || vol["name"] != "state" || vol["emptyDir"] == nil {
		return false
	}
	containers, ok := s["containers"].([]any)
	if !ok || len(containers) != 1 {
		return false
	}
	c := mapped(containers[0])
	if c["image"] != image || digest(c["command"]) != digest([]string{"/bin/sh", "-ec", repairCommand}) {
		return false
	}
	for _, k := range []string{"env", "envFrom"} {
		if a, ok := c[k].([]any); ok && len(a) > 0 {
			return false
		}
	}
	sc := mapped(c["securityContext"])
	return sc["allowPrivilegeEscalation"] == false && sc["readOnlyRootFilesystem"] == true && digest(mapped(sc["capabilities"])["drop"]) == digest([]string{"ALL"})
}

func (k *RepairKube) Observe(ctx context.Context) (RepairSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var s RepairSnapshot
	raw, err := k.request(ctx, "GET", "/apis/apps/v1/namespaces/"+namespace+"/deployments/"+repairName, nil)
	if err != nil {
		return s, err
	}
	d, err := objectFrom(raw)
	if err != nil {
		return s, err
	}
	template := mapped(d.Spec["template"])
	if d.Metadata.Name != repairName || d.Metadata.Deleting != nil || d.Spec["replicas"] != float64(2) || d.Status.ObservedGeneration != d.Metadata.Generation || d.Status.UpdatedReplicas != 2 ||
		digest(d.Spec["selector"]) != digest(map[string]any{"matchLabels": map[string]string{"app": repairName}}) || !safeRepairSpec(mapped(template["spec"]), k.image) {
		return s, fmt.Errorf("UNSAFE_REPAIR_BASELINE")
	}
	s = RepairSnapshot{At: time.Now().UTC(), DeploymentUID: d.Metadata.UID, Generation: d.Metadata.Generation, SpecDigest: digest(d.Spec), TemplateDigest: digest(template), DeploymentReplicas: int(d.Spec["replicas"].(float64))}
	raw, err = k.request(ctx, "GET", "/apis/autoscaling/v2/namespaces/"+namespace+"/horizontalpodautoscalers", nil)
	if err != nil {
		return s, err
	}
	hpas, ok := raw["items"].([]any)
	if !ok {
		return s, fmt.Errorf("MALFORMED_REPAIR_HPA_LIST")
	}
	for _, item := range hpas {
		ref := mapped(mapped(mapped(item)["spec"])["scaleTargetRef"])
		if ref["kind"] == "Deployment" && ref["name"] == repairName {
			return s, fmt.Errorf("AUTOSCALER_OWNS_REPAIR_BASELINE")
		}
	}
	raw, err = k.request(ctx, "GET", "/apis/policy/v1/namespaces/"+namespace+"/poddisruptionbudgets/"+repairName, nil)
	if err != nil {
		return s, err
	}
	pdb, err := objectFrom(raw)
	if err != nil {
		return s, err
	}
	if pdb.Metadata.Name != repairName || pdb.Spec["minAvailable"] != float64(1) || pdb.Spec["maxUnavailable"] != nil || pdb.Spec["unhealthyPodEvictionPolicy"] != "IfHealthyBudget" ||
		digest(pdb.Spec["selector"]) != digest(map[string]any{"matchLabels": map[string]string{"app": repairName}}) || pdb.Status.ObservedGeneration != pdb.Metadata.Generation || pdb.Status.ExpectedPods != 2 {
		return s, fmt.Errorf("DISRUPTION_PROTECTION_NOT_PROVEN")
	}
	s.PDBUID = pdb.Metadata.UID
	s.PDBDigest = digest(pdb.Spec)
	s.CurrentHealthy = pdb.Status.CurrentHealthy
	s.DesiredHealthy = pdb.Status.DesiredHealthy
	raw, err = k.request(ctx, "GET", "/apis/apps/v1/namespaces/"+namespace+"/replicasets?labelSelector=app%3Drepair-once", nil)
	if err != nil {
		return s, err
	}
	items, ok := raw["items"].([]any)
	if !ok {
		return s, fmt.Errorf("MALFORMED_REPLICASET_LIST")
	}
	owners := map[string]bool{}
	for _, v := range items {
		rs, err := objectFrom(v)
		if err != nil {
			return s, err
		}
		for _, o := range rs.Metadata.Owners {
			if o.Controller && o.Kind == "Deployment" && o.Name == repairName && o.UID == d.Metadata.UID && digest(mapped(rs.Spec["template"])["spec"]) == digest(template["spec"]) {
				owners[rs.Metadata.UID] = true
			}
		}
	}
	raw, err = k.request(ctx, "GET", "/api/v1/namespaces/"+namespace+"/pods?labelSelector=app%3Drepair-once", nil)
	if err != nil {
		return s, err
	}
	items, ok = raw["items"].([]any)
	if !ok {
		return s, fmt.Errorf("MALFORMED_POD_LIST")
	}
	for _, v := range items {
		p, err := objectFrom(v)
		if err != nil {
			return s, err
		}
		if !repairPodName.MatchString(p.Metadata.Name) || !safeRepairSpec(p.Spec, k.image) {
			return s, fmt.Errorf("UNSAFE_REPAIR_POD")
		}
		view := RepairPod{Name: p.Metadata.Name, UID: p.Metadata.UID, Version: p.Metadata.Version, Deleting: p.Metadata.Deleting != nil, Phase: p.Status.Phase}
		for _, o := range p.Metadata.Owners {
			if o.Controller && o.Kind == "ReplicaSet" && owners[o.UID] {
				view.Owner = o.UID
			}
		}
		if view.Owner == "" {
			return s, fmt.Errorf("FOREIGN_REPAIR_OWNER")
		}
		for _, c := range p.Status.Conditions {
			if c.Type == "Ready" && c.Status == "True" {
				view.Ready = true
			}
		}
		if len(p.Status.Containers) == 1 {
			c := p.Status.Containers[0]
			view.Fault = (c.Last.Terminated != nil && c.Last.Terminated.ExitCode == 23) || (c.State.Terminated != nil && c.State.Terminated.ExitCode == 23)
		}
		s.Pods = append(s.Pods, view)
	}
	return s, nil
}

func repairCandidate(s RepairSnapshot) (RepairPod, error) {
	var candidate RepairPod
	ready := 0
	if len(s.Pods) != 2 || s.CurrentHealthy < 1 || s.DesiredHealthy != 1 {
		return candidate, fmt.Errorf("INSUFFICIENT_HEALTHY_CAPACITY")
	}
	for _, p := range s.Pods {
		if p.Deleting || p.Phase != "Running" {
			return candidate, fmt.Errorf("REPAIR_ALREADY_CONVERGING")
		}
		if p.Ready {
			ready++
		} else if p.Fault {
			candidate = p
		}
	}
	if ready == 2 {
		return candidate, fmt.Errorf("NO_REPAIR_NEEDED")
	}
	if ready != 1 || candidate.UID == "" {
		return candidate, fmt.Errorf("NO_SAFE_REPAIR_CANDIDATE")
	}
	return candidate, nil
}

func (k *RepairKube) Evict(ctx context.Context, p RepairPod) error {
	if !repairPodName.MatchString(p.Name) || p.UID == "" || p.Version == "" || p.Ready || !p.Fault || p.Deleting {
		return fmt.Errorf("EVICTION_SCOPE_DENIED")
	}
	body := evictionBody(p)
	_, err := k.request(ctx, http.MethodPost, "/api/v1/namespaces/"+namespace+"/pods/"+p.Name+"/eviction", body)
	return err
}

func evictionBody(p RepairPod) map[string]any {
	return map[string]any{"apiVersion": "policy/v1", "kind": "Eviction", "metadata": map[string]string{"namespace": namespace, "name": p.Name}, "deleteOptions": map[string]any{"preconditions": map[string]string{"uid": p.UID, "resourceVersion": p.Version}}}
}
