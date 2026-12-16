package codingagent

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The keybindings page is a table of facts the registry already holds. A page
// written by hand drifts the moment a binding moves, and a wrong key in a
// reference table costs a reader more than a missing one: they conclude the
// feature is broken.
//
// This test lives in this package because the registry is unexported, and
// exporting it only so a test in another package could read it would add public
// surface for no production caller.

const keybindingsDocPath = "../pigdocs/content/keybindings.md"

var docRowRE = regexp.MustCompile("(?m)^\\| `(app\\.[a-zA-Z.]+)` \\| (.+?) \\|")

func documentedBindings(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Clean(keybindingsDocPath))
	if err != nil {
		t.Fatalf("read the keybindings page: %v", err)
	}
	out := map[string]string{}
	for _, m := range docRowRE.FindAllStringSubmatch(string(data), -1) {
		action, keys := m[1], strings.TrimSpace(m[2])
		if _, ok := out[action]; ok {
			continue // later tables repeat an action for platform detail
		}
		out[action] = strings.Trim(keys, "`")
	}
	return out
}

func TestEveryKeybindingIsDocumented(t *testing.T) {
	documented := documentedBindings(t)
	for action := range appKeybindingDefinitionsTable() {
		if _, ok := documented[action]; !ok {
			t.Errorf("%s has no row on the keybindings page, so a reader cannot discover it", action)
		}
	}
}

func TestNoDocumentedKeybindingHasBeenRemoved(t *testing.T) {
	defs := appKeybindingDefinitionsTable()
	for action := range documentedBindings(t) {
		if _, ok := defs[action]; !ok {
			t.Errorf("the keybindings page documents %s, which no longer exists", action)
		}
	}
}

func TestDocumentedDefaultKeysMatchTheRegistry(t *testing.T) {
	documented := documentedBindings(t)
	for action, def := range appKeybindingDefinitionsTable() {
		keys := make([]string, 0, len(def.DefaultKeys))
		for _, k := range def.DefaultKeys {
			keys = append(keys, string(k))
		}
		want := strings.Join(keys, ", ")
		if want == "" {
			want = "none"
		}
		if got := documented[action]; got != want {
			t.Errorf("%s: page says %q, registry says %q", action, got, want)
		}
	}
}
