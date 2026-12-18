package cli

import (
	"path/filepath"
	"testing"
)

// startSessionActionsRPC starts RPC mode with the session-actions.mjs
// extension and waits until its commands are listed.
func startSessionActionsRPC(t *testing.T) *rpcProcess {
	t.Helper()
	fixture, err := filepath.Abs(filepath.Join("testdata", "session-actions.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	p := startRPCProcessAt(t, t.TempDir(), []string{
		"PIG_HOME=" + home, "PIG_CODING_AGENT_DIR=" + filepath.Join(home, "agent"),
		"PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic",
	}, "--model", "test-faux/faux-1", "--no-session", "-e", fixture)
	p.send(`{"id":"commands","type":"get_commands"}`)
	p.await("session-actions command listing", func(record rpcRecord) bool {
		if record["type"] != "response" || record["id"] != "commands" {
			return false
		}
		data, _ := record["data"].(map[string]any)
		commands, _ := data["commands"].([]any)
		for _, value := range commands {
			if command, _ := value.(map[string]any); command["name"] == "start-run" {
				return true
			}
		}
		t.Fatalf("session-actions extension did not load; get_commands = %v\n%s", record, p.stderr.String())
		return false
	})
	return p
}
