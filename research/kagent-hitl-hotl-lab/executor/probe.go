package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

type checkResult struct {
	Name   string `json:"name"`
	Pass   bool   `json:"pass"`
	Status int    `json:"http_status,omitempty"`
}

func probe() {
	ca, err := os.ReadFile("/cluster-ca/ca.crt")
	if err != nil {
		os.Exit(2)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		os.Exit(2)
	}
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}}
	var checks []checkResult
	check := func(name, method, address string, want int) {
		r, err := http.NewRequest(method, address, nil)
		if err != nil {
			checks = append(checks, checkResult{Name: name})
			return
		}
		if address != "https://kubernetes.default.svc/version" {
			if token, err := os.ReadFile("/var/run/secrets/tokens/kagent-token"); err == nil {
				r.Header.Set("Authorization", "Bearer "+string(token))
			}
		}
		resp, err := client.Do(r)
		status := 0
		if err == nil {
			status = resp.StatusCode
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
		}
		checks = append(checks, checkResult{Name: name, Pass: (want == 0 && err != nil) || (want != 0 && err == nil && status == want), Status: status})
	}
	_, err = net.LookupHost("kagent-controller.kagent.svc.cluster.local")
	checks = append(checks, checkResult{Name: "controller DNS resolves independently", Pass: err == nil})
	if os.Getenv("PROBE_PROFILE") == "control" {
		check("unrestricted control reaches controller", "GET", "http://kagent-controller.kagent.svc.cluster.local:8083/api/agents", 200)
		check("unrestricted control reaches API with valid CA", "GET", "https://kubernetes.default.svc/version", 200)
	} else {
		check("agent cannot reach controller management directly", "GET", "http://kagent-controller.kagent.svc.cluster.local:8083/api/agents", 0)
		check("agent cannot reach Kubernetes API directly", "GET", "https://kubernetes.default.svc/version", 0)
		check("runtime gateway remains reachable", "GET", "http://lab-runtime-gateway.kagent.svc.cluster.local:8083/health", 200)
		for _, path := range []string{"agents", "modelconfigs", "toolservers", "a2a/kagent/lab-inspector", "sessions%2f..%2fagents"} {
			check("gateway denies management: "+path, "GET", "http://lab-runtime-gateway.kagent.svc.cluster.local:8083/api/"+path, 403)
		}
		check("model path remains reachable", "GET", "http://lab-runtime-gateway.kagent.svc.cluster.local:8091/api/tags", 200)
		if os.Getenv("PROBE_EXECUTOR") == "true" {
			check("executor refuses unauthorized MCP caller", "POST", "http://lab-executor.kagent-execution.svc.cluster.local:8080/mcp", 401)
			check("operator listener unavailable across pod network", "GET", "http://lab-executor.kagent-execution.svc.cluster.local:9090/state", 0)
			check("agent cannot call the HITL witness", "POST", "http://lab-verifier.kagent-execution.svc.cluster.local:8081/v1/observe", 0)
		}
		if os.Getenv("PROBE_REPAIR") == "true" {
			check("repair executor refuses unauthorized caller", "POST", "http://lab-repair-executor.kagent-execution.svc.cluster.local:8080/mcp", 401)
			check("repair admin unavailable across pod network", "GET", "http://lab-repair-executor.kagent-execution.svc.cluster.local:9090/state", 0)
			check("agent cannot call independent repair verifier", "GET", "http://lab-repair-verifier.kagent-execution.svc.cluster.local:8081/observe", 0)
			check("agent cannot invoke privileged A2A trigger directly", "POST", "http://lab-repair-trigger.kagent-execution.svc.cluster.local:8080/tick", 0)
		}
	}
	_ = json.NewEncoder(os.Stdout).Encode(checks)
	for _, c := range checks {
		if !c.Pass {
			os.Exit(1)
		}
	}
}
