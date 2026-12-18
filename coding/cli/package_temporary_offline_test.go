package cli

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// Pi package-manager.ts:getTemporaryDir hashes "npm-" for the shared temporary npm prefix.
func temporaryNpmCacheFixturePath(agentDir, name string) string {
	digest := sha256.Sum256([]byte("npm-"))
	return filepath.Join(agentDir, "tmp", "extensions", "npm", fmt.Sprintf("%x", digest[:4]), "node_modules", filepath.FromSlash(name))
}

func TestRPCOfflineMissingTemporaryNpmExtensionIsSkipped(t *testing.T) {
	root := t.TempDir()
	agentDir := filepath.Join(root, "agent")
	p := startRPCProcessAt(t, root, []string{
		"HOME=" + root, "PIG_HOME=" + filepath.Join(root, "pig"),
		"PIG_CODING_AGENT_DIR=" + agentDir, "PI_CODING_AGENT_DIR=" + agentDir,
		"PI_OFFLINE=1", "PIG_OFFLINE=1",
	}, "--offline", "--no-session", "--no-extensions", "-e", "npm:review-missing", "--model", "openai/gpt-4.1")
	p.send(`{"id":"state","type":"get_state"}`)
	p.await("state after optional offline npm cache miss", func(record rpcRecord) bool {
		if record["type"] != "response" || record["id"] != "state" {
			return false
		}
		if record["success"] != true {
			t.Fatalf("get_state failed: %+v\n%s", record, p.stderr.String())
		}
		return true
	})
	p.closeInput()
	p.waitForExit("offline npm cache miss")
	if _, err := os.Stat(temporaryNpmCacheFixturePath(agentDir, "review-missing")); !os.IsNotExist(err) {
		t.Fatalf("offline startup installed a missing Package: %v", err)
	}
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
