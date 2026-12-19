package codingagent

// pi: packages/coding-agent/src/core/settings-manager.ts

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// holdSettingsLock takes the lock directory of the settings.json in dir, as another process that holds proper-lockfile's lock does: every save of the file fails with ELOCKED and the file stays readable. The lock's time is ahead of the clock, so no attempt finds it stale.
func holdSettingsLock(t *testing.T, dir string) {
	t.Helper()
	lock := filepath.Join(dir, "settings.json.lock")
	if err := os.Mkdir(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	ahead := time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(lock, ahead, ahead); err != nil {
		t.Fatal(err)
	}
}

// D633. An extension's SettingsManager setter returns the failed save to the extension, where Pi's setters return nothing (settings-manager.ts:576-588); the change stays in memory, as in Pi.
func TestGraphSettingsManagerSettersReturnAFailedSave(t *testing.T) {
	agentDir := t.TempDir()
	graph := &GraphSettingsManager{manager: NewSettingsManager(t.TempDir(), agentDir)}
	holdSettingsLock(t, agentDir)
	for _, call := range []struct{ method, args string }{{"setTheme", `["dark"]`}, {"setSteeringMode", `["all"]`}} {
		if _, err := graph.Call(context.Background(), call.method, json.RawMessage(call.args)); !isProperLockfileContention(err) {
			t.Errorf("%s with the settings lock held = %v, want proper-lockfile's ELOCKED error", call.method, err)
		}
	}
	if got := graph.manager.GetSteeringMode(); got != "all" {
		t.Errorf("steering mode in memory = %q, want all", got)
	}
}
