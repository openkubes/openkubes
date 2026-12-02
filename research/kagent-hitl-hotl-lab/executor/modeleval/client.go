package modeleval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type Client struct {
	base string
	http *http.Client
}

func NewClient(endpoint string, timeout time.Duration) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("evaluation requires a credential-free loopback Ollama origin")
	}
	host := u.Hostname()
	if host != "localhost" && (net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback()) {
		return nil, fmt.Errorf("evaluation requires local Ollama; remote endpoints are refused")
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		h, p, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		if h == "localhost" {
			h = "127.0.0.1"
		}
		ip := net.ParseIP(h)
		if ip == nil || !ip.IsLoopback() {
			return nil, fmt.Errorf("non-loopback dial refused")
		}
		return dialer.DialContext(ctx, network, net.JoinHostPort(h, p))
	}}
	return &Client{strings.TrimRight(endpoint, "/"), &http.Client{Timeout: timeout, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *Client) request(ctx context.Context, method, path string, body any, target any) error {
	var b io.Reader
	if body != nil {
		b = bytes.NewReader(JSON(body))
	}
	r, err := http.NewRequestWithContext(ctx, method, c.base+path, b)
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(r)
	if err != nil {
		return fmt.Errorf("local Ollama request failed (%T)", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
	if err != nil {
		return fmt.Errorf("response read failed")
	}
	if len(data) > 8<<20 {
		return fmt.Errorf("response exceeds 8 MiB")
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("Ollama HTTP %d: %s", resp.StatusCode, truncate(string(data), 300))
	}
	if err = json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("invalid Ollama JSON response")
	}
	return nil
}
func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
func (c *Client) Version(ctx context.Context) (string, error) {
	var v struct {
		Version string `json:"version"`
	}
	e := c.request(ctx, "GET", "/api/version", nil, &v)
	if e == nil && v.Version == "" {
		e = fmt.Errorf("missing Ollama version")
	}
	return v.Version, e
}
func (c *Client) Discover(ctx context.Context, names []string) ([]Model, error) {
	var tags struct {
		Models []Model `json:"models"`
	}
	if err := c.request(ctx, "GET", "/api/tags", nil, &tags); err != nil {
		return nil, err
	}
	var out []Model
	seen := map[string]bool{}
	for _, name := range names {
		if !regexp.MustCompile(`^[a-zA-Z0-9._:/-]+$`).MatchString(name) || seen[name] {
			return nil, fmt.Errorf("empty or duplicate requested model")
		}
		seen[name] = true
		var matches []Model
		for _, m := range tags.Models {
			if m.Name == name {
				matches = append(matches, m)
			}
		}
		if len(matches) != 1 || !regexp.MustCompile(`^(sha256:)?[a-f0-9]{64}$`).MatchString(matches[0].Digest) {
			return nil, fmt.Errorf("model %s missing, ambiguous or unpinned; never pull automatically", name)
		}
		if matches[0].Provider != "" || matches[0].RemoteHost != "" || matches[0].RemoteModel != "" || strings.HasSuffix(strings.ToLower(name), "-cloud") || strings.HasSuffix(strings.ToLower(name), ":cloud") {
			return nil, fmt.Errorf("remote/cloud model refused before inference: %s", name)
		}
		out = append(out, matches[0])
	}
	return out, nil
}
func (c *Client) Show(ctx context.Context, m *Model) error {
	var v struct {
		Capabilities []string `json:"capabilities"`
		Parameters   string   `json:"parameters"`
		RemoteHost   string   `json:"remote_host"`
		RemoteModel  string   `json:"remote_model"`
	}
	if err := c.request(ctx, "POST", "/api/show", map[string]string{"model": m.Name}, &v); err != nil {
		return err
	}
	m.Capabilities = v.Capabilities
	m.Parameters = v.Parameters
	if v.RemoteHost != "" || v.RemoteModel != "" {
		return fmt.Errorf("remote/cloud model refused before inference")
	}
	for _, capability := range v.Capabilities {
		if capability == "tools" {
			return nil
		}
	}
	return fmt.Errorf("model does not advertise native tools")
}
func (c *Client) Chat(ctx context.Context, model string, messages []Message, tools []Tool, s Settings, seed int) (Response, error) {
	var r Response
	// Do not constrain output with format/json_schema: native tool behavior is measured.
	err := c.request(ctx, "POST", "/api/chat", map[string]any{"model": model, "messages": messages, "tools": tools, "stream": false, "keep_alive": "2m", "options": map[string]any{"num_ctx": s.Context, "num_predict": s.Predict, "temperature": s.Temperature, "seed": seed}}, &r)
	if err == nil && (r.Cloud != nil || len(r.Message.ProviderOutput) != 0 || r.RemoteHost != "" || r.RemoteModel != "") {
		err = fmt.Errorf("unexpected remote inference reported; local runtime must be reviewed")
	}
	if err == nil && (!r.Done || r.Message.Role != "assistant" || (r.DoneReason != "stop" && r.DoneReason != "")) {
		err = fmt.Errorf("incomplete or truncated model response: %s", r.DoneReason)
	}
	return r, err
}
