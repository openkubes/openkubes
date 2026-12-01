package modeleval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// PullModels is an explicit operator action, never called by evaluation runs.
// Downloading a local manifest is not activation or inference. Show must still
// establish native tool capability and no reported remote backend afterward.
func (c *Client) PullModels(ctx context.Context, names []string, progress func(string)) ([]Model, error) {
	seen := map[string]bool{}
	for _, name := range names {
		if !regexp.MustCompile(`^[a-zA-Z0-9._/-]+:[a-zA-Z0-9._-]+$`).MatchString(name) || seen[name] || strings.HasSuffix(strings.ToLower(name), "-cloud") || strings.HasSuffix(strings.ToLower(name), ":cloud") {
			return nil, fmt.Errorf("explicit unique local model:tag names required")
		}
		seen[name] = true
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no download candidates")
	}
	var models []Model
	for _, name := range names {
		progress("Downloading " + name)
		r, err := http.NewRequestWithContext(ctx, "POST", c.base+"/api/pull", bytes.NewReader(JSON(map[string]any{"model": name, "stream": true})))
		if err != nil {
			return nil, err
		}
		r.Header.Set("Content-Type", "application/json")
		resp, err := c.http.Do(r)
		if err != nil {
			return nil, fmt.Errorf("local model download request failed")
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			return nil, fmt.Errorf("model download HTTP %d", resp.StatusCode)
		}
		d := json.NewDecoder(io.LimitReader(resp.Body, 64<<20))
		success := false
		last := ""
		for {
			var event struct {
				Status    string `json:"status"`
				Error     string `json:"error"`
				Total     int64  `json:"total"`
				Completed int64  `json:"completed"`
			}
			if err = d.Decode(&event); err != nil {
				break
			}
			if event.Error != "" {
				err = fmt.Errorf("model download refused: %s", truncate(event.Error, 300))
				break
			}
			label := event.Status
			if event.Total > 0 {
				label = fmt.Sprintf("%s %d%%", event.Status, ((event.Completed*100/event.Total)/10)*10)
			}
			if label != last {
				progress(name + ": " + label)
				last = label
			}
			if event.Status == "success" {
				success = true
				break
			}
		}
		resp.Body.Close()
		if !success {
			if err != nil && err != io.EOF {
				return nil, err
			}
			return nil, fmt.Errorf("download did not report success")
		}
		found, err := c.Discover(ctx, []string{name})
		if err != nil {
			return nil, err
		}
		if err = c.Show(ctx, &found[0]); err != nil {
			return nil, err
		}
		models = append(models, found[0])
		progress("PASS: " + name + " installed and local native tools advertised")
	}
	return models, nil
}
