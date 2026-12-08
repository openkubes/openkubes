package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FinalResponse is the complete delivery envelope, copied without Markdown or
// re-serializing a quoted error. It contains presentation only, never authority.
type FinalResponse struct {
	FinalReport string `json:"final_report"`
}

// ModelReport is presentation of recorded facts, never mutation authority.
// A failed request retains isError=true even when its durable state is available.
type ModelReport struct {
	FinalResponse FinalResponse `json:"final_response"`
	FinalReport   string        `json:"final_report"`
	Outcome       RepairOutcome `json:"outcome"`
}
type RepairOutcome struct {
	Schema             string    `json:"schema"`
	Status             string    `json:"operation_status"`
	RequestError       string    `json:"request_error,omitempty"`
	Verified           bool      `json:"verified"`
	ObservationSource  string    `json:"observation_source"`
	ObservedAt         time.Time `json:"observed_at"`
	DeploymentReplicas *int      `json:"deployment_desired_replicas"`
	ReadyPods          int       `json:"ready_pods"`
	ObservedPods       int       `json:"observed_pods"`
	PDBRequiredHealthy int       `json:"pdb_required_healthy"`
	PreservedPods      *int      `json:"preserved_healthy_pods,omitempty"`
	ReplacementPods    *int      `json:"replacement_pods,omitempty"`
}

func repairModelReport(p *RepairOperation, s RepairSnapshot, requestError string) ModelReport {
	o := RepairOutcome{Schema: "ok236.model-outcome/v1", Status: "HEALTHY", RequestError: requestError, ObservationSource: "inspection", ObservedAt: s.At}
	if p != nil {
		o.Status = p.Status
		// API acknowledgement or a saved status alone is not independent proof.
		if requestError == "" && p.Status == "VERIFIED" && p.Witness != nil && p.Witness.Observed.DeploymentReplicas >= 2 && repaired(*p, *p.Witness) {
			o.Verified = true
			o.ObservationSource = "independent_readback"
			s = p.Witness.Observed
			o.ObservedAt = p.Witness.At
			old := map[string]bool{}
			for _, pod := range p.Before.Pods {
				if pod.Ready {
					old[pod.UID] = true
				}
			}
			preserved, replacements := 0, 0
			for _, pod := range s.Pods {
				if old[pod.UID] {
					preserved++
				} else {
					replacements++
				}
			}
			if p.Restore == nil {
				o.PreservedPods, o.ReplacementPods = &preserved, &replacements
			}
		}
	}
	if s.DeploymentReplicas > 0 {
		n := s.DeploymentReplicas
		o.DeploymentReplicas = &n
	}
	o.ObservedPods = len(s.Pods)
	o.PDBRequiredHealthy = s.DesiredHealthy
	for _, pod := range s.Pods {
		if pod.Ready && !pod.Deleting && pod.Phase == "Running" {
			o.ReadyPods++
		}
	}
	desired := "unknown (not recorded)"
	if o.DeploymentReplicas != nil {
		desired = strconv.Itoa(*o.DeploymentReplicas)
	}
	var lines []string
	if requestError != "" {
		lines = append(lines, "Request failed: "+requestError+".")
	}
	lines = append(lines, "Operation status: "+o.Status+".")
	if o.Status == "VERIFIED" && !o.Verified {
		lines = append(lines, "Independent verification for this request: NOT PROVEN.")
	}
	lines = append(lines, fmt.Sprintf("Observation source: %s. Deployment desired replicas: %s. Ready Pods: %d of %d observed. PDB required healthy: %d.", o.ObservationSource, desired, o.ReadyPods, o.ObservedPods, o.PDBRequiredHealthy))
	if o.Verified && p.Restore != nil {
		lines = append(lines, "Independent verification: VERIFIED. Restored observed rollout revision "+p.Restore.Revision+".")
	} else if o.Verified {
		lines = append(lines, fmt.Sprintf("Independent verification: VERIFIED. Preserved healthy Pods: %d. Replacement Pods: %d.", *o.PreservedPods, *o.ReplacementPods))
	}
	final := strings.Join(lines, "\n")
	return ModelReport{FinalReport: final, FinalResponse: FinalResponse{FinalReport: final}, Outcome: o}
}

// Only get_proposal returns final_report. The native decision message is not
// the durable ledger read required before the agent's final answer.
func proposalStatusView(p *Proposal) any {
	final := "Proposal status: " + p.Status + "."
	if p.Reason != "" {
		final += " Reason: " + strconv.Quote(p.Reason) + "."
	}
	switch p.Status {
	case "REJECTED":
		final += " No execution is authorized for this rejected proposal. Stop; do not retry or request approval for it."
	case "APPLIED_NOT_VERIFIED":
		final += " The one-time approval was consumed and the API acknowledged the change. Independent verification is still required: run make observe and make verify-evidence."
	case "PENDING":
		final += " No completed mutation is established by this status."
	default:
		final += " Do not claim independent verification or retry this proposal."
	}
	return struct {
		FinalReport string `json:"final_report"`
		ID          string `json:"id"`
		Status      string `json:"status"`
		Reason      string `json:"reason,omitempty"`
		Terminal    bool   `json:"terminal"`
		Change      Change `json:"change"`
		Digest      string `json:"digest"`
	}{final, p.ID, p.Status, p.Reason, p.Status != "PENDING", p.Change, p.Digest}
}
