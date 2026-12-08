package main

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func gitOpsManaged(label, annotation func(string) (string, bool)) bool {
	for _, key := range []string{
		"argocd.argoproj.io/instance",
		"kustomize.toolkit.fluxcd.io/name",
		"helm.toolkit.fluxcd.io/name",
	} {
		if _, exists := label(key); exists {
			return true
		}
	}
	for _, key := range []string{"argocd.argoproj.io/tracking-id", "meta.helm.sh/release-name"} {
		if _, exists := annotation(key); exists {
			return true
		}
	}
	value, _ := label("app.kubernetes.io/managed-by")
	return value == "Helm"
}

func gitOpsMetadata(meta map[string]any) bool {
	lookup := func(field string) func(string) (string, bool) {
		values := mapped(meta[field])
		return func(key string) (string, bool) { v, ok := values[key].(string); return v, ok }
	}
	return gitOpsManaged(lookup("labels"), lookup("annotations"))
}

func gitOpsObject(meta repairMeta) bool {
	lookup := func(values map[string]string) func(string) (string, bool) {
		return func(key string) (string, bool) { v, ok := values[key]; return v, ok }
	}
	return gitOpsManaged(lookup(meta.Labels), lookup(meta.Annotations))
}

type workloadDiagnosis struct {
	rolloutFacts
	Events     []map[string]string `json:"event_reasons"`
	Resources  []map[string]any    `json:"configured_resources"`
	LogSignals []map[string]any    `json:"log_signals"`
}

func (k *KubeAPI) diagnose(ctx context.Context, name string) (workloadDiagnosis, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	facts, err := k.rolloutFacts(ctx, name)
	d := workloadDiagnosis{rolloutFacts: facts}
	if err != nil {
		return d, err
	}
	containers, _ := mapped(mapped(facts.object.Spec["template"])["spec"])["containers"].([]any)
	for _, entry := range containers {
		container := mapped(entry)
		d.Resources = append(d.Resources, map[string]any{"container": container["name"], "resources": container["resources"]})
	}
	d.Events = k.warningReasons(ctx, facts.object.Metadata.UID)
	for _, pod := range facts.Pods {
		unready := false
		for _, c := range pod.Status.Conditions {
			unready = unready || (c.Type == "Ready" && c.Status == "False")
		}
		if !unready {
			continue
		}
		d.Events = append(d.Events, k.warningReasons(ctx, pod.Metadata.UID)...)
		for _, c := range pod.Status.Containers {
			if len(d.LogSignals) == 2 {
				return d, nil
			}
			if c.Name == "" || !repairResourceName.MatchString(pod.Metadata.Name) {
				continue
			}
			path := "/api/v1/namespaces/" + namespace + "/pods/" + pod.Metadata.Name + "/log"
			q := url.Values{"container": {c.Name}, "tailLines": {"30"}, "limitBytes": {"4096"}}
			if c.Last.Terminated != nil {
				q.Set("previous", "true")
			}
			signal := map[string]any{"pod": pod.Metadata.Name, "container": c.Name}
			signal["available"], signal["indicators"] = k.logIndicators(ctx, path+"?"+q.Encode())
			d.LogSignals = append(d.LogSignals, signal)
		}
	}
	return d, nil
}

func (k *KubeAPI) warningReasons(ctx context.Context, uid string) []map[string]string {
	if uid == "" {
		return nil
	}
	q := url.Values{"fieldSelector": {"involvedObject.uid=" + uid + ",type=Warning"}, "limit": {"8"}}
	values, err := k.request(ctx, http.MethodGet, "/api/v1/namespaces/"+namespace+"/events?"+q.Encode(), nil)
	if err != nil {
		return nil
	}
	var warnings []map[string]string
	events, _ := values["items"].([]any)
	for _, item := range events {
		e := mapped(item)
		reason, _ := e["reason"].(string)
		if reason == "" || len(reason) > 100 {
			continue
		}
		object, _ := mapped(e["involvedObject"])["name"].(string)
		warnings = append(warnings, map[string]string{"object": object, "reason": reason})
	}
	return warnings
}

func (k *KubeAPI) logIndicators(ctx context.Context, path string) (bool, []string) {
	response, err := k.response(ctx, http.MethodGet, path, nil)
	if err != nil {
		return false, nil
	}
	defer response.Body.Close()
	log, err := io.ReadAll(io.LimitReader(response.Body, 4096))
	if err != nil {
		return false, nil
	}
	data := strings.ToLower(string(log))
	var hits []string
	for _, record := range []struct{ text, label string }{
		{"no such file", "missing file"}, {"permission denied", "permission denied"},
		{"connection refused", "connection refused"}, {"out of memory", "memory allocation failure"},
		{"panic:", "application panic"}, {"fatal", "fatal log entry"}, {"timeout", "timeout"},
		{"address already in use", "address already in use"},
	} {
		if strings.Contains(data, record.text) {
			hits = append(hits, record.label)
		}
	}
	return true, hits
}
