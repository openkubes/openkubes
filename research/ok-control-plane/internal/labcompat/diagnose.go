package labcompat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// RemoteDiagnoser asks the old lab binary's read-only /diagnose endpoint (a
// sidecar on localhost until native diagnostics exist). It carries no
// authority: inspect_deployment only reads.
type RemoteDiagnoser struct {
	URL    string // e.g. http://127.0.0.1:8090/diagnose
	Key    string
	Client *http.Client
}

// NewRemoteDiagnoser returns a diagnoser with a bounded timeout.
func NewRemoteDiagnoser(url, key string) *RemoteDiagnoser {
	return &RemoteDiagnoser{URL: url, Key: key, Client: &http.Client{Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Inspect calls inspect_deployment and returns its JSON answer unchanged.
func (d *RemoteDiagnoser) Inspect(ctx context.Context, name string) (json.RawMessage, error) {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "inspect_deployment", "arguments": map[string]string{"name": name}}})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+d.Key)
	req.Header.Set("Content-Type", "application/json")
	res, err := d.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("inspection unavailable: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("inspection unavailable: HTTP %d", res.StatusCode)
	}
	var out struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("inspection answer: %w", err)
	}
	if len(out.Result.Content) != 1 || !json.Valid([]byte(out.Result.Content[0].Text)) {
		return nil, errors.New("inspection answer: unexpected shape")
	}
	text := json.RawMessage(out.Result.Content[0].Text)
	if out.Result.IsError {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(text, &e)
		if e.Error == "" {
			e.Error = "inspection failed"
		}
		return nil, errors.New(e.Error)
	}
	return text, nil
}
