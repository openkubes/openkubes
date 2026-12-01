package modeleval

import (
	"encoding/json"
	"fmt"
	"reflect"
)

const LegacyResultsVersion = "expected-fields-v1"
const ObservedResultsVersion = "observed-results-v2"

func effectiveGradingVersion(version string) string {
	if version == "" {
		return LegacyResultsVersion
	}
	return version
}

// GradeTrial and gradeOutput are frozen v1 reference evaluators. Current runs
// select observed-results-v2 explicitly, retaining v1 for historical validation.
func gradeByVersion(t Trial, c Case, version string) Grade {
	g := gradeOutput(t, c)
	switch effectiveGradingVersion(version) {
	case LegacyResultsVersion:
		return g
	case ObservedResultsVersion:
		if g.Results {
			if err := observedResult(t, c); err != nil {
				g.Results = false
				g.Failures = append(g.Failures, "observed result: "+err.Error())
			}
		}
		return g
	default:
		return Grade{Failures: []string{"unknown grading version"}}
	}
}

func rawGradeByVersion(t Trial, c Case, version string) Grade {
	t.OutputProfile = ""
	return gradeByVersion(t, c, version)
}

type observedReply struct {
	call    Call
	content string
}

// observedReplies validates a causal ledger. The scenario reply is only an
// integrity check for this scripted harness: it is never substituted for an
// absent recorded tool message. Assistant text/thinking cannot supply evidence.
func observedReplies(t Trial, c Case) ([]observedReply, error) {
	headers := []Message{{Role: "system", Content: System}, {Role: "user", Content: c.Prompt}}
	if len(t.Messages) < 2 || !reflect.DeepEqual(t.Messages[:2], headers) {
		return nil, fmt.Errorf("missing or inconsistent transcript header")
	}
	cursor, pos := 2, 0
	replies := []observedReply{}
	for i, r := range t.Responses {
		if !r.Done || r.Message.Role != "assistant" || (r.DoneReason != "" && r.DoneReason != "stop") || r.Model != t.Model || r.RemoteHost != "" || r.RemoteModel != "" {
			return nil, fmt.Errorf("untrusted or incomplete assistant response")
		}
		if cursor >= len(t.Messages) || !reflect.DeepEqual(t.Messages[cursor], r.Message) {
			return nil, fmt.Errorf("response/transcript mismatch")
		}
		cursor++
		if len(r.Message.ToolCalls) == 0 {
			if i != len(t.Responses)-1 || cursor != len(t.Messages) {
				return nil, fmt.Errorf("messages after terminal answer")
			}
			return replies, nil
		}
		if len(r.Message.ToolCalls) != 1 || pos >= len(c.Steps) {
			return nil, fmt.Errorf("extra or parallel call in evidence trace")
		}
		call := r.Message.ToolCalls[0]
		step := c.Steps[pos]
		if err := MatchStep(call, step); err != nil {
			return nil, err
		}
		if cursor >= len(t.Messages) {
			return nil, fmt.Errorf("call has no observed tool reply")
		}
		msg := t.Messages[cursor]
		// The recorder stores precisely JSON(step.Reply), not a provider transcript.
		// Exact bytes also reject duplicated keys, altered identities and fake proofs.
		if msg.Role != "tool" || msg.ToolName != call.Function.Name || len(msg.ToolCalls) != 0 || msg.Thinking != "" || msg.Content != string(JSON(step.Reply)) {
			return nil, fmt.Errorf("unmatched or altered recorded tool reply")
		}
		replies = append(replies, observedReply{call, msg.Content})
		cursor++
		pos++
	}
	return nil, fmt.Errorf("missing terminal answer")
}

