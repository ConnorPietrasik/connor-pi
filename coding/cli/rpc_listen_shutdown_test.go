//go:build linux

package cli

import (
	"path/filepath"
	"testing"
)

// listenShutdownServer starts a --listen server whose sessions load the rpc-shutdown fixture with the given RPC_SHUTDOWN_* settings, and returns it with the file the fixture reports to and the agent directory whose exit.log is the server's (D102).
func listenShutdownServer(t *testing.T, extraEnv ...string) (server *listenServer, report, agentDir string) {
	t.Helper()
	dir := listenTempDir(t)
	fixture, err := filepath.Abs(filepath.Join("testdata", "rpc-shutdown.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	report = filepath.Join(dir, "report.txt")
	path := filepath.Join(dir, "pig.sock")
	env := append(listenEnv(t, dir), "PIG_TEST_FAUX_SCENARIO=parity-basic", "RPC_SHUTDOWN_REPORT="+report)
	server = startListenServer(t, append(env, extraEnv...), "--mode", "rpc", "--listen", path, "--model", "test-faux/faux-1", "--no-session",
		"--no-extensions", "--no-skills", "--no-prompt-templates", "-e", fixture)
	server.path = path
	return server, report, filepath.Join(dir, "agent")
}
