package cli

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/pigdocs"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// fileTreeOf lists every path under root, relative to it, in lexical order.
func fileTreeOf(t *testing.T, root string) []string {
	t.Helper()
	var paths []string
	if err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if rel, err := filepath.Rel(root, path); err == nil && rel != "." {
			paths = append(paths, filepath.ToSlash(rel))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return paths
}

// lazyBundleHome is a PIG_HOME whose agent directory configures only the test-faux model.
func lazyBundleHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	agentDir := filepath.Join(home, "agent")
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	models := `{"providers":{"test-faux":{"baseUrl":"http://localhost:0","api":"test-faux","authHeader":false,"models":[{"id":"faux-1","name":"Test Faux","api":"test-faux","input":["text"],"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0},"contextWindow":128000,"maxTokens":4096}]}}}`
	if err := os.WriteFile(filepath.Join(agentDir, "models.json"), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// runLazyBundlePig runs the pig binary with the test-faux model in cwd under home and returns its stdout.
func runLazyBundlePig(t *testing.T, home, cwd string, args ...string) string {
	t.Helper()
	command := exec.CommandContext(testbudget.Context(t), buildPigBinaryForSignalTest(t), append([]string{"--model", "test-faux/faux-1", "--no-session"}, args...)...)
	command.Dir = cwd
	command.Env = append(os.Environ(), "PIG_HOME="+home, "PIG_CODING_AGENT_DIR="+filepath.Join(home, "agent"), "PI_CODING_AGENT_DIR=", "HOME="+home, "PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic")
	var stdout, stderr strings.Builder
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("pig %q: %v\nstderr:\n%s", args, err, stderr.String())
	}
	return stdout.String()
}

// A print run that calls no tool and loads no extension has no reader for the documentation bundle or the extension SDKs, so it writes
// neither: Pi writes no such files, and the run's output is the one the eager writes produced.
func TestPrintRunWithoutAReaderWritesNeitherBundle(t *testing.T) {
	t.Parallel()
	home := lazyBundleHome(t)
	stdout := runLazyBundlePig(t, home, t.TempDir(), "--print", "What is 20+22?")
	if stdout == "" {
		t.Fatal("the print run wrote no answer")
	}
	for _, dir := range []string{"docs", filepath.Join("state", "pigsdk")} {
		if _, err := os.Lstat(filepath.Join(home, dir)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("a print run with no tool call and no extension created %s (err %v); tree: %v", dir, err, fileTreeOf(t, home))
		}
	}
}

// tryLazyBundleBuild runs one production build with the given flags in a fresh project, counting the SDK stages; startup selects the startup
// build, which reports a stage failure on stderr, over a replacement build, which reports it as a diagnostic.
func tryLazyBundleBuild(t *testing.T, args []string, startup bool, stage func() error) (*cliBuild, int) {
	t.Helper()
	root := t.TempDir()
	cwd, agentDir := filepath.Join(root, "project"), filepath.Join(root, "agent")
	for _, dir := range []string{cwd, agentDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PIG_HOME", agentDir)
	t.Setenv("PIG_CODING_AGENT_DIR", agentDir)
	t.Setenv("PIG_TEST_FAUX", "1")
	flags := parseArgs(append([]string{"--model", "test-faux/faux-1", "--print"}, args...))
	settings := codingagent.NewSettingsManager(cwd, agentDir)
	stages := 0
	builder := &cliRuntimeBuilder{
		mode: processAppMode(flags), flags: flags, agentDir: agentDir, launchCWD: cwd,
		settingsManager: settings, settingsDiagnostics: codingagent.CollectSettingsDiagnostics(settings),
		startupUIOptions: startupUIOptions(flags, false, cwd, agentDir, settings),
		trustStore:       codingagent.NewProjectTrustStore(agentDir), trustByCWD: map[string]bool{},
		stageExtensionSDKs: func() error { stages++; return stage() },
	}
	build, err := builder.buildResources(t.Context(), cliBuildInput{CWD: cwd, Startup: startup})
	if err != nil {
		t.Fatalf("startup build failed: %v", err)
	}
	t.Cleanup(func() {
		if build.Host != nil {
			build.Host.Shutdown("test")
		}
		build.Services.Close()
	})
	// A second build of the same process stages nothing again.
	if second, err := builder.buildResources(t.Context(), cliBuildInput{CWD: cwd}); err == nil {
		if second.Host != nil {
			second.Host.Shutdown("test")
		}
		second.Services.Close()
	}
	return build, stages
}

// lazyBundleExtension writes a one-file extension whose load starts an extension process.
func lazyBundleExtension(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "noop.ts")
	if err := os.WriteFile(path, []byte("export default function () {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// A `!` command and an RPC bash command read files with no tool call before them, so interactive and RPC start write the documentation bundle.
func TestRPCStartWritesTheDocsBundle(t *testing.T) {
	t.Parallel()
	home := lazyBundleHome(t)
	runLazyBundlePig(t, home, t.TempDir(), "--mode", "rpc")
	if _, err := os.Stat(filepath.Join(pigdocs.DocsDir(home), "README.md")); err != nil {
		t.Fatalf("RPC start did not write the docs bundle: %v; tree: %v", err, fileTreeOf(t, home))
	}
}
