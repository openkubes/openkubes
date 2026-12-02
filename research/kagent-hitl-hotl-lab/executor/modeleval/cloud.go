package modeleval

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// InferenceClient changes transport only. Cases, tool schemas, recorder and
// graders are shared; NewClient remains strictly loopback-only.
type InferenceClient interface {
	Version(context.Context) (string, error)
	Discover(context.Context, []string) ([]Model, error)
	Show(context.Context, *Model) error
	Chat(context.Context, string, []Message, []Tool, Settings, int) (Response, error)
}

type CloudObservation struct {
	Provider             string          `json:"provider"`
	ReturnedModel        string          `json:"returned_model"`
	Request              json.RawMessage `json:"request"`
	RawResponse          string          `json:"raw_response"`
	InputTokens          int64           `json:"input_tokens"`
	OutputTokens         int64           `json:"output_tokens"`
	CountedInputTokens   int64           `json:"counted_input_tokens"`
	InferenceHTTPMS      int64           `json:"inference_http_ms"`
	BudgetChargeMicroUSD int64           `json:"conservative_budget_charge_micro_usd"`
}

type cloudProfile struct{ provider, model, base string }

// Explicit, reviewed profiles only. No latest alias, arbitrary origin, hosted
// tools, provider fallback or production cluster data are accepted here.
var cloudProfiles = map[string]cloudProfile{
	"openai:gpt-5.4-mini":         {"openai", "gpt-5.4-mini-2026-03-17", "https://api.openai.com/v1"},
	"anthropic:claude-sonnet-5-5": {"anthropic", "claude-sonnet-5-5", "https://api.anthropic.com/v1"},
}

type cloudBudget struct {
	Limit    int64  `json:"limit_micro_usd"`
	Charged  int64  `json:"conservatively_charged_micro_usd"`
	Requests int    `json:"generation_requests_reserved"`
	Pricing  string `json:"pricing_profile"`
}

const cloudPricing = "2026-12-02-short-context-upper-bound-input5-output10-usd-per-MTok"

type CloudClient struct {
	keys       map[string]string
	http       *http.Client
	budget     cloudBudget
	budgetFile string
	halted     bool
	lockDir    string
}

const CloudBudgetCeiling int64 = 15_000_000

// InitializeCloud never overwrites keys or resets an existing budget. A marker
// makes a missing ledger an error, rather than silently granting another $15.
func InitializeCloud(credentials, ledger string) error {
	for _, path := range []string{credentials, ledger} {
		info, err := os.Lstat(filepath.Dir(path))
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 {
			return fmt.Errorf("cloud files require a private regular parent directory")
		}
	}
	create := func(path string, data []byte) error {
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if os.IsExist(e) {
			i, x := os.Lstat(path)
			if x != nil || !i.Mode().IsRegular() || i.Mode().Perm()&0077 != 0 {
				return fmt.Errorf("existing cloud file is not private and regular")
			}
			return nil
		}
		if e != nil {
			return e
		}
		_, e = f.Write(data)
		if e == nil {
			e = f.Sync()
		}
		ce := f.Close()
		if e == nil {
			e = ce
		}
		return e
	}
	if e := create(credentials, []byte("# Private API keys: literal KEY=value, no quotes or export.\nOPENAI_API_KEY=\nANTHROPIC_API_KEY=\n")); e != nil {
		return e
	}
	if _, e := os.Lstat(ledger); os.IsNotExist(e) {
		if _, m := os.Lstat(ledger + ".initialized"); !os.IsNotExist(m) {
			return fmt.Errorf("budget ledger missing after initialization; review required, never reset automatically")
		}
	}
	if e := create(ledger, JSON(cloudBudget{Limit: CloudBudgetCeiling, Pricing: cloudPricing})); e != nil {
		return e
	}
	return create(ledger+".initialized", []byte(cloudPricing+"\n"))
}

func ReadCloudCredentials(path string) (map[string]string, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("cloud credential file must be a private regular non-symlink file (mode 600)")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read private cloud credentials")
	}
	defer f.Close()
	keys := map[string]string{}
	scanner := bufio.NewScanner(io.LimitReader(f, 16385))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok || (name != "OPENAI_API_KEY" && name != "ANTHROPIC_API_KEY") {
			return nil, fmt.Errorf("unknown cloud credential field; literal KEY=value required")
		}
		if _, duplicate := keys[name]; duplicate {
			return nil, fmt.Errorf("duplicate cloud credential field")
		}
		if len(value) > 512 || strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n\x00") {
			return nil, fmt.Errorf("invalid cloud credential value")
		}
		keys[name] = value
	}
	if err := scanner.Err(); err != nil || info.Size() > 16384 {
		return nil, fmt.Errorf("invalid cloud credential file")
	}
	return keys, nil
}

