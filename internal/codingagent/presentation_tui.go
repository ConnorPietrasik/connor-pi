// Ports packages/coding-agent/src/modes/interactive/tui-renderer.ts.
package codingagent

import (
	"io"

	"github.com/Pi-in-Go/PiG/tui"
)

// InteractiveTuiOptions supplies the shared paint surface. The driver owns terminal input, dispatch and shutdown. Nil Output selects the process terminal; nil ShowHardwareCursor preserves the renderer's construction default.
type InteractiveTuiOptions struct {
	ShowHardwareCursor *bool
	LogDirectory       string
	// Terminal is the terminal the renderer drives (createInteractiveTui's `terminal`, tui-renderer.ts); nil selects the process terminal. Output, when set, takes precedence: it is the fixed-size paint surface of tests.
	Terminal tui.Terminal
	Output   io.Writer
}

// CreateInteractiveTui creates the regular (main-screen) renderer with the shared theme, clipboard and hyperlink behavior. It does not start terminal input or activate a Session.
func CreateInteractiveTui(options InteractiveTuiOptions) tui.TUI {
	var main *tui.TuiMainScreen
	switch {
	case options.Output == nil && options.Terminal != nil:
		main = tui.NewTuiMainScreen(options.Terminal, nil, options.LogDirectory)
	case options.Output == nil:
		main = tui.New()
	default:
		// upstream: packages/tui/src/terminal.ts:ProcessTerminal
		main = tui.NewWithOutput(options.Output, 80, 24)
	}
	main.SetLogDirectory(options.LogDirectory)
	if options.ShowHardwareCursor != nil {
		main.SetShowHardwareCursor(*options.ShowHardwareCursor)
	}
	return main
}

func themeBgText(token, text string) string {
	bg := tui.ActiveTheme().GetBgAnsi(token)
	if bg == "" {
		return text
	}
	return bg + text + tui.SGRBgReset
}
