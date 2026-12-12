package coding

import (
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/jsstring"
)

// Pi keeps text as JavaScript strings, so a lone UTF-16 unit in a model's tool arguments, an extension's user message or a persisted usage entry reaches the next consumer and the session file as the same unit, written by JSON.stringify as the escape `\ud800` with `<`, `>` and `&` literal. The comparisons below take Pi's text from the qualified Node.

func TestContextHookSeesAHandlersEditOfALoneSurrogate(t *testing.T) {
	// runner.emitContext hands the handlers the messages and uses what they return: one lone unit changed to another is a change.
	text := func(unit uint16) []extension.AgentMessage {
		return []extension.AgentMessage{{User: &agent.UserMessage{Role: "user", Content: ai.UserContentBlocks{ai.TextContent{Text: "a" + jsstring.FromUTF16([]uint16{unit})}}, Timestamp: time.Now().UnixMilli()}}}
	}
	returned, visible := text(0xd801), text(0xd800)
	returned[0].User.Timestamp, visible[0].User.Timestamp = 1, 1
	if sameContextMessages(returned, visible) {
		t.Fatal("a message whose lone surrogate changed from \\ud800 to \\ud801 was read as unchanged")
	}
}