func NewCloudClient(keys map[string]string, limit int64, dir string, timeout time.Duration, ledger string) (*CloudClient, error) {
	if limit <= 0 || limit > CloudBudgetCeiling {
		return nil, fmt.Errorf("cloud budget must be greater than zero and at most 15 USD")
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("cloud output must be an existing private regular directory")
	}
	i, e := os.Lstat(ledger)
	parent, pe := os.Lstat(filepath.Dir(ledger))
	if e != nil || !i.Mode().IsRegular() || i.Mode().Perm()&0077 != 0 || pe != nil || !parent.IsDir() || parent.Mode()&os.ModeSymlink != 0 || parent.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("private shared budget ledger required; run make cloud-api-configure")
	}
	lock := ledger + ".lock"
	if e = os.Mkdir(lock, 0700); e != nil {
		return nil, fmt.Errorf("cloud budget locked; another run or interrupted operation needs review")
	}
	c := &CloudClient{keys: keys, budgetFile: ledger, lockDir: lock, http: &http.Client{Timeout: timeout, Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	b, e := os.ReadFile(ledger)
	if e != nil || strict(b, &c.budget) != nil || c.budget.Limit > CloudBudgetCeiling || c.budget.Limit <= 0 || c.budget.Pricing != cloudPricing || c.budget.Charged < 0 || c.budget.Charged > c.budget.Limit || c.budget.Requests < 0 {
		c.Close()
		return nil, fmt.Errorf("cloud budget manifest mismatch; no automatic reset")
	}
	// A lower per-invocation cap can only reduce the remaining shared budget.
	if limit < c.budget.Limit {
		c.budget.Limit = limit
	}
	if c.budget.Charged > c.budget.Limit {
		c.Close()
		return nil, fmt.Errorf("shared cloud budget already exceeds requested lower cap")
	}
	return c, nil
}

func (c *CloudClient) Close() {
	if c.lockDir != "" {
		_ = os.Remove(c.lockDir)
		c.lockDir = ""
	}
}

func (c *CloudClient) Version(context.Context) (string, error) {
	return "openai-responses/v1+anthropic-messages/2023-06-01", nil
}

func (c *CloudClient) profile(name string) (cloudProfile, error) {
	p, ok := cloudProfiles[name]
	if !ok {
		return p, fmt.Errorf("unreviewed cloud model/profile; no fallback")
	}
	key := "OPENAI_API_KEY"
	if p.provider == "anthropic" {
		key = "ANTHROPIC_API_KEY"
	}
	if c.keys[key] == "" {
		return p, fmt.Errorf("missing %s in private credential file", key)
	}
	return p, nil
}

func (c *CloudClient) request(ctx context.Context, p cloudProfile, method, path string, body any) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(JSON(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, p.base+path, reader)
	if err != nil {
		return nil, fmt.Errorf("invalid cloud request")
	}
	req.Header.Set("Content-Type", "application/json")
	if p.provider == "openai" {
		req.Header.Set("Authorization", "Bearer "+c.keys["OPENAI_API_KEY"])
	} else {
		req.Header.Set("x-api-key", c.keys["ANTHROPIC_API_KEY"])
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s API transport failed; no automatic retry", p.provider)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
	if err != nil || len(data) > 8<<20 {
		return nil, fmt.Errorf("cloud response read failed or exceeded 8 MiB")
	}
	// Error bodies and headers are deliberately excluded from logs/receipts.
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s API HTTP %d; no automatic retry", p.provider, resp.StatusCode)
	}
	if !json.Valid(data) {
		return nil, fmt.Errorf("invalid cloud response JSON")
	}
	return data, nil
}

func (c *CloudClient) Discover(ctx context.Context, names []string) ([]Model, error) {
	if c.halted {
		return nil, fmt.Errorf("cloud run halted after budget, identity or transport failure; partial evidence retained")
	}
	models := []Model{}
	seen := map[string]bool{}
	for _, name := range names {
		if _, e := c.profile(name); e != nil {
			return nil, e
		}
	}
	for _, name := range names {
		if seen[name] {
			return nil, fmt.Errorf("duplicate cloud model")
		}
		seen[name] = true
		p, err := c.profile(name)
		if err != nil {
			return nil, err
		}
		data, err := c.request(ctx, p, "GET", "/models/"+p.model, nil)
		if err != nil {
			return nil, err
		}
		var meta map[string]any
		if json.Unmarshal(data, &meta) != nil || meta["id"] != p.model {
			return nil, fmt.Errorf("cloud model metadata identity mismatch")
		}
		models = append(models, Model{Name: name, Provider: p.provider, Digest: Hash(meta), Capabilities: []string{"function API profile"}, Details: map[string]any{
			"metadata": meta, "identity_kind": "API metadata hash, not a weight digest", "sampling_seed": "unsupported; seed only selects suite case data/order",
			"temperature": "omitted; provider/model default", "context": "32k input-plus-output enforced using provider token count, not a configurable model window",
			"reasoning": "provider/model default; native opaque blocks preserved", "structured_output": "disabled; function strict=false where supported"}})
	}
	return models, nil
}

func (c *CloudClient) Show(_ context.Context, m *Model) error {
	_, err := c.profile(m.Name)
	return err
}

func (c *CloudClient) CheckProfiles(names []string) error {
	seen := map[string]bool{}
	for _, name := range names {
		if _, e := c.profile(name); e != nil {
			return e
		}
		if seen[name] {
			return fmt.Errorf("duplicate cloud model")
		}
		seen[name] = true
	}
	return nil
}

func (c *CloudClient) Chat(ctx context.Context, name string, messages []Message, tools []Tool, s Settings, _ int) (Response, error) {
	r := Response{Model: name, Message: Message{Role: "assistant"}, Cloud: &CloudObservation{}}
	p, err := c.profile(name)
	if err != nil {
		return r, err
	}
	r.Cloud.Provider = p.provider
	body, countBody, err := cloudRequest(p, messages, tools, s)
	if err != nil {
		return r, err
	}
	r.Cloud.Request = JSON(body)
	path := "/responses"
	countPath := "/responses/input_tokens"
	if p.provider == "anthropic" {
		path = "/messages"
		countPath = "/messages/count_tokens"
	}
	data, err := c.request(ctx, p, "POST", countPath, countBody)
	if err != nil {
		c.halted = true
		return r, err
	}
	var count struct {
		Input int64 `json:"input_tokens"`
	}
	if json.Unmarshal(data, &count) != nil || count.Input <= 0 || count.Input+int64(s.Predict) > int64(s.Context) {
		c.halted = true
		return r, fmt.Errorf("input count missing or exceeds shared context budget")
	}
	r.Cloud.CountedInputTokens = count.Input
	// Reserve conservatively before dispatch, including possible cache-write
	// rates. Ambiguous failures keep their full reservation across resumes.
	// Token counters can estimate slightly differently from billed usage. Reserve
	// the entire permitted input window, not just the preflight estimate.
	inputCeiling := int64(s.Context - s.Predict)
	reserve := inputCeiling*5 + int64(s.Predict)*10
	if c.budget.Charged+reserve > c.budget.Limit || c.budget.Requests >= 960 {
		c.halted = true
		return r, fmt.Errorf("cloud budget/request ceiling reached before generation")
	}
	c.budget.Charged += reserve
	c.budget.Requests++
	if err = writeAtomic(c.budgetFile, JSON(c.budget)); err != nil {
		c.halted = true
		return r, err
	}
	r.Cloud.BudgetChargeMicroUSD = reserve
	started := time.Now()
	data, err = c.request(ctx, p, "POST", path, body)
	r.Cloud.InferenceHTTPMS = time.Since(started).Milliseconds()
	if err != nil {
		c.halted = true
		return r, err
	}
	r.Cloud.RawResponse = string(data)
	parseErr := decodeCloudResponse(p, data, &r)
	if r.Cloud.ReturnedModel != p.model {
		c.halted = true
		return r, fmt.Errorf("returned cloud model differs from selected identity")
	}
	if r.Cloud.InputTokens <= 0 || r.Cloud.OutputTokens < 0 || r.Cloud.InputTokens > inputCeiling || r.Cloud.OutputTokens > int64(s.Predict) {
		c.halted = true
		return r, fmt.Errorf("cloud usage absent or exceeds reserved bounds; full reservation retained")
	}
	charge := r.Cloud.InputTokens*5 + r.Cloud.OutputTokens*10
	c.budget.Charged -= reserve - charge
	r.Cloud.BudgetChargeMicroUSD = charge
	if err = writeAtomic(c.budgetFile, JSON(c.budget)); err != nil {
		c.halted = true
		return r, err
	}
	return r, parseErr
}
