package codingagent

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/tui"
)

// isolateTerminalCapabilities pins a Kitty environment, which auto-detects
// images, truecolor, and hyperlinks, and restores the capability state.
func isolateTerminalCapabilities(t *testing.T) {
	t.Helper()
	restoreStartupTheme(t)
	for _, name := range []string{"TMUX", "TERM", "HERDR_ENV", "PI_HYPERLINKS", "PI_IMAGE_PROTOCOL", "PI_TRUE_COLOR"} {
		t.Setenv(name, "")
	}
	t.Setenv("KITTY_WINDOW_ID", "1")
	tui.SetCapabilityOverrides(tui.CapabilityOverrides{})
	tui.ResetCapabilitiesCache()
	t.Cleanup(func() { tui.SetCapabilityOverrides(tui.CapabilityOverrides{}) })
}

func settingsFromJSON(t *testing.T, body string) Settings {
	t.Helper()
	var s Settings
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Upstream InteractiveMode's constructor calls
// setCapabilityOverrides(settingsManager.getTerminalCapabilityOverrides()).
func TestNewInteractiveModeAppliesTerminalCapabilitySettings(t *testing.T) {
	isolateTerminalCapabilities(t)
	NewInteractiveMode(nil, InteractiveModeOptions{
		CWD:      t.TempDir(),
		AgentDir: t.TempDir(),
		Settings: settingsFromJSON(t, `{"terminal": {"hyperlinks": false, "images": false, "trueColor": false}}`),
	})
	if got := tui.GetCapabilities(); got.Hyperlinks || got.Images != "" || got.TrueColor {
		t.Fatalf("capabilities after construction = %+v, want the settings overrides", got)
	}
}

// Upstream /reload runs applyRuntimeSettings, which re-applies the terminal
// capability overrides from the reloaded settings.
func TestReloadAppliesTerminalCapabilitySettings(t *testing.T) {
	restoreStartupTheme(t) // Reload applies the theme setting, which selects the process-wide active theme.
	isolateTerminalCapabilities(t)
	agentDir := t.TempDir()
	cwd := t.TempDir()
	sm := NewSettingsManager(cwd, agentDir)
	m := reloadTestMode(InteractiveModeOptions{CWD: cwd, AgentDir: agentDir, SettingsManager: sm, Settings: sm.Get(), NoPromptTemplates: true, NoThemes: true})
	if got := tui.GetCapabilities(); !got.Hyperlinks {
		t.Fatalf("kitty without settings = %+v, want hyperlinks", got)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "settings.json"), []byte(`{"terminal": {"hyperlinks": false, "images": "iterm2"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.buildSlashContext(t.Context()).Reload(); err != nil {
		t.Fatal(err)
	}
	if got := tui.GetCapabilities(); got.Hyperlinks || got.Images != tui.ImageProtocolITerm2 {
		t.Fatalf("capabilities after /reload = %+v, want hyperlinks off and iterm2 images", got)
	}
}

// Upstream createStartupTui applies the overrides before the first startup
// prompt renders.
func TestStartupPromptAppliesTerminalCapabilitySettings(t *testing.T) {
	isolateTerminalCapabilities(t)
	restoreStartupTheme(t)
	terminal := &fakeStartupTerminal{}
	selector := tui.NewExtensionSelectorComponent("Pick", []string{"a"}, nil, nil)
	opts := StartupUIOptions{Settings: settingsFromJSON(t, `{"theme": "dark", "terminal": {"trueColor": false}}`)}
	done := make(chan error, 1)
	go func() {
		_, err := runStartupComponentWith(selector, opts, false, tui.NewWithOutput(io.Discard, 80, 24), terminal)
		done <- err
	}()
	terminal.send(t, "\r")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := tui.GetCapabilities(); got.TrueColor {
		t.Fatalf("capabilities after the startup prompt = %+v, want truecolor off", got)
	}
}
