package codingagent

import (
	"github.com/Pi-in-Go/PiG/ai"
	"testing"
)

// thinkingCompletionMode is an editor dispatch mode whose model supports
// thinking levels.
func thinkingCompletionMode(t *testing.T) *InteractiveMode {
	t.Helper()
	m, _ := newCustomEditorDispatchMode(t)
	model, ok := ai.LookupModelExact("anthropic/claude-sonnet-5-5")
	if !ok {
		t.Fatal("missing fixture model")
	}
	m.opts.Model = model.ToModel()
	if len(levelsForModel(m.opts.Model)) == 0 {
		t.Fatal("fixture model has no thinking levels")
	}
	return m
}
