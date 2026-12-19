package cli

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// Pi package-manager.ts:getTemporaryDir hashes "npm-" for the shared temporary npm prefix.
func temporaryNpmCacheFixturePath(agentDir, name string) string {
	digest := sha256.Sum256([]byte("npm-"))
	return filepath.Join(agentDir, "tmp", "extensions", "npm", fmt.Sprintf("%x", digest[:4]), "node_modules", filepath.FromSlash(name))
}

func BenchmarkTemporaryNpmOfflineCacheMiss(b *testing.B) {
	b.Setenv("PI_OFFLINE", "1")
	b.Setenv("PIG_OFFLINE", "")
	cwd, agentDir := b.TempDir(), b.TempDir()
	sm := codingagent.NewSettingsManager(cwd, agentDir)
	if err := sm.SetNpmCommand([]string{filepath.Join(b.TempDir(), "must-not-run")}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		resolved, err := resolveCLIExtensionSource(cwd, agentDir, sm, "npm:review-missing", nil)
		if err != nil || resolved != "" {
			b.Fatalf("offline resolver=%q, %v", resolved, err)
		}
	}
}
