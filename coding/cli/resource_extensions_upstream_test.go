package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func resourceExtensionFixture(t *testing.T) (root, cwd, agentDir string) {
	t.Helper()
	root = t.TempDir()
	cwd, agentDir = filepath.Join(root, "project"), filepath.Join(root, "agent")
	for _, dir := range []string{cwd, agentDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PIG_HOME", filepath.Join(root, "config"))
	t.Setenv("PIG_CODING_AGENT_DIR", agentDir)
	return root, cwd, agentDir
}
