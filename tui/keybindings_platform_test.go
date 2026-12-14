package tui

import (
	"slices"
	"testing"
)

// Ports "Windows keybinding defaults" (coding-agent test/keybindings.test.ts).
func TestUseWindowsKeybindings(t *testing.T) {
	for _, c := range []struct {
		name string
		goos string
		want bool
	}{
		{"native Windows", "windows", true},
		{"plain Linux", "linux", false},
		{"macOS", "darwin", false},
	} {
		if got := UseWindowsKeybindings(c.goos); got != c.want {
			t.Errorf("%s: UseWindowsKeybindings = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestKeybindingPlatformFor(t *testing.T) {
	for _, c := range []struct {
		goos string
		want KeybindingPlatform
	}{
		{"darwin", KeybindingPlatformDarwin},
		{"linux", KeybindingPlatformLinux},
		{"windows", KeybindingPlatformWin32},
		{"freebsd", KeybindingPlatformLinux},
	} {
		if got := KeybindingPlatformFor(c.goos); got != c.want {
			t.Errorf("KeybindingPlatformFor(%q) = %q, want %q", c.goos, got, c.want)
		}
	}
}

func TestPlatformKeysPicksTheNarrowestColumn(t *testing.T) {
	keys := PlatformKeys{
		Other:   []string{"other"},
		Darwin:  []string{"darwin"},
		Windows: []string{"windows"},
	}
	want := map[KeybindingPlatform][]string{
		KeybindingPlatformDarwin: {"darwin"},
		KeybindingPlatformLinux:  {"other"},
		KeybindingPlatformWin32:  {"windows"},
	}
	for platform, keys2 := range want {
		if got := keys.For(platform); !slices.Equal(got, keys2) {
			t.Errorf("For(%s) = %v, want %v", platform, got, keys2)
		}
	}
	unbound := PlatformKeys{Other: []string{"ctrl+z"}, Win32: []string{}}.For(KeybindingPlatformWin32)
	if unbound == nil || len(unbound) != 0 {
		t.Errorf("an empty Win32 column must unbind the key, got %#v", unbound)
	}
}

func TestTUIUndoDefaultsFollowThePlatform(t *testing.T) {
	for platform, want := range map[KeybindingPlatform][]string{
		KeybindingPlatformDarwin: {"ctrl+-"},
		KeybindingPlatformLinux:  {"ctrl+-"},
		KeybindingPlatformWin32:  {"ctrl+z"},
	} {
		kb := NewKeybindingsManager(TUIKeybindingDefinitionsFor(platform), nil)
		if got := kb.GetKeys(KBEditorUndo); !slices.Equal(got, want) {
			t.Errorf("%s undo = %v, want %v", platform, got, want)
		}
	}
}
