package labconsole

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"openkubes.org/research/ok-control-plane/internal/labcompat"
)

var hexKey = regexp.MustCompile(`^[a-f0-9]{64}$`)
var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
var deploymentPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)

const witnessIdentity = "system:serviceaccount:kagent-execution:lab-verifier"
const repairWitnessIdentity = "system:serviceaccount:kagent-execution:lab-repair-verifier"

type client struct {
	forward                       func(context.Context, destination) (string, func(), error)
	hitlKey, hotlKey, diagnoseKey string
	uid                           string
}

type refusal struct {
	message string
}

func (r *refusal) Error() string { return r.message }

func (c client) exchange(ctx context.Context, target destination, method, path, key string, body any, out any) error {
	base, closeTunnel, err := c.forward(ctx, target)
	if err != nil {
		return err
	}
	defer closeTunnel()
	var raw []byte
	if body != nil {
		raw, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	// The loopback tunnel is private and never uses proxies or follows redirects.
	// A one-use body also prevents transport replay of an uncertain POST.
	req.GetBody = nil
	t := &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: 100 * time.Second}
	res, err := (&http.Client{Transport: t, CheckRedirect: rejectRedirect}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, (8<<20)+1))
	if err != nil || len(data) > 8<<20 {
		return errors.New("invalid lab response")
	}
	if res.StatusCode != http.StatusOK {
		var detail struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &detail) == nil && detail.Error != "" {
			return &refusal{detail.Error}
		}
		return fmt.Errorf("lab HTTP status %d", res.StatusCode)
	}
	return json.Unmarshal(data, out)
}

func (c client) hitlState(ctx context.Context) (labcompat.Ledger, error) {
	var l labcompat.Ledger
	err := c.exchange(ctx, hitlAdmin, http.MethodGet, "/state", c.hitlKey, nil, &l)
	if err == nil && (l.Cluster != c.uid || l.Engine != "ok-control-plane" || l.Proposals == nil || l.Grants == nil) {
		err = errors.New("unexpected HITL ledger")
	}
	return l, err
}

func (c client) hotlState(ctx context.Context) (labcompat.RepairLedger, error) {
	var l labcompat.RepairLedger
	err := c.exchange(ctx, hotlAdmin, http.MethodGet, "/state", c.hotlKey, nil, &l)
	if err == nil && (l.Cluster != c.uid || l.Engine != "ok-control-plane" || l.Mandates == nil || l.Operations == nil) {
		err = errors.New("unexpected HOTL ledger")
	}
	return l, err
}

func (c client) observeHITL(ctx context.Context, change labcompat.Change) (labcompat.Observation, error) {
	var o labcompat.Observation
	err := c.exchange(ctx, hitlWitness, http.MethodPost, "/observe", c.hitlKey, change, &o)
	if err == nil && (o.Identity != witnessIdentity || o.Observed.UID == "" || !sameTarget(o.Change, change) || o.At.IsZero()) {
		err = errors.New("unexpected HITL observation")
	}
	return o, err
}

func (c client) observeHOTL(ctx context.Context, name string) (labcompat.RepairWitness, error) {
	var r labcompat.RepairWitness
	err := c.exchange(ctx, hotlWitness, http.MethodGet, "/observe?deployment="+url.QueryEscape(name), c.hotlKey, nil, &r)
	if err == nil && (r.Cluster != c.uid || r.Identity != repairWitnessIdentity || r.Observed.DeploymentName != name ||
		r.Observed.DeploymentUID == "" || r.At.IsZero()) {
		err = errors.New("unexpected repair observation")
	}
	return r, err
}

func (c client) inspectResource(ctx context.Context, kind, name string) (labcompat.ResourceEvidence, error) {
	var evidence labcompat.ResourceEvidence
	request := map[string]any{
		"jsonrpc": "2.0", "id": "resource-inspection", "method": "tools/call",
		"params": map[string]any{"name": "inspect_resource", "arguments": map[string]string{"kind": kind, "name": name}},
	}
	var reply struct {
		ID     string `json:"id"`
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := c.exchange(ctx, hitlDiagnosis, http.MethodPost, "/diagnose", c.diagnoseKey, request, &reply); err != nil {
		return evidence, err
	}
	if reply.ID != "resource-inspection" || reply.Result.IsError || len(reply.Result.Content) != 1 ||
		reply.Result.Content[0].Type != "text" ||
		json.Unmarshal([]byte(reply.Result.Content[0].Text), &evidence) != nil ||
		evidence.Namespace != labNamespace || evidence.Kind != kind || evidence.Name != name ||
		evidence.UID == "" || evidence.ObservedAt.IsZero() || evidence.Facts == nil {
		return labcompat.ResourceEvidence{}, errors.New("resource inspection was not confirmed")
	}
	return evidence, nil
}

type textPart struct {
	Kind string          `json:"kind"`
	Text string          `json:"text,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}
type message struct {
	Kind    string     `json:"kind"`
	ID      string     `json:"messageId"`
	Role    string     `json:"role"`
	Task    string     `json:"taskId,omitempty"`
	Session string     `json:"contextId,omitempty"`
	Parts   []textPart `json:"parts"`
}
type task struct {
	ID      string `json:"id"`
	Session string `json:"contextId"`
	Status  struct {
		State   string  `json:"state"`
		Message message `json:"message"`
	} `json:"status"`
	Artifacts []struct {
		Parts []textPart `json:"parts"`
	} `json:"artifacts"`
}

func (t task) report(includeMessage bool, limit int) string {
	var lines []string
	add := func(parts []textPart) {
		for _, p := range parts {
			if p.Kind == "text" && p.Text != "" {
				lines = append(lines, p.Text)
			}
		}
	}
	for _, a := range t.Artifacts {
		add(a.Parts)
	}
	if includeMessage {
		add(t.Status.Message.Parts)
		slices.Sort(lines)
		lines = slices.Compact(lines)
	}
	runes := []rune(strings.Join(lines, "\n"))
	return string(runes[:min(limit, len(runes))])
}

func (c client) rpc(ctx context.Context, agent, method string, params any) (task, error) {
	id := uuid.NewString()
	var r struct {
		ID     string          `json:"id"`
		Error  json.RawMessage `json:"error"`
		Result task            `json:"result"`
	}
	err := c.exchange(ctx, controller, http.MethodPost, "/api/a2a/kagent/"+agent, "",
		map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}, &r)
	if err == nil && (r.ID != id || (len(r.Error) > 0 && string(r.Error) != "null") ||
		!validUUID(r.Result.ID) || !validUUID(r.Result.Session)) {
		err = errors.New("unexpected native task response")
	}
	return r.Result, err
}

func validUUID(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id.String() == s
}

func (c client) send(ctx context.Context, agent string, m message, blocking bool) (task, error) {
	m.Kind, m.Role, m.ID = "message", "user", uuid.NewString()
	return c.rpc(ctx, agent, "message/send", map[string]any{
		"configuration": map[string]bool{"blocking": blocking}, "message": m,
	})
}

func (c client) getTask(ctx context.Context, id, session string) (task, error) {
	if !validUUID(id) || !validUUID(session) {
		return task{}, errors.New("invalid native task binding")
	}
	t, err := c.rpc(ctx, "lab-hitl", "tasks/get", map[string]string{"id": id})
	if err == nil && (t.ID != id || t.Session != session) {
		err = errors.New("native task binding changed")
	}
	return t, err
}
