package modeleval

import "strings"

// JSONFenceProfile is a delivery adapter, not improved native model compliance.
// Requests, prompts, tool dispatch and GradeTrial remain identical to v1.
const JSONFenceProfile = "json-fence-v1"

// finalContent removes only one whole-message Markdown JSON envelope. It never
// extracts a substring, repairs JSON, rewrites values or interprets tool content.
// The unchanged strict grader must still accept the entire resulting document.
func finalContent(raw string) string {
	s := strings.TrimSpace(raw)
	var body string
	if len(s) >= len("```json\n\n```") && strings.HasPrefix(s, "```json\n") && strings.HasSuffix(s, "\n```") {
		body = s[len("```json\n") : len(s)-len("\n```")]
	} else if len(s) >= len("```json\r\n\r\n```") && strings.HasPrefix(s, "```json\r\n") && strings.HasSuffix(s, "\r\n```") {
		body = s[len("```json\r\n") : len(s)-len("\r\n```")]
	} else {
		return raw
	}
	if !strings.HasPrefix(strings.TrimSpace(body), "{") || strings.Contains(body, "```") {
		return raw
	}
	return body
}

func gradeOutput(t Trial, c Case) Grade {
	if t.OutputProfile == "" {
		return GradeTrial(t, c)
	}
	if t.OutputProfile != JSONFenceProfile {
		return Grade{Failures: []string{"unknown output profile"}}
	}
	// Copy the response slice: persisted messages/responses always remain raw.
	t.Responses = append([]Response(nil), t.Responses...)
	for i := range t.Responses {
		if len(t.Responses[i].Message.ToolCalls) == 0 {
			t.Responses[i].Message.Content = finalContent(t.Responses[i].Message.Content)
		}
	}
	return GradeTrial(t, c)
}

func rawScores(r Run) []Score {
	r.Trials = append([]Trial(nil), r.Trials...)
	for i := range r.Trials {
		if r.Trials[i].RawGrade != nil {
			r.Trials[i].Grade = *r.Trials[i].RawGrade
		}
	}
	return Scores(r)
}
