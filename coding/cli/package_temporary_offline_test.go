package cli

import (
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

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
