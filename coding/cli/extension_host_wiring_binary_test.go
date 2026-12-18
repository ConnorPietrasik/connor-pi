package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// runHostWiringMode runs the real binary in mode with the given extensions and no prompt, and returns the lines the extensions wrote to their report. Print and JSON mode read an empty stdin; RPC mode reads a closed one, which disposes the runtime as rpc-mode.ts does at input end.
func runHostWiringMode(t *testing.T, mode string, extraArgs []string, extensions ...string) []string {
	t.Helper()
	return runHostWiringModeEnv(t, mode, nil, extraArgs, extensions...)
}

// runHostWiringModeEnv is runHostWiringMode with extra environment variables.
func runHostWiringModeEnv(t *testing.T, mode string, env []string, extraArgs []string, extensions ...string) []string {
	t.Helper()
	binary := buildPigBinaryForSignalTest(t)
	home, cwd := t.TempDir(), t.TempDir()
	report := filepath.Join(t.TempDir(), "report.jsonl")
	args := []string{"--no-extensions", "--no-skills", "--no-prompt-templates", "--session-dir", t.TempDir()}
	for _, path := range extensions {
		fixture, err := filepath.Abs(filepath.Join("testdata", path))
		if err != nil {
			t.Fatal(err)
		}
		args = append(args, "-e", fixture)
	}
	args = append(args, extraArgs...)
	switch mode {
	case "print":
		args = append(args, "--print")
	case "json", "rpc":
		args = append(args, "--mode", mode)
	default:
		t.Fatalf("unknown mode %q", mode)
	}
	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Dir = cwd
	cmd.Env = append(append(os.Environ(), env...), "HOME="+home, "PIG_HOME="+filepath.Join(home, ".pig"), "PIG_CODING_AGENT_DIR="+filepath.Join(home, "pig"), "WIRING_REPORT="+report)
	cmd.Stdin = strings.NewReader("")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s mode: %v\n%s", mode, err, out)
	}
	data, err := os.ReadFile(report)
	if err != nil {
		t.Fatalf("%s mode wrote no report: %v\n%s", mode, err, out)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

// An SDK extension that computes a schema with a member of Type the host's type engine runs (Pick) loads in every mode of the stock pig binary: the Go SDK
// sends the call to the host (type.engine), and the engine is registered by coding/extension/pigsdk, which every pig program that embeds an SDK links, so no
// host the command builds can meet the call without an engine. The subprocess package's own test binary links no pigsdk, so it registers the engine for its fixtures
// (coding/extension/host/subprocess/type_engine_testmain_test.go); this test is the production path.
func TestStockPigHostsTheTypeEngineForSDKExtensionsInEveryMode(t *testing.T) {
	t.Parallel()
	want := []string{`{"event":"type_engine","keys":["id","n"]}`}
	for _, mode := range []string{"print", "json", "rpc"} {
		t.Run(mode, func(t *testing.T) {
			got := runHostWiringMode(t, mode, nil, "host-wiring-type-engine")
			if !slices.Equal(got, want) {
				t.Fatalf("records:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}
