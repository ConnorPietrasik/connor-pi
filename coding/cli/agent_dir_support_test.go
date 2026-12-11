// SPDX-License-Identifier: MIT

package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// unmakeableAgentDirForCLI returns an agent directory path whose first component is a regular file, so creating it fails with ENOTDIR, and a working directory beside it.
func unmakeableAgentDirForCLI(t *testing.T) (agentDir, cwd string) {
	t.Helper()
	root := shortTempDir(t)
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	cwd = filepath.Join(root, "cwd")
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, "file", "agent"), cwd
}
