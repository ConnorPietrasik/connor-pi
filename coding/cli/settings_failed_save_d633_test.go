package cli

// pi: packages/coding-agent/src/core/settings-manager.ts

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/pilock"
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

// D633. RPC set_steering_mode and set_follow_up_mode answer an error when the mode cannot be saved, where Pi answers success (rpc-mode.ts:540-548). The running agent's queue mode has changed, as in Pi, so get_state reports the new modes.
func TestRPCQueueModeSettersAnswerAFailedSave(t *testing.T) {
	home := t.TempDir()
	agentDir := filepath.Join(home, "agent")
	cwd := filepath.Join(home, "cwd")
	for _, dir := range []string{agentDir, cwd} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	input := strings.Join([]string{
		`{"id":"steering","type":"set_steering_mode","mode":"all"}`,
		`{"id":"followup","type":"set_follow_up_mode","mode":"all"}`,
		`{"id":"after","type":"get_state"}`,
	}, "\n") + "\n"

	binary := buildPigBinaryForSignalTest(t)
	holdSettingsLock(t, agentDir)
	cmd := exec.Command(binary, "--mode", "rpc", "--model", "test-faux/faux-1", "--no-extensions", "--offline", "--no-session")
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "HOME="+home, "PIG_HOME="+home, "PI_HOME="+home, "PIG_CODING_AGENT_DIR="+agentDir, "PI_CODING_AGENT_DIR="+agentDir, "PIG_TEST_FAUX=1")
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("RPC process: %v\n%s", err, stderr.String())
	}

	responses := map[string]map[string]any{}
	scanner := bufio.NewScanner(bytes.NewReader(stdout.Bytes()))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var record map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatalf("decode RPC output: %v", err)
		}
		if id, _ := record["id"].(string); record["type"] == "response" && id != "" {
			responses[id] = record
		}
	}
	for _, id := range []string{"steering", "followup"} {
		response := responses[id]
		if response == nil || response["success"] != false || response["error"] != pilock.ErrLocked.Error() {
			t.Errorf("%s response = %v, want an error response with %q\nstderr:\n%s", id, response, pilock.ErrLocked, stderr.String())
		}
	}
	after, _ := responses["after"]["data"].(map[string]any)
	if after["steeringMode"] != "all" || after["followUpMode"] != "all" {
		t.Errorf("state after the setters = %v, want both queue modes all: the running agent's mode changes, as in Pi", after)
	}
	if _, err := os.Stat(filepath.Join(agentDir, "settings.json")); !os.IsNotExist(err) {
		t.Errorf("settings.json after two refused saves: %v, want no file", err)
	}
}

// D633. The config selector reports a toggle that could not be saved and shows the entry in its previous state, where Pi's selector keeps the toggle (config-selector.ts:552-564, :626-628).
func TestConfigSelectorReportsAToggleThatCouldNotBeSaved(t *testing.T) {
	toggle := func(t *testing.T, selector interface {
		Render(int) []string
		HandleInput(string)
	}, settingsDir string) {
		t.Helper()
		before := strings.Join(selector.Render(80), "\n")
		holdSettingsLock(t, settingsDir)
		_, stderr, _ := captureStdoutStderr(t, func() int { selector.HandleInput(" "); return 0 })
		if !strings.HasPrefix(stderr, "config toggle: ") || !strings.Contains(stderr, pilock.ErrLocked.Error()) {
			t.Errorf("stderr = %q, want config toggle: and %q", stderr, pilock.ErrLocked)
		}
		if after := strings.Join(selector.Render(80), "\n"); after != before {
			t.Errorf("the selector shows the toggle that was not saved:\n%s\nbefore:\n%s", after, before)
		}
	}
	t.Run("global scope", func(t *testing.T) {
		_, cwd, agentDir := resourceExtensionFixture(t)
		sm := codingagent.NewSettingsManagerWithProjectTrust(cwd, agentDir, true)
		selector, err := newScopedConfigSelector(cwd, agentDir, sm, sm, false, true, []string{"llama.cpp", "mcp"})
		if err != nil {
			t.Fatal(err)
		}
		toggle(t, selector, agentDir)
	})
	t.Run("project scope", func(t *testing.T) {
		_, cwd, agentDir := resourceExtensionFixture(t)
		global := codingagent.NewSettingsManagerWithProjectTrust(cwd, agentDir, false)
		sm := codingagent.NewSettingsManagerWithProjectTrust(cwd, agentDir, true)
		selector, err := newScopedConfigSelector(cwd, agentDir, global, sm, true, true, []string{"mcp"})
		if err != nil {
			t.Fatal(err)
		}
		projectDir := codingagent.ProjectConfigDir(cwd)
		if err := os.MkdirAll(projectDir, 0o755); err != nil {
			t.Fatal(err)
		}
		toggle(t, selector, projectDir)
	})
}
