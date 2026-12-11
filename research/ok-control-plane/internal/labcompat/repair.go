package labcompat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"time"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/jcs"
	"openkubes.org/research/ok-control-plane/internal/remote"
)

// Old repair tier constants (executor/repair_kubernetes.go).
const (
	repairName             = "repair-once"
	repairAction           = "evict_unhealthy_owned_pod"
	repairCommand          = "while [ ! -f /lab/fault ]; do sleep 1; done; exit 23"
	RepairExecutorIdentity = "system:serviceaccount:kagent-execution:lab-repair-executor"
	RepairVerifierIdentity = "system:serviceaccount:kagent-execution:lab-repair-verifier"
)

// RepairPod is one Pod of the old repair snapshot.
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

// RepairSnapshot is the old repair observation of one Deployment.
type RepairSnapshot struct {
	DeploymentName               string      `json:"deployment_name,omitempty"`
	Binding                      string      `json:"binding,omitempty"`
	DemoFault                    bool        `json:"demo_fault_supported,omitempty"`
	At                           time.Time   `json:"at"`
	DeploymentUID                string      `json:"deployment_uid"`
	Generation                   int64       `json:"generation"`
	SpecDigest                   string      `json:"spec_digest"`
	TemplateDigest               string      `json:"template_digest"`
	PDBUID                       string      `json:"pdb_uid"`
	PDBDigest                    string      `json:"pdb_digest"`
	DeploymentReplicas           int         `json:"deployment_desired_replicas,omitempty"`
	DeploymentObservedGeneration int64       `json:"deployment_observed_generation,omitempty"`
	DeploymentReadyReplicas      int         `json:"deployment_ready_replicas,omitempty"`
	DeploymentUpdatedReplicas    int         `json:"deployment_updated_replicas,omitempty"`
	CurrentHealthy               int         `json:"current_healthy"`
	DesiredHealthy               int         `json:"desired_healthy"`
	Pods                         []RepairPod `json:"pods"`
}

// RepairWitness is the old verifier's answer: an unsigned ad hoc read.
type RepairWitness struct {
	Identity string         `json:"identity"`
	Cluster  string         `json:"cluster_uid"`
	At       time.Time      `json:"at"`
	Observed RepairSnapshot `json:"observed"`
}

// RepairObserver reads a repair target the way the old executor and verifier
// did. It is never an input to the engine's authority: the detector plans from
// its own read and the witness verifies with a signed one.
type RepairObserver struct {
	Live         engine.LiveReader
	Identity     string
	ClusterUID   string
	FixtureImage string
	Now          func() time.Time
}

func (o *RepairObserver) now() time.Time {
	if o.Now != nil {
		return o.Now().UTC()
	}
	return time.Now().UTC()
}

func repairDeployment(name string) string {
	if name == "" {
		return repairName
	}
	return name
}

func repairPodPattern(name string) *regexp.Regexp {
	return regexp.MustCompile("^" + regexp.QuoteMeta(name) + "-[a-z0-9]+-[a-z0-9]+$")
}

// Binding is the digest an operator's review is bound to: the same pins the
// engine records for an eviction mandate.
func Binding(deploymentUID, specDigest, pdbUID, pdbDigest string) string {
	raw, _ := json.Marshal(map[string]string{"deployment_uid": deploymentUID, "spec_digest": specDigest,
		"pdb_uid": pdbUID, "pdb_spec_digest": pdbDigest})
	d, _ := jcs.Digest(raw)
	return d
}

func gitOpsManaged(o engine.Object) bool {
	labels, _ := field(o, "metadata", "labels").(map[string]any)
	annotations, _ := field(o, "metadata", "annotations").(map[string]any)
	for _, k := range []string{"argocd.argoproj.io/instance", "kustomize.toolkit.fluxcd.io/name", "helm.toolkit.fluxcd.io/name"} {
		if _, ok := labels[k]; ok {
			return true
		}
	}
	for _, k := range []string{"argocd.argoproj.io/tracking-id", "meta.helm.sh/release-name"} {
		if _, ok := annotations[k]; ok {
			return true
		}
	}
	return false
}

func integer(o engine.Object, path ...string) int {
	n, _ := engine.Integer(o, path...)
	return n
}

func digestOf(v any) string {
	raw, _ := json.Marshal(v)
	d, _ := jcs.Digest(raw)
	return d
}

func controller(o engine.Object, kind string) (string, string) {
	refs, _ := field(o, "metadata", "ownerReferences").([]any)
	for _, item := range refs {
		r, _ := item.(map[string]any)
		if r["controller"] == true && r["kind"] == kind {
			name, _ := r["name"].(string)
			uid, _ := r["uid"].(string)
			return name, uid
		}
	}
	return "", ""
}

