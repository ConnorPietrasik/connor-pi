package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeResourceTestFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, content := range files {
		path = filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// Ports packages/coding-agent/test/resource-loader.test.ts:370-378,417-438,486-495 using the context and system-input paths shared by startup and reload.
func TestUpstreamResourceLoaderContextOptions(t *testing.T) {
	for _, tc := range []struct {
		name, system, appendix string
		files                  map[string]string
		noContext              bool
		wantContext            bool
	}{
		{name: "discover AGENTS.md", files: map[string]string{"project/AGENTS.md": "# Project Guidelines\n\nBe helpful."}, wantContext: true},
		{name: "noContextFiles", noContext: true, files: map[string]string{"project/AGENTS.override.md": "# Override Guidelines\n\nBe helpful.", "project/AGENTS.md": "# Project Guidelines\n\nBe helpful.", "project/CLAUDE.md": "# Claude Guidelines\n\nBe helpful."}},
		{name: "discover SYSTEM.md", system: "You are a helpful assistant.", files: map[string]string{"project/.pig/SYSTEM.md": "You are a helpful assistant."}},
		{name: "discover APPEND_SYSTEM.md", appendix: "Additional instructions.", files: map[string]string{"project/.pig/APPEND_SYSTEM.md": "Additional instructions."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("PIG_HOME", filepath.Join(root, "config"))
			writeResourceTestFiles(t, root, tc.files)
			cwd, agentDir := filepath.Join(root, "project"), filepath.Join(root, "agent")
			files := loadContextFiles(cwd, agentDir, tc.noContext, true)
			if tc.wantContext {
				found := false
				for _, file := range files {
					found = found || strings.Contains(file.Path, "AGENTS.md")
				}
				if !found {
					t.Fatalf("context files = %#v", files)
				}
			} else if len(files) != 0 {
				t.Fatalf("unexpected context files: %#v", files)
			}
			inputs := resolvePromptInputs(cwd, agentDir, Args{}, true)
			if inputs.custom != tc.system || inputs.append != tc.appendix {
				t.Fatalf("prompt inputs = %#v", inputs)
			}
		})
	}
}
