package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

const repairName = "repair-once"
const repairAction = "evict_unhealthy_owned_pod"
const repairCommand = "while [ ! -f /lab/fault ]; do sleep 1; done; exit 23"
const repairIdentity = "system:serviceaccount:kagent-execution:lab-repair-executor"
const repairVerifierIdentity = "system:serviceaccount:kagent-execution:lab-repair-verifier"

var repairResourceName = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)

func repairPodPattern(name string) string {
	return "^" + regexp.QuoteMeta(name) + "-[a-z0-9]+-[a-z0-9]+$"
}

type repairMeta struct {
	Name        string            `json:"name"`
	Namespace   string            `json:"namespace"`
	UID         string            `json:"uid"`
	Version     string            `json:"resourceVersion"`
	Generation  int64             `json:"generation"`
	Deleting    *time.Time        `json:"deletionTimestamp"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	Owners      []struct {
		Kind, Name, UID string
		Controller      bool
	} `json:"ownerReferences"`
}
type repairObject struct {
	Metadata repairMeta     `json:"metadata"`
	Spec     map[string]any `json:"spec"`
	Status   struct {
		Phase              string `json:"phase"`
		ObservedGeneration int64  `json:"observedGeneration"`
		UpdatedReplicas    int    `json:"updatedReplicas"`
		ReadyReplicas      int    `json:"readyReplicas"`
		CurrentHealthy     int    `json:"currentHealthy"`
		DesiredHealthy     int    `json:"desiredHealthy"`
		ExpectedPods       int    `json:"expectedPods"`
		Conditions         []struct {
			Type, Status       string
			LastTransitionTime time.Time
		} `json:"conditions"`
		Containers []struct {
			Name  string `json:"name"`
			State struct {
				Waiting    *struct{ Reason string }
				Terminated *struct {
					ExitCode int
					Reason   string
				}
			} `json:"state"`
			Last struct {
				Terminated *struct {
					ExitCode int
					Reason   string
				}
			} `json:"lastState"`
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
	Failure  string `json:"failure,omitempty"`
	Deleting bool   `json:"deleting"`
	Phase    string `json:"phase"`
}
type RepairSnapshot struct {
	DeploymentName     string      `json:"deployment_name,omitempty"`
	Binding            string      `json:"binding,omitempty"`
	DemoFault          bool        `json:"demo_fault_supported,omitempty"`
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
	Observe(context.Context, string) (RepairSnapshot, error)
	Evict(context.Context, string, RepairPod) error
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

func safeRepairSpec(s map[string]any) bool {
	if s["automountServiceAccountToken"] != false {
		return false
	}
	for _, key := range []string{"hostNetwork", "hostPID", "hostIPC", "shareProcessNamespace"} {
		if s[key] != nil && s[key] != false {
			return false
		}
	}
	for _, key := range []string{"initContainers", "ephemeralContainers", "imagePullSecrets"} {
		if v, _ := s[key].([]any); len(v) > 0 {
			return false
		}
	}
	volumes, _ := s["volumes"].([]any)
	for _, item := range volumes {
		v := mapped(item)
		if len(v) != 2 || v["emptyDir"] == nil {
			return false
		}
	}
	containers, _ := s["containers"].([]any)
	if len(containers) == 0 {
		return false
	}
	for _, item := range containers {
		c := mapped(item)
		sc := mapped(c["securityContext"])
		if sc["privileged"] == true || sc["allowPrivilegeEscalation"] != false ||
			sc["readOnlyRootFilesystem"] != true || digest(mapped(sc["capabilities"])["drop"]) != digest([]string{"ALL"}) {
			return false
		}
		if added, _ := mapped(sc["capabilities"])["add"].([]any); len(added) > 0 {
			return false
		}
		if sources, _ := c["envFrom"].([]any); len(sources) > 0 {
			return false
		}
		if env, _ := c["env"].([]any); len(env) > 0 {
			for _, item := range env {
				if mapped(item)["valueFrom"] != nil {
					return false
				}
			}
		}
	}
	return true
}

func repairLabelSelector(selector map[string]any) (string, bool) {
	labels := mapped(selector["matchLabels"])
	if len(labels) == 0 || len(selector) != 1 {
		return "", false
	}
	pairs := make([]string, 0, len(labels))
	for key, value := range labels {
		s, ok := value.(string)
		if !ok {
			return "", false
		}
		pairs = append(pairs, key+"="+s)
	}
	sort.Strings(pairs)
	return url.QueryEscape(strings.Join(pairs, ",")), true
}

func (k *RepairKube) Observe(ctx context.Context, name string) (RepairSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var s RepairSnapshot
	if !repairResourceName.MatchString(name) {
		return s, fmt.Errorf("INVALID_REPAIR_DEPLOYMENT")
	}
	raw, err := k.request(ctx, "GET", "/apis/apps/v1/namespaces/"+namespace+"/deployments/"+name, nil)
	if err != nil {
		return s, err
	}
	d, err := objectFrom(raw)
	if err != nil {
		return s, err
	}
	if gitOpsObject(d.Metadata) {
		return s, fmt.Errorf("GITOPS_MANAGED: repair the declared state in the source repository")
	}
	template := mapped(d.Spec["template"])
	replicas, _ := d.Spec["replicas"].(float64)
	selector, ok := repairLabelSelector(mapped(d.Spec["selector"]))
	if d.Metadata.Name != name || d.Metadata.Deleting != nil || d.Spec["paused"] == true {
		return s, fmt.Errorf("DEPLOYMENT_UNAVAILABLE: resume or recreate the deployment before enabling repair")
	}
	if replicas < 2 {
		return s, fmt.Errorf("INSUFFICIENT_REPLICAS: scale to at least two replicas and wait until they are Ready")
	}
	if !ok {
		return s, fmt.Errorf("UNSUPPORTED_SELECTOR: use nonempty matchLabels for this repair policy")
	}
	if !safeRepairSpec(mapped(template["spec"])) {
		return s, fmt.Errorf("UNSAFE_POD_TEMPLATE: repair requires stateless, unprivileged Pods with token mounting disabled")
	}
	if d.Status.ObservedGeneration != d.Metadata.Generation || d.Status.UpdatedReplicas != int(replicas) {
		return s, fmt.Errorf("ROLLOUT_NOT_STABLE: %d of %d replicas use the current template; inspect rollout status and readiness probes", d.Status.UpdatedReplicas, int(replicas))
	}
	s = RepairSnapshot{DeploymentName: name, At: time.Now().UTC(), DeploymentUID: d.Metadata.UID, Generation: d.Metadata.Generation,
		SpecDigest: digest(d.Spec), TemplateDigest: digest(template), DeploymentReplicas: int(replicas)}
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
		if ref["kind"] == "Deployment" && ref["name"] == name {
			return s, fmt.Errorf("AUTOSCALER_OWNS_REPAIR_BASELINE")
		}
	}
	raw, err = k.request(ctx, "GET", "/apis/policy/v1/namespaces/"+namespace+"/poddisruptionbudgets/"+name, nil)
	if err != nil {
		var status APIStatusError
		if errors.As(err, &status) && status.Code == http.StatusNotFound {
			if d.Status.ReadyReplicas != int(replicas) {
				return s, fmt.Errorf("PDB_SETUP_WAIT_FOR_READY: %s has %d/%d Ready replicas. Establish a healthy rollout before setting up HOTL protection", name, d.Status.ReadyReplicas, int(replicas))
			}
			return s, fmt.Errorf("PDB_MISSING: create a PodDisruptionBudget for %s before granting repair", name)
		}
		return s, err
	}
	pdb, err := objectFrom(raw)
	if err != nil {
		return s, err
	}
	if pdb.Metadata.Name != name || pdb.Metadata.Deleting != nil ||
		(pdb.Spec["unhealthyPodEvictionPolicy"] != nil && pdb.Spec["unhealthyPodEvictionPolicy"] != "IfHealthyBudget") ||
		digest(pdb.Spec["selector"]) != digest(d.Spec["selector"]) ||
		pdb.Status.ObservedGeneration != pdb.Metadata.Generation || pdb.Status.ExpectedPods != int(replicas) || pdb.Status.DesiredHealthy < 1 {
		return s, fmt.Errorf("DISRUPTION_PROTECTION_NOT_PROVEN: check that the PDB matches the deployment and its status is current")
	}
	s.PDBUID = pdb.Metadata.UID
	s.PDBDigest = digest(pdb.Spec)
	s.CurrentHealthy = pdb.Status.CurrentHealthy
	s.DesiredHealthy = pdb.Status.DesiredHealthy
	raw, err = k.request(ctx, "GET", "/apis/apps/v1/namespaces/"+namespace+"/replicasets?labelSelector="+selector, nil)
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
			if o.Controller && o.Kind == "Deployment" && o.Name == name && o.UID == d.Metadata.UID && digest(mapped(rs.Spec["template"])["spec"]) == digest(template["spec"]) {
				owners[rs.Metadata.UID] = true
			}
		}
	}
	raw, err = k.request(ctx, "GET", "/api/v1/namespaces/"+namespace+"/pods?labelSelector="+selector, nil)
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
		if !regexp.MustCompile(repairPodPattern(name)).MatchString(p.Metadata.Name) || !safeRepairSpec(p.Spec) {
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
			if c.Type == "Ready" {
				view.Ready = c.Status == "True"
				if c.Status == "False" && !c.LastTransitionTime.IsZero() && s.At.Sub(c.LastTransitionTime) >= 30*time.Second {
					view.Failure = "persistent-readiness-failure"
				}
			}
		}
		for _, c := range p.Status.Containers {
			if c.State.Waiting != nil && c.State.Waiting.Reason == "CrashLoopBackOff" {
				view.Failure = "crash-loop"
			}
			view.Fault = view.Fault || (c.Last.Terminated != nil && c.Last.Terminated.ExitCode == 23) || (c.State.Terminated != nil && c.State.Terminated.ExitCode == 23)
			if c.Last.Terminated != nil && c.Last.Terminated.Reason == "OOMKilled" {
				view.Failure = "oom-killed"
			}
		}
		s.Pods = append(s.Pods, view)
	}
	s.Binding = digest([]string{name, s.DeploymentUID, s.SpecDigest, s.PDBUID, s.PDBDigest})
	spec := mapped(template["spec"])
	containers, _ := spec["containers"].([]any)
	if len(containers) == 1 {
		c := mapped(containers[0])
		s.DemoFault = c["name"] == "worker" && c["image"] == k.image &&
			digest(c["command"]) == digest([]string{"/bin/sh", "-ec", repairCommand}) &&
			digest(c["volumeMounts"]) == digest([]any{map[string]any{"name": "state", "mountPath": "/lab"}})
	}
	return s, nil
}

func repairCandidate(s RepairSnapshot) (RepairPod, error) {
	var candidate RepairPod
	ready := 0
	if len(s.Pods) < 2 || (s.DeploymentReplicas > 0 && len(s.Pods) != s.DeploymentReplicas) || s.DesiredHealthy < 1 || s.CurrentHealthy < s.DesiredHealthy {
		return candidate, fmt.Errorf("INSUFFICIENT_HEALTHY_CAPACITY")
	}
	for _, p := range s.Pods {
		if p.Deleting || p.Phase != "Running" {
			return candidate, fmt.Errorf("REPAIR_ALREADY_CONVERGING")
		}
		if p.Ready {
			ready++
		} else if p.Fault || p.Failure != "" {
			candidate = p
		}
	}
	if ready == len(s.Pods) {
		return candidate, fmt.Errorf("NO_REPAIR_NEEDED")
	}
	if ready != len(s.Pods)-1 || ready < s.DesiredHealthy || candidate.UID == "" {
		return candidate, fmt.Errorf("NO_SAFE_REPAIR_CANDIDATE")
	}
	return candidate, nil
}

func (k *RepairKube) Evict(ctx context.Context, name string, p RepairPod) error {
	if !repairResourceName.MatchString(name) || !regexp.MustCompile(repairPodPattern(name)).MatchString(p.Name) || p.UID == "" || p.Version == "" || p.Ready || (!p.Fault && p.Failure == "") || p.Deleting {
		return fmt.Errorf("EVICTION_SCOPE_DENIED")
	}
	body := evictionBody(p)
	_, err := k.request(ctx, http.MethodPost, "/api/v1/namespaces/"+namespace+"/pods/"+p.Name+"/eviction", body)
	return err
}

func evictionBody(p RepairPod) map[string]any {
	return map[string]any{"apiVersion": "policy/v1", "kind": "Eviction", "metadata": map[string]string{"namespace": namespace, "name": p.Name}, "deleteOptions": map[string]any{"preconditions": map[string]string{"uid": p.UID, "resourceVersion": p.Version}}}
}
