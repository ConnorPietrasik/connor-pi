package codingagent

import (
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/tui"
)

// The same binding runs at startup and after model changes; it reads no transcript history and starts no background work.
func BenchmarkInteractiveThinkingStateBinding(b *testing.B) {
	model := &ai.Model{ID: "sparse", Capabilities: ai.ModelCapabilities{MaxThinking: ai.ThinkingLevel(ai.ThinkingHigh)}}
	m := &InteractiveMode{agent: mustNewAgent(agent.AgentOptions{Model: model, ThinkingLevel: ai.ThinkingHigh}), editor: tui.NewEditor(), statusLine: NewFooterComponent(model, "", nil)}
	b.ReportAllocs()
	for b.Loop() {
		m.initThinkingLevel()
	}
}
