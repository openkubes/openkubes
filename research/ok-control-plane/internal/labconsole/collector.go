package labconsole

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"time"

	apps "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok236/executor/operatorui"
)

func (b *Backend) Collect(ctx context.Context) ([]operatorui.Workload, error) {
	if err := b.cluster.owned(ctx); err != nil {
		return nil, err
	}
	reader := b.cluster.reader
	deployments, err := reader.AppsV1().Deployments(labNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	sets, err := reader.AppsV1().ReplicaSets(labNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	pods, err := reader.CoreV1().Pods(labNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	events, err := reader.CoreV1().Events(labNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	return projectWorkloads(deployments.Items, sets.Items, pods.Items, events.Items), nil
}

func (b *Backend) Diagnose(ctx context.Context, name string) (string, error) {
	if !deploymentPattern.MatchString(name) {
		return "", errors.New("invalid incident deployment")
	}
	prompt := "Investigate deployment " + name + " in kagent-lab with live evidence."
	t, err := b.client.send(ctx, "lab-incident", message{Parts: []textPart{{Kind: "text", Text: prompt}}}, true)
	if err != nil {
		return "", err
	}
	if t.Status.State != "completed" || t.report(true, 4000) == "" {
		return "", errors.New("native diagnosis did not complete")
	}
	return t.report(true, 4000), nil
}

func podReady(p core.Pod) bool {
	for _, condition := range p.Status.Conditions {
		if condition.Type == core.PodReady && condition.Status == core.ConditionTrue {
			return true
		}
	}
	return false
}

func replicas(d apps.Deployment) int {
	if d.Spec.Replicas == nil {
		return 1
	}
	return int(*d.Spec.Replicas)
}

func warningTime(e core.Event) time.Time {
	if !e.LastTimestamp.IsZero() {
		return e.LastTimestamp.Time
	}
	if !e.EventTime.IsZero() {
		return e.EventTime.Time
	}
	return e.CreationTimestamp.Time
}

func projectWorkloads(deployments []apps.Deployment, sets []apps.ReplicaSet, pods []core.Pod, events []core.Event) []operatorui.Workload {
	depSets := map[types.UID][]types.UID{}
	setPods := map[types.UID][]core.Pod{}
	warnings := map[types.UID][]core.Event{}
	for _, s := range sets {
		if owner := metav1.GetControllerOf(&s); s.Namespace == labNamespace && owner != nil && owner.Kind == "Deployment" && owner.UID != "" {
			depSets[owner.UID] = append(depSets[owner.UID], s.UID)
		}
	}
	for _, p := range pods {
		if owner := metav1.GetControllerOf(&p); p.Namespace == labNamespace && p.DeletionTimestamp == nil && owner != nil && owner.Kind == "ReplicaSet" && owner.UID != "" {
			setPods[owner.UID] = append(setPods[owner.UID], p)
		}
	}
	for _, e := range events {
		if e.Namespace == labNamespace && e.Type == core.EventTypeWarning && e.InvolvedObject.UID != "" {
			warnings[e.InvolvedObject.UID] = append(warnings[e.InvolvedObject.UID], e)
		}
	}
	out := make([]operatorui.Workload, 0, len(deployments))
	for _, d := range deployments {
		if d.Namespace != labNamespace || d.DeletionTimestamp != nil || d.UID == "" {
			continue
		}
		w := operatorui.Workload{Name: d.Name, UID: string(d.UID), Generation: d.Generation, Observed: d.Status.ObservedGeneration,
			Desired: replicas(d), Ready: int(d.Status.ReadyReplicas), Updated: int(d.Status.UpdatedReplicas),
			GitOps: policy.GitOpsHeuristic(d.Labels, d.Annotations), Pods: []operatorui.WorkloadPod{}}
		for _, c := range d.Status.Conditions {
			w.Blocked = w.Blocked || (c.Type == apps.DeploymentProgressing && c.Status == core.ConditionFalse)
		}
		relevant := slices.Clone(warnings[d.UID])
		for _, uid := range depSets[d.UID] {
			relevant = append(relevant, warnings[uid]...)
			for _, p := range setPods[uid] {
				relevant = append(relevant, warnings[p.UID]...)
				w.Pods = append(w.Pods, projectPod(p))
			}
		}
		sort.SliceStable(relevant, func(i, j int) bool { return warningTime(relevant[i]).After(warningTime(relevant[j])) })
		eventSummaries := make([]map[string]any, 0, min(6, len(relevant)))
		for _, e := range relevant[:min(6, len(relevant))] {
			eventSummaries = append(eventSummaries, map[string]any{"reason": e.Reason, "object": e.InvolvedObject.Name, "count": max(1, e.Count), "at": warningTime(e)})
		}
		resources := make([]map[string]any, 0, len(d.Spec.Template.Spec.Containers))
		for _, c := range d.Spec.Template.Spec.Containers {
			requests, limits := c.Resources.Requests, c.Resources.Limits
			if requests == nil {
				requests = core.ResourceList{}
			}
			if limits == nil {
				limits = core.ResourceList{}
			}
			resources = append(resources, map[string]any{"name": c.Name, "requests": requests, "limits": limits})
		}
		w.Warnings, _ = json.Marshal(eventSummaries)
		w.Resources, _ = json.Marshal(resources)
		out = append(out, w)
	}
	return out
}

func projectPod(p core.Pod) operatorui.WorkloadPod {
	out := operatorui.WorkloadPod{Name: p.Name, Ready: podReady(p), Phase: string(p.Status.Phase), Reasons: []string{}}
	for _, entries := range [][]core.ContainerStatus{p.Status.InitContainerStatuses, p.Status.ContainerStatuses} {
		for _, status := range entries {
			if s := status.State.Waiting; s != nil && s.Reason != "" && s.Reason != "Completed" {
				out.Reasons = append(out.Reasons, s.Reason)
			}
			for _, t := range []*core.ContainerStateTerminated{status.State.Terminated, status.LastTerminationState.Terminated} {
				if t != nil && t.Reason != "" && t.Reason != "Completed" {
					out.Reasons = append(out.Reasons, t.Reason)
				}
			}
		}
	}
	slices.Sort(out.Reasons)
	out.Reasons = slices.Compact(out.Reasons)
	return out
}
