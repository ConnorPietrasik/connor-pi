package codingagent

// pi: packages/coding-agent/src/core/tools/renderers/read.ts

// pi: packages/coding-agent/src/core/tools/renderers/write.ts

// pi: packages/coding-agent/src/core/tools/renderers/edit.ts

// pi: packages/coding-agent/src/core/tools/renderers/bash.ts

// pi: packages/coding-agent/src/core/tools/renderers/grep.ts

// pi: packages/coding-agent/src/core/tools/renderers/find.ts

// pi: packages/coding-agent/src/core/tools/renderers/ls.ts

// pi: packages/coding-agent/src/core/tools/renderers/index.ts

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/tui"
)

// builtinToolCardsScript is the Pi oracle's absolute path, taken before a test changes its working directory.
var builtinToolCardsScript, _ = filepath.Abs("testdata/builtin_tool_cards.mjs")

// toolCardClockStart is the Unix millisecond each probe's card clock starts at, on both sides (builtin_tool_cards.mjs).
const toolCardClockStart = 1_700_000_000_000

type toolCardResult struct {
	Content []map[string]any `json:"content"`
	IsError bool             `json:"isError"`
	Details map[string]any   `json:"details,omitempty"`
}

type toolCardProbe struct {
	Tool    string          `json:"tool"`
	Args    map[string]any  `json:"args"`
	Result  *toolCardResult `json:"result"`
	Partial bool            `json:"partial"`
	// Streaming draws the call while its arguments still arrive: no execution start and no completed arguments on either side.
	Streaming bool `json:"streaming,omitempty"`
	NoImages  bool `json:"noImages"`
	// Images is the terminal image protocol the card sees ("" shows image fallback text only).
	Images   string `json:"images,omitempty"`
	Expanded bool   `json:"expanded"`
	Width    int    `json:"width"`
	Theme    string `json:"theme"`
	CWD      string `json:"cwd"`
	// Hyperlinks is the terminal's OSC 8 support, which the path in a call header links through (renderToolPath).
	Hyperlinks bool `json:"hyperlinks,omitempty"`
	// DocsPage names a page of the documentation root (README.md, docs/x.md); the Pi oracle reads it from Pi's package and Args holds PiG's page.
	DocsPage string `json:"docsPage,omitempty"`
	// Settle waits for the edit call's diff preview before the card is drawn.
	Settle bool `json:"settle,omitempty"`
	// Bindings are user keybindings (the expand hint names the keys bound to app.tools.expand).
	Bindings map[string][]string `json:"bindings,omitempty"`
	// ElapsedMs is how far the card clock moves between the start event and the result: both sides fix the clock
	// (toolTimerNow, Date.now()) so the bash card's Elapsed and Took rows show this span, not the scheduler's.
	ElapsedMs int64 `json:"elapsedMs"`
	// NoDefinition draws a grep, find or ls card from the built-in renderers by tool name (withBuiltInRenderers), as for a call whose
	// tool has no registered definition; the Pi oracle never sees it.
	NoDefinition bool `json:"-"`
}

// piToolCardRows renders each probe with pinned Pi (testdata/builtin_tool_cards.mjs) and returns its rows.

// compareToolCards renders each probe with Pi and with Pig and reports the first rows that differ.

// edit.ts renderCall once its diff preview has settled: a Box in the success background holding the path and the diff the edits would make, or in the error background holding the error text, against pinned Pi
// (the pending card, before the preview lands, is the "edit pending" probes of TestBuiltinToolCardsMatchPi). The Pi probe waits for the preview and PiG's card draws once it lands.

// createAllToolRenderers (renderers/index.ts) keys grep, find and ls to their renderCall and renderResult: a card for such a tool with
// no definition of its own draws the same rows Pi's definitions draw, header and result body.

// TestBuiltinToolCardsProbeDump prints the corpus for the Pi side of the tools/24 parity scenario.

// TestBuiltinToolCardsParity prints Pig's rows, one JSON line per probe, for the tools/24 parity scenario.

// renderRequestWatcher is the TUI a probe's card asks for repaints. The edit call's preview computes off the UI loop and, once it has stored
// the preview the next draw shows, asks for a repaint (editRenderCall). That request is the signal Settle waits for: the preview can land
// before the card's first frame is drawn, so a frame that differs from the first one is not a signal that the preview ever lands.
type renderRequestWatcher struct {
	tui.TUI
	requests chan struct{}
}

// renderBuiltinToolCards drives one card per probe through the interactive mode's tool events and returns its rows.

// rebindExpandCards copies each collapsed 80-column probe once per expand-key binding set: rebound, multi-key and unbound, which the hint names.
func rebindExpandCards(probes []toolCardProbe, names []string) ([]toolCardProbe, []string) {
	n := len(probes)
	for _, bindings := range []map[string][]string{{"app.tools.expand": {"ctrl+e"}}, {"app.tools.expand": {"ctrl+e", "alt+x"}}, {"app.tools.expand": {}}} {
		for i := range n {
			if probes[i].Expanded || probes[i].Width != 80 || probes[i].Result == nil {
				continue
			}
			probe := probes[i]
			probe.Bindings = bindings
			probes = append(probes, probe)
			names = append(names, fmt.Sprintf("%s rebound expand %v", names[i], bindings))
		}
	}
	return probes, names
}

// installCardBindings installs the interactive mode's merged tui and app table with the probe's user bindings, which the hints read.
// The process-wide keybindings are restored when the test ends, so a rebound expand key does not reach later tests.
func installCardBindings(t *testing.T, probe toolCardProbe) {
	t.Helper()
	restoreTUIKeybindings(t)
	userBindings := map[string][]KeyID{}
	for action, keys := range probe.Bindings {
		userBindings[action] = []KeyID{}
		for _, key := range keys {
			userBindings[action] = append(userBindings[action], KeyID(key))
		}
	}
	NewKeybindingsManagerFromBindings(userBindings, "")
}
