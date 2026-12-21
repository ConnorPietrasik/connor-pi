package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/ignorerules"
)

// TestStartupSkillsIgnoreWorkBudget drives startup's skill loader with rules
// that do not exclude any skills. Pi retains its matcher across the walk
// (skills.ts:187-188, 257-265), rather than compiling it for each candidate.
func TestStartupSkillsIgnoreWorkBudget(t *testing.T) {
	root := t.TempDir()
	const skillCount = 32
	for i := range skillCount {
		dir := filepath.Join(root, fmt.Sprintf("skill-%02d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		body := fmt.Sprintf("---\nname: skill-%02d\ndescription: ordinary skill\n---\nbody\n", i)
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	load := func() {
		loaded := codingagent.LoadSkillsFromDir(codingagent.LoadSkillsFromDirOptions{Dir: root, Source: "user"})
		if len(loaded.Skills) != skillCount || len(loaded.Diagnostics) != 0 {
			t.Fatalf("loaded %d skills, diagnostics %v", len(loaded.Skills), loaded.Diagnostics)
		}
		for i, skill := range loaded.Skills {
			if skill.Name != fmt.Sprintf("skill-%02d", i) || skill.Description != "ordinary skill" {
				t.Fatalf("skill %d = %+v", i, skill)
			}
		}
	}
	baseline := testing.AllocsPerRun(1, load)
	patterns := make([]string, 32)
	for i := range patterns {
		patterns[i] = fmt.Sprintf("generated-%d/**", i)
	}
	compile := testing.AllocsPerRun(1, func() { ignorerules.AppendPatterns(nil, patterns) })
	ignorePath := filepath.Join(root, ".gitignore")
	if err := os.WriteFile(ignorePath, []byte(strings.Join(patterns, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	withRules := testing.AllocsPerRun(1, load)
	// Allow one matcher construction plus another construction's worth for
	// reading and splitting the ignore file. No allowance scales with paths.
	if withRules-baseline > 2*compile {
		t.Fatalf("ignore overhead = %.0f allocations, two constructions = %.0f; rules must be reused across the walk", withRules-baseline, 2*compile)
	}
	if err := os.WriteFile(ignorePath, []byte("skill-00/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reloaded := codingagent.LoadSkillsFromDir(codingagent.LoadSkillsFromDirOptions{Dir: root, Source: "user"})
	if len(reloaded.Skills) != skillCount-1 || reloaded.Skills[0].Name != "skill-01" {
		t.Fatal("a new discovery walk reused stale ignore rules")
	}
}

const (
	commandShimRealEnv = "PIG_TEST_COMMAND_SHIM_REAL"
	commandShimLogEnv  = "PIG_TEST_COMMAND_SHIM_LOG"
)

// writeCommandShim puts name on a PATH directory ahead of the real command and
// returns the environment that activates it. The shim is this test binary:
// TestMain sees commandShimRealEnv, appends the invocation's arguments to the
// log, one line per call, and runs the real command. It works on every
// platform the test binary runs on.
func writeCommandShim(t *testing.T, dir, name, log string) []string {
	t.Helper()
	real, err := exec.LookPath(name)
	if err != nil {
		t.Fatalf("look up %s: %v", name, err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(dir, name)
	if runtime.GOOS == "windows" {
		shim += ".exe"
	}
	if err := os.Link(self, shim); err != nil {
		data, readErr := os.ReadFile(self)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if err := os.WriteFile(shim, data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return []string{commandShimRealEnv + "=" + real, commandShimLogEnv + "=" + log}
}

// runCommandShim is the shim side of writeCommandShim. It returns the real
// command's exit code.
func runCommandShim(real, log string) int {
	file, err := os.OpenFile(log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "command shim log:", err)
		return 2
	}
	_, err = fmt.Fprintln(file, strings.Join(os.Args[1:], " "))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "command shim log:", err)
		return 2
	}
	command := exec.Command(real, os.Args[1:]...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	command.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, commandShimRealEnv+"=") || strings.HasPrefix(entry, commandShimLogEnv+"=")
	})
	if err := command.Run(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return exit.ExitCode()
		}
		fmt.Fprintln(os.Stderr, "command shim:", err)
		return 2
	}
	return 0
}

func shimInvocations(t *testing.T, log string) []string {
	t.Helper()
	data, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}

// A warm startup counts its work instead of timing it. This is the owner's
// scenario: PiG Standard's Go extensions were built by an earlier run, the
// staged SDK is current, and another process holds the staged-SDK stage lock
// for the whole run. The startup must acquire no SDK lock (an acquisition
// would block until the test deadline), run no compiler, and still load every
// extension.
