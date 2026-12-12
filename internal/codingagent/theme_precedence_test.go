package codingagent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/tui"
)

// Ports packages/coding-agent/test/resource-loader.test.ts:123-181 at the theme-loading boundary. The CLI collector's matching project/user order is checked by TestResourceLoaderUpstreamProjectPrecedence in cmd/pig.
func TestResourceLoaderUpstreamThemePrecedence(t *testing.T) {
	data, err := os.ReadFile("../../tui/theme_dark.json")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	userPath := filepath.Join(root, "agent", "themes", "collision.json")
	projectPath := filepath.Join(root, "project", ".pig", "themes", "collision.json")
	for _, path := range []string{userPath, projectPath} {
		content := strings.Replace(string(data), `"name": "dark"`, `"name": "collision-theme"`, 1)
		if path == projectPath {
			content = strings.Replace(content, `"accent": "#8abeb7"`, `"accent": "#ff00ff"`, 1)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	registry := tui.NewThemeRegistry()
	if _, diagnostics := loadThemeResources(registry, []string{projectPath, userPath}, tui.GetTerminalColorMode()); len(diagnostics) != 1 || diagnostics[0].Collision == nil {
		t.Fatalf("diagnostics = %#v, want the one collision", diagnostics)
	}
	if got := registry.PathOf("collision-theme"); got != projectPath {
		t.Fatalf("theme source = %s, want %s", got, projectPath)
	}
}
