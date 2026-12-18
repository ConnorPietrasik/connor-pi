package cli

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
)

var wallClockMillis = regexp.MustCompile(`"timestamp":[0-9]{13}`)

// relevantJSONLines keeps the lines of a JSONL stream that carry the extension's values.
func relevantJSONLines(text string) string {
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		if strings.Contains(line, "probe") || strings.Contains(line, "echo_bridge") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// A custom message an extension sent is written on the RPC and JSON wire as createCustomMessage builds it (messages.ts:123-137): {role, customType, content, display, details, timestamp}, with `details` as the extension wrote it.
func TestRPCCustomMessageIsWrittenInPiMemberOrder(t *testing.T) {
	message := agent.AgentMessage{Custom: map[string]any{
		"timestamp": int64(1), "details": json.RawMessage(`{"zeta":1,"alpha":2}`), "display": true, "content": "note", "customType": "probe", "role": "custom",
	}}
	events, err := rpcAgentEvent(agent.MessageEndEvent{Message: message})
	if err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(events[0]); err != nil {
		t.Fatal(err)
	}
	const want = `{"type":"message_end","message":{"role":"custom","customType":"probe","content":"note","display":true,"details":{"zeta":1,"alpha":2},"timestamp":1}}` + "\n"
	if encoded.String() != want {
		t.Fatalf("message_end =\n%swant\n%s", encoded.String(), want)
	}
}

// toolDurationMs matches the execution or response time Pi 1.1.0 writes after isError on tool_execution_end and results (agent-loop.ts:933-942) and on assistant messages (event-stream.ts:127-128). Its value is wall time, so only its presence and position are stable.
var toolDurationMs = regexp.MustCompile(`,"durationMs":[0-9]+`)

// withoutDurationMs drops every durationMs in text and fails when it finds none: a tool that ran reports one.
func withoutDurationMs(t *testing.T, text string) string {
	t.Helper()
	if !toolDurationMs.MatchString(text) {
		t.Errorf("no message carries durationMs:\n%s", toolExecutionLines(text))
	}
	return toolDurationMs.ReplaceAllString(text, "")
}