// Observe reads Deployment name in the lab namespace with its PDB and Pods,
// with the old error codes and their operator guidance.
func (o *RepairObserver) Observe(ctx context.Context, name string) (RepairSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var s RepairSnapshot
	name = repairDeployment(name)
	if !resourceName.MatchString(name) {
		return s, fmt.Errorf("INVALID_REPAIR_DEPLOYMENT")
	}
	d, err := o.Live.Get(ctx, "Deployment", labNamespace, name)
	if errors.Is(err, engine.ErrNotFound) {
		return s, fmt.Errorf("DEPLOYMENT_NOT_FOUND: %s does not exist in %s", name, labNamespace)
	}
	if err != nil {
		return s, err
	}
	if gitOpsManaged(d) {
		return s, fmt.Errorf("GITOPS_MANAGED: repair the declared state in the source repository")
	}
	template, _ := field(d, "spec", "template").(map[string]any)
	replicas := integer(d, "spec", "replicas")
	matchLabels, _ := field(d, "spec", "selector", "matchLabels").(map[string]any)
	selectorRoot, _ := field(d, "spec", "selector").(map[string]any)
	selector := map[string]string{}
	for k, v := range matchLabels {
		if sv, ok := v.(string); ok {
			selector[k] = sv
		}
	}
	if str(d, "metadata", "name") != name || field(d, "metadata", "deletionTimestamp") != nil || field(d, "spec", "paused") == true {
		return s, fmt.Errorf("DEPLOYMENT_UNAVAILABLE: resume or recreate the deployment before enabling repair")
	}
	if replicas < 2 {
		return s, fmt.Errorf("INSUFFICIENT_REPLICAS: scale to at least two replicas and wait until they are Ready")
	}
	if len(selector) == 0 || len(selector) != len(matchLabels) || len(selectorRoot) != 1 {
		return s, fmt.Errorf("UNSUPPORTED_SELECTOR: use nonempty matchLabels for this repair policy")
	}
	podSpec, _ := template["spec"].(map[string]any)
	if !engine.SafePodSpec(podSpec) {
		return s, fmt.Errorf("UNSAFE_POD_TEMPLATE: repair requires stateless, unprivileged Pods with token mounting disabled")
	}
	gen := integer(d, "metadata", "generation")
	updated := integer(d, "status", "updatedReplicas")
	if integer(d, "status", "observedGeneration") != gen {
		return s, fmt.Errorf("ROLLOUT_NOT_STABLE: %d of %d replicas use the current template; inspect rollout status and readiness probes",
			updated, replicas)
	}
	s = RepairSnapshot{DeploymentName: name, At: o.now(), DeploymentUID: str(d, "metadata", "uid"), Generation: int64(gen),
		SpecDigest: engine.SpecDigest(d), TemplateDigest: engine.TemplateDigest(d), DeploymentReplicas: replicas}
	hpas, err := o.Live.List(ctx, "HorizontalPodAutoscaler", labNamespace, nil)
	if err != nil {
		return s, err
	}
	for _, h := range hpas {
		if str(h, "spec", "scaleTargetRef", "kind") == "Deployment" && str(h, "spec", "scaleTargetRef", "name") == name {
			return s, fmt.Errorf("AUTOSCALER_OWNS_REPAIR_BASELINE")
		}
	}
	pdb, err := o.Live.Get(ctx, "PodDisruptionBudget", labNamespace, name)
	if errors.Is(err, engine.ErrNotFound) {
		if ready := integer(d, "status", "readyReplicas"); ready < 1 || (updated == replicas && ready != replicas) {
			return s, fmt.Errorf("PDB_SETUP_WAIT_FOR_READY: %s has %d/%d Ready replicas. Establish healthy capacity before setting up disruption protection", name, ready, replicas)
		}
		return s, fmt.Errorf("PDB_MISSING: create a PodDisruptionBudget for %s before granting repair", name)
	}
	if err != nil {
		return s, err
	}
	if updated != replicas {
		return s, fmt.Errorf("ROLLOUT_NOT_STABLE: %d of %d replicas use the current template; inspect rollout status and readiness probes", updated, replicas)
	}
	policy := field(pdb, "spec", "unhealthyPodEvictionPolicy")
	if field(pdb, "metadata", "deletionTimestamp") != nil || (policy != nil && policy != "IfHealthyBudget") ||
		digestOf(field(pdb, "spec", "selector")) != digestOf(selectorRoot) ||
		integer(pdb, "status", "observedGeneration") != integer(pdb, "metadata", "generation") ||
		integer(pdb, "status", "expectedPods") != replicas || integer(pdb, "status", "desiredHealthy") < 1 {
		return s, fmt.Errorf("DISRUPTION_PROTECTION_NOT_PROVEN: check that the PDB matches the deployment and its status is current")
	}
	s.PDBUID, s.PDBDigest = str(pdb, "metadata", "uid"), engine.SpecDigest(pdb)
	s.CurrentHealthy, s.DesiredHealthy = integer(pdb, "status", "currentHealthy"), integer(pdb, "status", "desiredHealthy")
	sets, err := o.Live.List(ctx, "ReplicaSet", labNamespace, selector)
	if err != nil {
		return s, err
	}
	owners := map[string]bool{}
	for _, rs := range sets {
		owner, uid := controller(rs, "Deployment")
		if owner == name && uid == s.DeploymentUID && digestOf(field(rs, "spec", "template", "spec")) == digestOf(podSpec) {
			owners[str(rs, "metadata", "uid")] = true
		}
	}
	pods, err := o.Live.List(ctx, "Pod", labNamespace, selector)
	if err != nil {
		return s, err
	}
	pattern := repairPodPattern(name)
	for _, p := range pods {
		spec, _ := field(p, "spec").(map[string]any)
		if !pattern.MatchString(str(p, "metadata", "name")) || !engine.SafePodSpec(spec) {
			return s, fmt.Errorf("UNSAFE_REPAIR_POD")
		}
		v := RepairPod{Name: str(p, "metadata", "name"), UID: str(p, "metadata", "uid"), Version: str(p, "metadata", "resourceVersion"),
			Deleting: field(p, "metadata", "deletionTimestamp") != nil, Phase: str(p, "status", "phase")}
		if _, uid := controller(p, "ReplicaSet"); owners[uid] {
			v.Owner = uid
		}
		if v.Owner == "" {
			return s, fmt.Errorf("FOREIGN_REPAIR_OWNER")
		}
		conditions, _ := field(p, "status", "conditions").([]any)
		for _, item := range conditions {
			c, _ := item.(map[string]any)
			if c["type"] == "Ready" {
				v.Ready = c["status"] == "True"
				at, err := time.Parse(time.RFC3339, fmt.Sprint(c["lastTransitionTime"]))
				if c["status"] == "False" && err == nil && s.At.Sub(at) >= 30*time.Second {
					v.Failure = "persistent-readiness-failure"
				}
			}
		}
		statuses, _ := field(p, "status", "containerStatuses").([]any)
		for _, item := range statuses {
			c, _ := item.(map[string]any)
			if str(c, "state", "waiting", "reason") == "CrashLoopBackOff" {
				v.Failure = "crash-loop"
			}
			for _, term := range []string{"lastState", "state"} {
				if code, ok := engine.Integer(c, term, "terminated", "exitCode"); ok && code == 23 {
					v.Fault = true
				}
			}
			if str(c, "lastState", "terminated", "reason") == "OOMKilled" {
				v.Failure = "oom-killed"
			}
		}
		s.Pods = append(s.Pods, v)
	}
	slices.SortFunc(s.Pods, func(a, b RepairPod) int {
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		return 0
	})
	s.Binding = Binding(s.DeploymentUID, s.SpecDigest, s.PDBUID, s.PDBDigest)
	if containers, _ := podSpec["containers"].([]any); len(containers) == 1 {
		c, _ := containers[0].(map[string]any)
		s.DemoFault = c["name"] == "worker" && o.FixtureImage != "" && c["image"] == o.FixtureImage &&
			digestOf(c["command"]) == digestOf([]string{"/bin/sh", "-ec", repairCommand}) &&
			digestOf(c["volumeMounts"]) == digestOf([]any{map[string]any{"name": "state", "mountPath": "/lab"}})
	}
	return s, nil
}

// Witness reads name and wraps the snapshot as the old verifier did.
func (o *RepairObserver) Witness(ctx context.Context, name string) (RepairWitness, error) {
	s, err := o.Observe(ctx, name)
	if err != nil {
		return RepairWitness{}, err
	}
	return RepairWitness{Identity: o.Identity, Cluster: o.ClusterUID, At: o.now(), Observed: s}, nil
}

// Handler serves the old GET /observe?deployment= for the operator key.
func (o *RepairObserver) Handler(operatorKey string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !remote.Authorized(r, operatorKey) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != "/observe" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		wit, err := o.Witness(r.Context(), r.URL.Query().Get("deployment"))
		if err != nil {
			respond(w, 409, map[string]string{"error": err.Error()})
			return
		}
		respond(w, 200, wit)
	})
}
