//go:build linux

package cli

import (
	"path/filepath"
	"testing"
)

// startRPCShutdownGoFixture starts RPC mode with rpc-shutdown.mjs, a quit session_shutdown handler that never settles, and the Go SDK extension testdata/rpc-shutdown-go.
func startRPCShutdownGoFixture(t *testing.T) *rpcProcess {
	t.Helper()
	return startRPCShutdownGoFixtureWith(t)
}

// startRPCShutdownGoFixtureWith is startRPCShutdownGoFixture with extraEnv added to the process environment.
func startRPCShutdownGoFixtureWith(t *testing.T, extraEnv ...string) *rpcProcess {
	t.Helper()
	goExt := buildGoSDKFixture(t, "rpc-shutdown-go")
	fixture, err := filepath.Abs(filepath.Join("testdata", "rpc-shutdown.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	report := filepath.Join(t.TempDir(), "report.txt")
	env := []string{"HOME=" + home, "PIG_HOME=" + filepath.Join(home, ".pig"), "PIG_CODING_AGENT_DIR=" + filepath.Join(home, "agent"), "PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic", "RPC_SHUTDOWN_REPORT=" + report, "RPC_SHUTDOWN_BLOCK_QUIT=1"}
	env = append(env, extraEnv...)
	return startRPCProcessAt(t, t.TempDir(), env, "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-session", "--model", "test-faux/faux-1", "-e", fixture, "-e", goExt)
}
