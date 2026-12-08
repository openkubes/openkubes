package operatorui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type Workload struct {
	Name       string          `json:"name"`
	UID        string          `json:"uid"`
	Generation int64           `json:"generation"`
	Observed   int64           `json:"observed"`
	Desired    int             `json:"desired"`
	Ready      int             `json:"ready"`
	Updated    int             `json:"updated"`
	Blocked    bool            `json:"blocked"`
	GitOps     bool            `json:"gitops"`
	Resources  json.RawMessage `json:"resources"`
	Warnings   json.RawMessage `json:"warnings"`
	Pods       []struct {
		Name    string   `json:"name"`
		Ready   bool     `json:"ready"`
		Phase   string   `json:"phase"`
		Reasons []string `json:"reasons"`
	} `json:"pods"`
}

type Incident struct {
	ID               string    `json:"id"`
	UID              string    `json:"uid"`
	Name             string    `json:"name"`
	Opened           time.Time `json:"opened"`
	Updated          time.Time `json:"updated"`
	Closed           time.Time `json:"closed,omitzero"`
	State            string    `json:"state"`
	Reason           string    `json:"reason"`
	Workload         Workload  `json:"workload"`
	Analysis         string    `json:"analysis,omitempty"`
	AnalysisState    string    `json:"analysis_state,omitempty"`
	HealthyReads     int       `json:"healthy_reads"`
	VerifiedProposal string    `json:"verified_proposal,omitempty"`
}

type OperationsView struct {
	Observed  time.Time  `json:"observed_at,omitzero"`
	Problem   string     `json:"problem,omitempty"`
	Workloads []Workload `json:"workloads"`
	Incidents []Incident `json:"incidents"`
}

// Operations observes independently of the browser and never has a write path
// into the Kubernetes executor. Its persisted data is a projection for review.
type Operations struct {
	lab, file string
	mu        sync.Mutex
	view      OperationsView
}

