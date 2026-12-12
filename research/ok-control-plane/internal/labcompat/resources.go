package labcompat

import (
	"context"
	"fmt"
	"slices"
	"time"

	"openkubes.org/research/ok-control-plane/internal/engine"
)

var diagnosticKinds = []string{"ReplicaSet", "DaemonSet", "Service", "Ingress"}

// ResourceEvidence exposes bounded facts from a read identity. It is neither
// a proposal nor evidence that an application or route was exercised.
type ResourceEvidence struct {
	Kind       string         `json:"kind"`
	Namespace  string         `json:"namespace"`
	Name       string         `json:"name"`
	UID        string         `json:"uid"`
	ObservedAt time.Time      `json:"observed_at"`
	Facts      map[string]any `json:"facts"`
}

func InspectResource(ctx context.Context, reader engine.LiveReader, kind, name string) (ResourceEvidence, error) {
	if !slices.Contains(diagnosticKinds, kind) || !resourceName.MatchString(name) {
		return ResourceEvidence{}, fmt.Errorf("SCOPE_DENIED: choose a named ReplicaSet, DaemonSet, Service or Ingress in %s", labNamespace)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	o, err := reader.Get(ctx, kind, labNamespace, name)
	if err != nil {
		return ResourceEvidence{}, err
	}
	uid := str(o, "metadata", "uid")
	if str(o, "metadata", "namespace") != labNamespace || str(o, "metadata", "name") != name || uid == "" {
		return ResourceEvidence{}, fmt.Errorf("unexpected resource observation")
	}
	managed := gitOpsManaged(o) || str(o, "metadata", "labels", "app.kubernetes.io/managed-by") == "Helm"
	deleting := field(o, "metadata", "deletionTimestamp") != nil
	facts := map[string]any{"gitops_managed": managed, "deleting": deleting}
	switch kind {
	case "ReplicaSet", "DaemonSet":
		err = inspectController(ctx, reader, o, kind, name, uid, facts)
	case "Service":
		err = inspectService(ctx, reader, o, name, uid, facts)
	case "Ingress":
		inspectIngress(o, facts)
		facts["backend_change_supported"] = IngressTarget(name) && !managed && !deleting
	}
	if err != nil {
		return ResourceEvidence{}, err
	}
	return ResourceEvidence{Kind: kind, Namespace: labNamespace, Name: name, UID: uid, ObservedAt: time.Now().UTC(), Facts: facts}, nil
}

func inspectController(ctx context.Context, reader engine.LiveReader, o engine.Object, kind, name, uid string, facts map[string]any) error {
	facts["generation"] = integer(o, "metadata", "generation")
	facts["observed_generation"] = integer(o, "status", "observedGeneration")
	if kind == "ReplicaSet" {
		facts["desired_replicas"] = field(o, "spec", "replicas")
		facts["ready_replicas"] = integer(o, "status", "readyReplicas")
		facts["available_replicas"] = integer(o, "status", "availableReplicas")
		if owner, ownerUID := controller(o, "Deployment"); ownerUID != "" {
			facts["owner_deployment"] = map[string]string{"name": owner, "uid": ownerUID}
		}
	} else {
		facts["desired_scheduled"] = integer(o, "status", "desiredNumberScheduled")
		facts["ready_scheduled"] = integer(o, "status", "numberReady")
		facts["updated_scheduled"] = integer(o, "status", "updatedNumberScheduled")
		facts["misscheduled"] = integer(o, "status", "numberMisscheduled")
	}
	selector := map[string]string{}
	for k, v := range object(field(o, "spec", "selector", "matchLabels")) {
		if value, ok := v.(string); ok {
			selector[k] = value
		}
	}
	pods, err := reader.List(ctx, "Pod", labNamespace, selector)
	if err != nil {
		return err
	}
	samples := make([]map[string]any, 0)
	owned := 0
	for _, pod := range pods {
		owner, ownerUID := controller(pod, kind)
		if str(pod, "metadata", "namespace") != labNamespace || owner != name || ownerUID != uid {
			continue
		}
		owned++
		if len(samples) < 12 {
			samples = append(samples, map[string]any{
				"name": str(pod, "metadata", "name"), "phase": str(pod, "status", "phase"),
				"node":     str(pod, "spec", "nodeName"),
				"deleting": field(pod, "metadata", "deletionTimestamp") != nil,
				"ready": slices.ContainsFunc(array(field(pod, "status", "conditions")), func(v any) bool {
					c := object(v)
					return c["type"] == "Ready" && c["status"] == "True"
				}),
			})
		}
	}
	facts["owned_pods"], facts["pod_sample"] = owned, samples
	return nil
}

func inspectService(ctx context.Context, reader engine.LiveReader, o engine.Object, name, uid string, facts map[string]any) error {
	facts["type"] = str(o, "spec", "type")
	facts["selector"] = field(o, "spec", "selector")
	facts["publish_not_ready_addresses"] = field(o, "spec", "publishNotReadyAddresses") == true
	ports := make([]map[string]any, 0)
	servicePorts := array(field(o, "spec", "ports"))
	for _, entry := range servicePorts[:min(12, len(servicePorts))] {
		port := object(entry)
		ports = append(ports, map[string]any{"name": port["name"], "protocol": port["protocol"], "port": port["port"], "target_port": port["targetPort"]})
	}
	facts["ports"] = ports
	const serviceLabel = "kubernetes.io/service-name"
	endpointSlices, err := reader.List(ctx, "EndpointSlice", labNamespace, map[string]string{serviceLabel: name})
	if err != nil {
		return err
	}
	owned, unmanaged, ready, unready, unknown := 0, 0, 0, 0, 0
	for _, slice := range endpointSlices {
		if str(slice, "metadata", "namespace") != labNamespace || str(slice, "metadata", "labels", serviceLabel) != name {
			continue
		}
		refs := array(field(slice, "metadata", "ownerReferences"))
		if !slices.ContainsFunc(refs, func(ref any) bool {
			r := object(ref)
			return r["kind"] == "Service" && r["name"] == name && r["uid"] == uid
		}) {
			unmanaged++
			continue
		}
		owned++
		for _, endpoint := range array(field(slice, "endpoints")) {
			switch field(object(endpoint), "conditions", "ready") {
			case true:
				ready++
			case false:
				unready++
			default:
				unknown++
			}
		}
	}
	facts["owned_endpoint_slices"], facts["other_labeled_slices"] = owned, unmanaged
	facts["ready_endpoint_entries"], facts["unready_endpoint_entries"], facts["endpoint_entries_without_readiness"] = ready, unready, unknown
	return nil
}

func inspectIngress(o engine.Object, facts map[string]any) {
	facts["class"] = str(o, "spec", "ingressClassName")
	routes := make([]map[string]any, 0)
	total := 0
	add := func(host, path, pathType string, backend any) {
		total++
		if len(routes) == 16 {
			return
		}
		b := object(backend)
		routes = append(routes, map[string]any{"host": host, "path": path, "path_type": pathType,
			"service": str(b, "service", "name"), "service_port": field(b, "service", "port"), "resource_kind": str(b, "resource", "kind")})
	}
	if backend := field(o, "spec", "defaultBackend"); backend != nil {
		add("", "", "default", backend)
	}
	for _, entry := range array(field(o, "spec", "rules")) {
		rule := object(entry)
		for _, pathEntry := range array(field(rule, "http", "paths")) {
			path := object(pathEntry)
			add(str(rule, "host"), str(path, "path"), str(path, "pathType"), path["backend"])
		}
	}
	facts["route_count"], facts["routes"] = total, routes
}

func object(v any) map[string]any {
	o, _ := v.(map[string]any)
	return o
}

func array(v any) []any {
	a, _ := v.([]any)
	return a
}

func InspectResourceTool() any {
	return map[string]any{
		"name": "inspect_resource", "description": "Read bounded evidence for a ReplicaSet, DaemonSet, Service or Ingress in kagent-lab.",
		"inputSchema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"kind", "name"},
			"properties": map[string]any{
				"kind": map[string]any{"type": "string", "enum": slices.Clone(diagnosticKinds)},
				"name": map[string]string{"type": "string"},
			}},
	}
}
