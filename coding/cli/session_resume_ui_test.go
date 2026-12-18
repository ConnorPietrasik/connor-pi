//go:build linux

package cli

import (
	"bytes"
	"os"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// resumableSession writes a Session log recorded in cwd with one exchange, so it can be resumed, and returns its path.
func resumableSession(t *testing.T, cwd, sessionDir, id string) string {
	t.Helper()
	manager, err := codingagent.NewSessionManagerWithDir(cwd, sessionDir).Create(id, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AppendMessage(agent.AgentMessage{User: &agent.UserMessage{Role: agent.RoleUser, Content: ai.UserContentBlocks{ai.TextContent{Text: "from elsewhere"}}, Timestamp: 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AppendMessage(agent.AgentMessage{Assistant: &agent.AssistantMessage{Role: agent.RoleAssistant, Content: []ai.AssistantContentBlock{ai.TextContent{Text: "reply"}}, Usage: &ai.Usage{Input: 1, Output: 1}, StopReason: "stop", Timestamp: 2}}); err != nil {
		t.Fatal(err)
	}
	return manager.Path()
}

// waitScreen returns once the terminal output holds needle.
func (p *interactivePig) waitScreen(needle, what string) {
	p.t.Helper()
	deadline := time.Now().Add(testbudget.Wait(p.t))
	for !bytes.Contains(p.output.since(0), []byte(needle)) {
		if time.Now().After(deadline) {
			data, _ := os.ReadFile(p.log)
			p.t.Fatalf("never saw %s (%q); extension log:\n%s\nscreen tail: %q", what, needle, data, printableTail(p.output.since(0), 1500))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

const (
	keyEnter = "\r"
	keyDown  = "\x1b[B"
)

// resume runs /resume, widens the picker to every folder (the Sessions under test belong to other folders) and selects the Session whose first message is "from elsewhere".
func (p *interactivePig) resume() {
	p.t.Helper()
	p.command("/resume")
	p.waitScreen("Resume Session", "the session picker")
	p.send("\t")
	p.waitScreen("from elsewhere", "the other folder's Session")
	p.send(keyEnter)
}

// printableTail returns the last n printable characters of terminal output, without escape sequences.
func printableTail(data []byte, n int) string {
	var out []byte
	inEscape := false
	for _, b := range data {
		switch {
		case b == 0x1b:
			inEscape = true
		case inEscape:
			if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '~' {
				inEscape = false
			}
		case b >= 0x20 || b == '\n':
			out = append(out, b)
		}
	}
	return string(out[max(0, len(out)-n):])
}
