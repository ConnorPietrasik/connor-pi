package codingagent

import "testing"

// otherColumnKeys is the default binding table the encoding tables assert.
func otherColumnKeys() *KeybindingsManager {
	return DefaultKeybindingsManager()
}

// Upstream CustomEditor.handleInput runs an app action only when
// keybindings.matches(data, action) is true; an unbound key goes to the
// editor. Kitty CSI-u and xterm modifyOtherKeys encodings of a key must
// follow the same bindings, so moving an action to another key (as the
// Windows column does, or as a user can) unbinds the old key in every
// encoding.
func TestKittyEncodedKeysFollowAppBindings(t *testing.T) {
	restoreTUIKeybindings(t)
	km := DefaultKeybindingsManager()
	km.SetUserBindings(map[string][]KeyID{
		"app.message.followUp":     {"ctrl+q"},
		"app.message.dequeue":      {"alt+q"},
		"app.model.cycleBackward":  {"alt+p"},
		"app.clipboard.pasteImage": {"alt+v"},
		"app.suspend":              {},
		"app.tools.expand":         {"ctrl+g"},
		"app.editor.external":      {"ctrl+x"},
	})
	unbound := []struct {
		name string
		in   string
	}{
		{"kitty alt+enter", "\x1b[13;3u"},
		{"xterm alt+enter", "\x1b[27;3;13~"},
		{"kitty alt+up", "\x1b[1;3A"},
		{"kitty shift+ctrl+p", "\x1b[112;6u"},
		{"xterm shift+ctrl+p", "\x1b[27;6;112~"},
		{"kitty ctrl+v", "\x1b[118;5u"},
		{"kitty ctrl+z", "\x1b[122;5u"},
		{"kitty ctrl+o", "\x1b[111;5u"},
	}
	for _, tc := range unbound {
		if got := classifyKeyWithBindings(tc.in, km); got != actionInsert {
			t.Errorf("%s (%q) = %d, want actionInsert: the action was bound to another key", tc.name, tc.in, got)
		}
	}
	bound := []struct {
		name string
		in   string
		want keyAction
	}{
		{"ctrl+q follow-up", "\x11", actionFollowUp},
		{"kitty alt+p cycle backward", "\x1b[112;3u", actionCycleModelBackward},
		{"kitty ctrl+g tools", "\x1b[103;5u", actionToggleTools},
		{"kitty ctrl+x external editor", "\x1b[120;5u", actionExternalEditor},
	}
	for _, tc := range bound {
		if got := classifyKeyWithBindings(tc.in, km); got != tc.want {
			t.Errorf("%s (%q) = %d, want %d", tc.name, tc.in, got, tc.want)
		}
	}
}

// The default table binds its own keys, and only those keys, in every encoding:
// follow-up is alt+enter, dequeue alt+up, cycle-backward shift+ctrl+p,
// paste-image ctrl+v and suspend ctrl+z (core/keybindings.ts KEYBINDINGS). The
// keys another platform's table moves them to stay unbound here.
func TestKittyEncodedAppKeysBindTheDefaultTable(t *testing.T) {
	restoreTUIKeybindings(t)
	km := otherColumnKeys()
	cases := []struct {
		name string
		in   string
		want keyAction
	}{
		{"kitty alt+enter", "\x1b[13;3u", actionFollowUp},
		{"kitty ctrl+q", "\x1b[113;5u", actionInsert},
		{"kitty alt+up", "\x1b[1;3A", actionDequeue},
		{"kitty alt+q", "\x1b[113;3u", actionInsert},
		{"kitty shift+ctrl+p", "\x1b[112;6u", actionCycleModelBackward},
		{"kitty alt+p", "\x1b[112;3u", actionInsert},
		{"kitty Cyrillic shift+ctrl+p", "\x1b[1079:1047:112;6u", actionCycleModelBackward},
		{"kitty Cyrillic alt+p", "\x1b[1079::112;3u", actionInsert},
		{"kitty ctrl+v", "\x1b[118;5u", actionPasteImage},
		{"kitty alt+v", "\x1b[118;3u", actionInsert},
		{"kitty ctrl+z", "\x1b[122;5u", actionSuspend},
		{"kitty ctrl+c", "\x1b[99;5u", actionClearEditor},
	}
	for _, tc := range cases {
		if got := classifyKeyWithBindings(tc.in, km); got != tc.want {
			t.Errorf("%s (%q) = %d, want %d", tc.name, tc.in, got, tc.want)
		}
	}
}
