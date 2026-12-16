package codingagent

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/tui"
)

// TestAltVPasteImageEncodingResolves guards the byte->keyID resolution fix:
// the legacy alt+v encoding \x1bv must resolve to whatever action paste-image
// is bound to. Before the union in Matches, the static keyIDInputs table had no
// generic "alt+printable = ESC+key" rule and no alt+v entry, so \x1bv resolved
// to nothing. This test binds paste-image to alt+v directly and asserts every
// alt+v wire form classifies as the paste action.
func TestAltVPasteImageEncodingResolves(t *testing.T) {
	restoreTUIKeybindings(t)
	km := DefaultKeybindingsManager()
	km.SetUserBindings(map[string][]KeyID{"app.clipboard.pasteImage": {"alt+v"}})
	for _, enc := range []string{"\x1bv", "\x1b[118;3u", "\x1b[118;3:1u"} {
		if got := classifyKeyWithBindings(enc, km); got != actionPasteImage {
			t.Errorf("alt+v bound to paste-image: classifyKeyWithBindings(%q) = %d, want actionPasteImage (%d)", enc, got, actionPasteImage)
		}
	}
	// Guard against over-matching: ctrl+v must NOT resolve to paste-image when
	// only alt+v is bound.
	if got := classifyKeyWithBindings("\x16", km); got == actionPasteImage {
		t.Errorf("ctrl+v (\\x16) must not resolve to paste-image when only alt+v is bound; got actionPasteImage")
	}
}

// The control keys whose classification depends on the binding table: ctrl+v
// pastes, ctrl+z suspends, and an unbound alt+v stays an insert. Follow-up and
// cycle-model-backward arrive as their legacy encodings and as kitty CSI-u.
func TestDivergentControlKeys(t *testing.T) {
	cases := []struct {
		name string
		enc  string
		want keyAction
	}{
		{"ctrl+v", "\x16", actionPasteImage},
		{"ctrl+z", "\x1a", actionSuspend},
		{"alt+v", "\x1bv", actionInsert},
		{"alt+enter legacy ESC CR follow-up", "\x1b\r", actionFollowUp},
		{"ctrl+shift+p kitty cycle model backward", "\x1b[112;6u", actionCycleModelBackward},
		{"ctrl+shift+p xterm cycle model backward", "\x1b[27;6;112~", actionCycleModelBackward},
	}
	for _, c := range cases {
		if got := classifyKey(c.enc); got != c.want {
			t.Errorf("%s (%q): classifyKey = %d, want %d", c.name, c.enc, got, c.want)
		}
	}
}

// Ports "applies the detected defaults consistently"
// (coding-agent test/keybindings.test.ts) over the default table.
func TestKeybindingDefinitionsApplyDefaults(t *testing.T) {
	defs := keybindingDefinitions()
	for id, want := range map[string][]string{
		"app.clipboard.pasteImage": {"ctrl+v"},
		"app.message.followUp":     {"alt+enter"},
		"app.model.cycleBackward":  {"shift+ctrl+p"},
		"app.message.dequeue":      {"alt+up"},
		tui.KBEditorUndo:           {"ctrl+-"},
	} {
		if got := defs[id].DefaultKeys; !slices.Equal(got, want) {
			t.Errorf("%s defaults = %v, want %v", id, got, want)
		}
	}
}

// The TUI registry receives the merged table, so a tui-package component can
// resolve an app action and its user override without the coding-agent
// manager.
func TestKeybindingsManagerInstallsAppDefinitionsInTUIRegistry(t *testing.T) {
	restoreTUIKeybindings(t)
	previous := tui.GetTUIKeybindings()
	t.Cleanup(func() { tui.SetTUIKeybindings(previous) })

	km := DefaultKeybindingsManager()
	if got := tui.GetTUIKeybindings().GetKeys("app.model.select"); !slices.Equal(got, []string{"ctrl+l"}) {
		t.Fatalf("TUI registry app.model.select = %v, want [ctrl+l]", got)
	}
	km.SetUserBindings(map[string][]KeyID{"app.model.select": {"ctrl+k"}, tui.KBEditorUndo: {"ctrl+z"}})
	km.syncToTUI()
	kb := tui.GetTUIKeybindings()
	if !kb.Matches("\x0b", "app.model.select") || kb.Matches("\x0c", "app.model.select") {
		t.Fatalf("TUI registry ignores the app.model.select override: %v", kb.GetKeys("app.model.select"))
	}
	if got := kb.GetKeys(tui.KBEditorUndo); !slices.Equal(got, []string{"ctrl+z"}) {
		t.Fatalf("TUI registry undo = %v, want [ctrl+z]", got)
	}
}

// Ports packages/coding-agent/test/keybindings.test.ts:
// "KeybindingsManager file loading › reports a parse error in keybindings.json and falls back to defaults".
func TestKeybindingsManagerFileLoadingReportsParseErrorAndFallsBack(t *testing.T) {
	restoreTUIKeybindings(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.json")

	if err := os.WriteFile(path, []byte("{\"app.exit\": [\"ctrl+q\"],}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager := NewKeybindingsManager(dir)
	wantPrefix := "Invalid keybindings file " + path + ": "
	if got := manager.GetLoadError(); !strings.HasPrefix(got, wantPrefix) {
		t.Fatalf("GetLoadError() = %q, want prefix %q", got, wantPrefix)
	}
	if got := manager.GetKeys("app.exit"); !slices.Equal(got, []KeyID{"ctrl+d"}) {
		t.Fatalf("GetKeys(app.exit) = %v, want [ctrl+d]", got)
	}

	if err := os.WriteFile(path, []byte("{\"app.exit\": [\"ctrl+q\"]}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager.Reload()
	if got := manager.GetLoadError(); got != "" {
		t.Fatalf("GetLoadError() after valid reload = %q, want empty", got)
	}
	if got := manager.GetKeys("app.exit"); !slices.Equal(got, []KeyID{"ctrl+q"}) {
		t.Fatalf("GetKeys(app.exit) after valid reload = %v, want [ctrl+q]", got)
	}

	if err := os.WriteFile(path, []byte("[]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager.Reload()
	wantArrayErr := "Invalid keybindings file " + path + ": expected a JSON object"
	if got := manager.GetLoadError(); got != wantArrayErr {
		t.Fatalf("GetLoadError() after array reload = %q, want %q", got, wantArrayErr)
	}
	if got := manager.GetKeys("app.exit"); !slices.Equal(got, []KeyID{"ctrl+d"}) {
		t.Fatalf("GetKeys(app.exit) after array reload = %v, want [ctrl+d]", got)
	}
}
