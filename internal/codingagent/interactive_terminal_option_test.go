package codingagent

import (
	"testing"

	"github.com/Pi-in-Go/PiG/tui"
)

// terminalMarker is an injected terminal that behaves as the process terminal; its identity is what the tests compare.
type terminalMarker struct{ tui.Terminal }

func newTerminalMarker() *terminalMarker {
	return &terminalMarker{Terminal: tui.NewStdioProcessTerminal()}
}

// interactive-mode.ts:447,626: InteractiveModeOptions.terminal is the terminal createInteractiveTui builds the renderer on; tui.ts:532 keeps it as the renderer's terminal.
func TestInteractiveTuiRendererDrivesTheInjectedTerminal(t *testing.T) {
	injected := newTerminalMarker()
	ui := CreateInteractiveTui(InteractiveTuiOptions{Terminal: injected})
	if ui.Terminal() != tui.Terminal(injected) {
		t.Fatalf("renderer terminal = %v, want the injected terminal", ui.Terminal())
	}
	if def := CreateInteractiveTui(InteractiveTuiOptions{}); def.Terminal() == tui.Terminal(injected) {
		t.Fatal("the default renderer must use the process terminal")
	}
}

// The mode passes its option through its own renderer construction (interactive-mode.ts:626).
func TestInteractiveModeBuildsItsRendererOnTheTerminalOption(t *testing.T) {
	injected := newTerminalMarker()
	m := &InteractiveMode{opts: InteractiveModeOptions{Terminal: injected}}
	handle := m.createInteractiveTui(t.Context())
	t.Cleanup(handle.cleanup)
	if got := m.tuiInst.Terminal(); got != tui.Terminal(injected) {
		t.Fatalf("mode renderer terminal = %v, want the injected terminal", got)
	}
}