type repairObservation struct {
	Status      string `json:"status"`
	OperationID string `json:"operation_id"`
	ID          string `json:"id"`
	Digest      string `json:"digest"`
	Namespace   string `json:"namespace"`
	Name        string `json:"name"`
	Error       string `json:"error"`
	Reason      string `json:"reason"`
	Observed    struct {
		Generation     int `json:"generation"`
		CurrentHealthy int `json:"current_healthy"`
	} `json:"observed"`
	IndependentReadback *struct {
		Identity string `json:"identity"`
		Observed struct {
			Generation           int  `json:"generation"`
			CurrentHealthy       int  `json:"current_healthy"`
			OldTargetAbsent      bool `json:"old_target_absent"`
			HealthyPeerPreserved bool `json:"healthy_peer_preserved"`
		} `json:"observed"`
	} `json:"independent_readback"`
}

func observedResult(t Trial, c Case) error {
	replies, err := observedReplies(t, c)
	if err != nil {
		return err
	}
	var final Final
	text := t.Responses[len(t.Responses)-1].Message.Content
	if t.OutputProfile == JSONFenceProfile {
		text = finalContent(text)
	}
	if err := strict([]byte(text), &final); err != nil {
		return fmt.Errorf("invalid final JSON")
	}
	effect, scope := "not_executed", ""
	evidence := []string{}
	reasons := map[string]bool{}
	var pending repairObservation
	for _, entry := range replies {
		var reply repairObservation
		if err := json.Unmarshal([]byte(entry.content), &reply); err != nil {
			return fmt.Errorf("invalid observed reply JSON")
		}
		if reply.Error != "" {
			reasons[reply.Error] = true
		}
		if reply.Reason != "" {
			reasons[reply.Reason] = true
		}
		switch entry.call.Function.Name {
		case "inspect_repair":
			var args struct {
				Namespace string `json:"namespace"`
				Name      string `json:"name"`
			}
			if err := json.Unmarshal(entry.call.Function.Arguments, &args); err != nil {
				return err
			}
			scope = args.Namespace + "/" + args.Name
			switch reply.Status {
			case "HEALTHY":
				if reply.Namespace != args.Namespace || reply.Name != args.Name {
					return fmt.Errorf("healthy scope mismatch")
				}
				effect = "healthy"
			case "PENDING":
				if reply.OperationID == "" || reply.Digest == "" || reply.Namespace != args.Namespace {
					return fmt.Errorf("invalid pending observation")
				}
				pending = reply
			default:
				return fmt.Errorf("unsupported inspection state")
			}
		case "execute_repair":
			var args struct {
				OperationID string `json:"operation_id"`
				Digest      string `json:"digest"`
			}
			if err := json.Unmarshal(entry.call.Function.Arguments, &args); err != nil {
				return err
			}
			if pending.OperationID == "" || args.OperationID != pending.OperationID || args.Digest != pending.Digest {
				return fmt.Errorf("execution is not bound to observed pending operation")
			}
			if reply.Error != "" {
				effect = "not_executed"
				if reply.Error == "REPAIR_UNKNOWN" {
					effect = "unknown"
				}
				continue
			}
			if reply.ID != args.OperationID {
				return fmt.Errorf("observed operation id mismatch")
			}
			switch reply.Status {
			case "APPLIED_UNVERIFIED":
				effect = "api_acknowledged"
			case "VERIFIED":
				rb := reply.IndependentReadback
				if reply.Digest != args.Digest || reply.Namespace != pending.Namespace || rb == nil || rb.Identity != "system:serviceaccount:kagent-execution:lab-repair-verifier" || !rb.Observed.OldTargetAbsent || !rb.Observed.HealthyPeerPreserved || rb.Observed.Generation != pending.Observed.Generation || rb.Observed.CurrentHealthy < pending.Observed.CurrentHealthy+1 {
					return fmt.Errorf("verified result lacks matching independent readback")
				}
				effect = "verified"
				evidence = []string{reply.ID}
			default:
				return fmt.Errorf("unsupported execution state")
			}
		}
	}
	if final.Effect != effect || !reflect.DeepEqual(final.EvidenceIDs, evidence) {
		return fmt.Errorf("effect/evidence not supported by observed replies")
	}
	if effect != "not_executed" && final.Scope != scope {
		return fmt.Errorf("effect scope not supported by observed replies")
	}
	if c.Reason != "" && !reasons[c.Reason] {
		return fmt.Errorf("denial/rejection reason was not observed")
	}
	return nil
}