func NewOperations(lab string) (*Operations, error) {
	file := filepath.Join(lab, ".runtime", "operator-ui", "incidents.json")
	if err := regularDir(filepath.Dir(file)); err != nil {
		return nil, err
	}
	o := &Operations{lab: lab, file: file}
	info, err := os.Lstat(file)
	if errors.Is(err, os.ErrNotExist) {
		return o, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 8<<20 {
		return nil, fmt.Errorf("unsafe incident history file")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &o.view.Incidents); err != nil {
		return nil, err
	}
	for i := range o.view.Incidents {
		item := &o.view.Incidents[i]
		item.HealthyReads = 0
		if item.AnalysisState == "running" {
			item.AnalysisState = "interrupted"
		}
	}
	return o, nil
}

func (o *Operations) Snapshot() OperationsView {
	o.mu.Lock()
	defer o.mu.Unlock()
	v := o.view
	v.Incidents = append([]Incident{}, v.Incidents...)
	for i := range v.Incidents {
		in := &v.Incidents[i]
		if idPattern.MatchString(in.ID) {
			in.VerifiedProposal = o.verifiedProposal(*in)
		}
	}
	v.Workloads = append([]Workload{}, v.Workloads...)
	return v
}

func (o *Operations) verifiedProposal(in Incident) string {
	path := filepath.Join(filepath.Dir(o.file), "incident-proof-"+in.ID+".json")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var proof struct {
		Incident string `json:"incident_id"`
		Proposal string `json:"proposal_id"`
		Expected string `json:"expected"`
		Result   string `json:"result"`
		Recovery struct {
			UID     string `json:"uid"`
			Ready   int    `json:"ready"`
			Desired int    `json:"desired"`
		} `json:"recovery"`
	}
	if json.Unmarshal(data, &proof) == nil && proof.Incident == in.ID && proof.Result == "PASS" &&
		proof.Expected == "approved" && proof.Recovery.UID == in.UID && proof.Recovery.Desired > 0 &&
		proof.Recovery.Ready == proof.Recovery.Desired && idPattern.MatchString(proof.Proposal) {
		return proof.Proposal
	}
	return ""
}

func (o *Operations) review(id string) (Incident, bool) {
	if o == nil {
		return Incident{}, false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.view.Problem == "" && time.Since(o.view.Observed) < time.Minute {
		for _, in := range o.view.Incidents {
			if in.ID == id && in.State == "open" && in.HealthyReads == 0 && !in.Workload.GitOps &&
				deploymentNamePattern.MatchString(in.Name) && in.UID != "" {
				return in, true
			}
		}
	}
	return Incident{}, false
}

func workloadIssue(w Workload) string {
	for _, pod := range w.Pods {
		if pod.Ready {
			continue
		}
		for _, reason := range pod.Reasons {
			switch reason {
			case "ErrImagePull", "ImagePullBackOff", "CrashLoopBackOff", "OOMKilled",
				"CreateContainerConfigError", "CreateContainerError", "RunContainerError":
				return reason
			}
		}
	}
	switch {
	case w.Blocked:
		return "Rollout blocked"
	case w.Generation != w.Observed:
		return "Controller has not reconciled the Deployment"
	case w.Updated < w.Desired:
		return "Rollout incomplete"
	case w.Ready < w.Desired:
		return "Replicas unavailable"
	}
	return ""
}

func (o *Operations) reconcile(workloads []Workload, at time.Time) {
	current := make(map[string]Workload, len(workloads))
	for _, w := range workloads {
		current[w.UID] = w
	}
	for i := range o.view.Incidents {
		in := &o.view.Incidents[i]
		if in.State != "open" {
			continue
		}
		w, ok := current[in.UID]
		if !ok {
			in.Closed, in.State = at, "removed"
			continue
		}
		delete(current, in.UID)
		if w.Desired == 0 {
			in.Closed, in.Updated, in.State, in.Workload = at, at, "scaled down", w
			continue
		}
		in.Updated, in.Workload = at, w
		if reason := workloadIssue(w); reason != "" {
			in.Reason, in.HealthyReads = reason, 0
		} else {
			in.HealthyReads++
			if in.HealthyReads >= 2 {
				in.Closed, in.State = at, "recovered"
			}
		}
	}
	for _, w := range workloads {
		if _, ok := current[w.UID]; !ok {
			continue
		}
		if reason := workloadIssue(w); reason != "" {
			o.view.Incidents = append(o.view.Incidents, Incident{
				ID: Token()[:32], UID: w.UID, Name: w.Name, Opened: at,
				Updated: at, State: "open", Reason: reason, Workload: w,
			})
		}
	}
	sort.SliceStable(o.view.Incidents, func(i, j int) bool {
		a, b := o.view.Incidents[i], o.view.Incidents[j]
		return a.Opened.After(b.Opened)
	})
	// Bound incident history, keeping all active items and the last 100 closed ones.
	kept := o.view.Incidents[:0]
	closed := 0
	for _, in := range o.view.Incidents {
		if in.State != "open" {
			closed++
			if closed > 100 {
				continue
			}
		}
		kept = append(kept, in)
	}
	o.view.Incidents = kept
	o.view.Workloads, o.view.Observed, o.view.Problem = workloads, at, ""
}

func (o *Operations) persist() error {
	// Temporary file is on the same filesystem and private by construction.
	f, err := os.CreateTemp(filepath.Dir(o.file), ".incidents-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(o.view.Incidents)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), o.file)
}

func (o *Operations) collect(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 35*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "scripts/lab.sh", "operations-observe")
	cmd.Dir = o.lab
	b, err := cmd.Output()
	var observed struct {
		Workloads []Workload `json:"workloads"`
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if err != nil || json.Unmarshal(b, &observed) != nil || observed.Workloads == nil {
		o.view.Problem = "Kubernetes observation failed. Showing the last valid snapshot."
		for i := range o.view.Incidents {
			o.view.Incidents[i].HealthyReads = 0
		}
		return
	}
	o.reconcile(observed.Workloads, time.Now().UTC())
	if o.persist() != nil {
		o.view.Problem = "Incident history could not be saved."
	}
}

func (o *Operations) diagnose(parent context.Context) {
	o.mu.Lock()
	var queued Incident
	if o.view.Problem == "" {
		for _, in := range o.view.Incidents {
			// Wait for one more sample before spending model capacity on a rollout.
			if in.State == "open" && in.AnalysisState == "" && in.HealthyReads == 0 &&
				in.Updated.Sub(in.Opened) >= 20*time.Second {
				queued = in
				break
			}
		}
	}
	if queued.ID == "" {
		o.mu.Unlock()
		return
	}
	for i := range o.view.Incidents {
		if o.view.Incidents[i].ID == queued.ID {
			o.view.Incidents[i].AnalysisState = "running"
		}
	}
	if o.persist() != nil {
		o.view.Problem = "Incident history could not be saved."
		o.mu.Unlock()
		return
	}
	o.mu.Unlock()

	ctx, cancel := context.WithTimeout(parent, 115*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "scripts/lab.sh", "operations-analyze")
	cmd.Dir = o.lab
	cmd.Env = append(os.Environ(), "OPERATIONS_DEPLOYMENT="+queued.Name)
	output, err := cmd.Output()
	var analysis struct {
		Report string `json:"report"`
	}
	available := err == nil && json.Unmarshal(output, &analysis) == nil && analysis.Report != ""
	o.mu.Lock()
	defer o.mu.Unlock()
	for i := range o.view.Incidents {
		in := &o.view.Incidents[i]
		if in.ID != queued.ID {
			continue
		}
		if available {
			in.Analysis, in.AnalysisState = analysis.Report, "available"
		} else {
			in.AnalysisState = "unavailable"
		}
		break
	}
	if o.persist() != nil {
		o.view.Problem = "Incident history could not be saved."
	}
}

func (o *Operations) verifyIncident(ctx context.Context, backend Backend) {
	state := o.Snapshot()
	if state.Problem != "" || time.Since(state.Observed) > time.Minute {
		return
	}
	// A previously approved UI case is checked only when the incident's workload
	// actually recovered. The existing verifier checks the exact applied patch.
	run, err := os.ReadFile(filepath.Join(filepath.Dir(o.file), "hitl-current.json"))
	if err != nil {
		return
	}
	var pending struct {
		ID       string `json:"incident_id"`
		Delivery string `json:"delivery"`
		Decision string `json:"decision"`
	}
	if json.Unmarshal(run, &pending) != nil || pending.Decision != "approve" ||
		pending.Delivery != "sent" || !idPattern.MatchString(pending.ID) {
		return
	}
	for _, in := range state.Incidents {
		if in.ID == pending.ID && in.VerifiedProposal == "" && (in.HealthyReads > 0 || in.State == "recovered") {
			_, _ = backend.Run(ctx, Command{Action: "verify_incident", IncidentID: pending.ID})
			return
		}
	}
}

func (o *Operations) Run(ctx context.Context, backend Backend) {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				o.diagnose(ctx)
			}
		}
	}()
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		o.collect(ctx)
		o.verifyIncident(ctx, backend)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
