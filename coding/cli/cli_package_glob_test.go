package cli

import (
	"path/filepath"
	"runtime"
	"testing"

	sourceref "github.com/Pi-in-Go/PiG/coding/source"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/packagemanager"
)

// cliGlobThrowMessage is the SyntaxError Node's globSync throws for "prompts/[[:alpha:]]*,md": minimatch escapes the ",", and the u flag rejects the escape. Node globs case-insensitively on Windows and macOS.
func cliGlobThrowMessage() string {
	flags := "u"
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		flags = "iu"
	}
	return `Invalid regular expression: /^(?!\.)[\p{L}\p{Nl}][^/]*?\,md$/` + flags + `: Invalid escape`
}

// writeCLIGlobPackage writes a Package named eprobe at root with the given package.json fields, an extension, and members its globs can reach.
func writeCLIGlobPackage(t *testing.T, root, fields string) {
	t.Helper()
	writeResourceLoaderFixture(t, filepath.Join(root, "package.json"), `{"name":"eprobe","version":"1.0.0",`+fields+`}`)
	writeResourceLoaderFixture(t, filepath.Join(root, "extensions", "a.js"), "export default function() {}\n")
	writeResourceLoaderFixture(t, filepath.Join(root, "prompts", "a,md"), "x\n")
	writeResourceLoaderFixture(t, filepath.Join(root, "hooks", "a,json"), "{}\n")
}

// cliGlobPackageRoot is where an offline -e source's Package is installed: npm:eprobe in the temporary npm root, a git source in its temporary checkout.
func cliGlobPackageRoot(t *testing.T, agentDir, source string) string {
	t.Helper()
	ref, err := sourceref.Parse(source, sourceref.Options{Bare: sourceref.BareReject})
	if err != nil {
		t.Fatal(err)
	}
	if ref.Kind == sourceref.KindGit {
		root, err := packagemanager.TemporaryGitCheckoutPath(agentDir, ref)
		if err != nil {
			t.Fatal(err)
		}
		return root
	}
	tmp, err := packagemanager.TemporaryPackagePath(agentDir, "npm", "")
	if err != nil {
		t.Fatal(err)
	}
	return packagemanager.NpmPackagePath(tmp, ref)
}

const (
	cliThrowingPrompts = `"pi":{"extensions":["extensions/a.js"],"prompts":["prompts/[[:alpha:]]*,md"]}`
	cliGitSource       = "git:https://example.com/owner/eprobe"
)

// releaseCLIBuildAtCleanup shuts build's extension host down and closes its services before the test's temporary directories are removed (cleanups run last-in first-out, and the directories were made before the build). A build whose startup went on past a failed install runs the -e extension in a host process; the test context's end only starts killing that process, and Host.Shutdown is what waits until it has exited. Without the wait, RemoveAll of the agent directory failed with "The directory is not empty" on Windows in 80 of 80 runs.
func releaseCLIBuildAtCleanup(t *testing.T, build *cliBuild) {
	t.Helper()
	t.Cleanup(func() {
		if build.Host != nil {
			build.Host.Shutdown("test")
		}
		build.Services.Close()
	})
}

// newCLIGlobTestBuilder is the startup builder of a faux-model run with args in f's agent dir.
func newCLIGlobTestBuilder(t *testing.T, f packageProcessFixture, args ...string) *cliRuntimeBuilder {
	t.Helper()
	t.Setenv("PIG_TEST_FAUX", "1")
	flags := parseArgs(append([]string{"--model", "test-faux/faux-1"}, args...))
	return &cliRuntimeBuilder{
		mode: processAppMode(flags), flags: flags, agentDir: f.agent, launchCWD: f.cwd,
		settingsManager: f.settings, settingsDiagnostics: codingagent.CollectSettingsDiagnostics(f.settings),
		startupUIOptions: startupUIOptions(flags, false, f.cwd, f.agent, f.settings),
		trustStore:       codingagent.NewProjectTrustStore(f.agent), trustByCWD: map[string]bool{},
		stageExtensionSDKs: func() error { return nil },
	}
}
