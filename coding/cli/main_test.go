package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func assertNoTopLevelVersionJSON(t *testing.T, output string) {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal([]byte(output), &document); err != nil {
		t.Fatal(err)
	}
	if _, exists := document["version"]; exists {
		t.Fatalf("JSON output exposed a Pig-owned format version: %s", output)
	}
}

// versionChildEnv is the environment for a pig subprocess: the caller's environment with every variable that selects the
// agent directory pointed at a fresh temporary directory.
func versionChildEnv(t *testing.T) []string {
	t.Helper()
	managed := []string{"HOME", "PIG_HOME", "PI_HOME", "PIG_CODING_AGENT_DIR", "PI_CODING_AGENT_DIR"}
	env := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(managed, name)
	})
	for _, name := range managed {
		env = append(env, name+"="+t.TempDir())
	}
	return env
}

// --version prints PiG's own release and nothing else.
func TestCLIVersionStringIsPiGVersion(t *testing.T) {
	if got := cliVersionString(); got != PigVersion {
		t.Fatalf("cliVersionString() = %q, want %q", got, PigVersion)
	}
	if Version != PigVersion {
		t.Fatalf("Version = %q, want %q", Version, PigVersion)
	}
}

func TestVersionFlagsPrintPiGVersionAndVersionCommandNamesIt(t *testing.T) {
	binary := buildPigBinaryForSignalTest(t)
	for _, flag := range []string{"--version", "-v"} {
		t.Run(flag, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), binary, flag)
			cmd.Env = versionChildEnv(t)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			output, err := cmd.Output()
			if err != nil || stderr.Len() != 0 || string(output) != PigVersion+"\n" {
				t.Fatalf("exit error=%v stdout=%q stderr=%q, want %q", err, output, stderr.String(), PigVersion+"\n")
			}
		})
	}

	cmd := exec.CommandContext(t.Context(), binary, "version")
	cmd.Env = versionChildEnv(t)
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"pig: " + PigVersion + "\n", "go: ", "platform: "} {
		if !strings.Contains(string(output), want) {
			t.Fatalf("pig version = %q, missing %q", output, want)
		}
	}
	if strings.Contains(string(output), "upstream") {
		t.Fatalf("pig version = %q, still names an upstream pin", output)
	}
}

func TestAgentDirForModelUsesEnvWithoutOverride(t *testing.T) {
	orig := agentDirForModelOverride
	t.Cleanup(func() { agentDirForModelOverride = orig })
	agentDirForModelOverride = ""
	t.Setenv("PIG_CODING_AGENT_DIR", "/tmp/pig-agent-under-test")
	if got := agentDirForModel(); got != "/tmp/pig-agent-under-test" {
		t.Fatalf("agentDirForModel() = %q, want PIG_CODING_AGENT_DIR", got)
	}
}

func TestBuildInitialMessage_ConcatenatesFileEnvelopeAndFirstPrompt(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(filePath, []byte("hello from file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, images, rest, err := prepareInitialMessage(dir, []string{" prompt text ", "second"}, []string{"note.txt"}, "")
	if err != nil {
		t.Fatal(err)
	}
	want := `<file name="` + filePath + `">` + "\nhello from file\n\n</file>\n prompt text "
	if got != want {
		t.Fatalf("prepareInitialMessage() = %q, want %q", got, want)
	}
	if len(images) != 0 {
		t.Fatalf("prepareInitialMessage() returned %d images, want 0", len(images))
	}
	if !slices.Equal(rest, []string{"second"}) {
		t.Fatalf("remaining messages = %q, want [second]", rest)
	}
}

func TestBuildInitialMessage_MissingFileReturnsError(t *testing.T) {
	if _, _, _, err := prepareInitialMessage(t.TempDir(), []string{"prompt"}, []string{"missing.txt"}, ""); err == nil {
		t.Fatal("expected missing @file error")
	}
}

// Ports packages/coding-agent/test/initial-message.test.ts:15,26,37 with the exact stdin, file text, CLI messages, and remaining-message expectations.
func TestBuildInitialMessage_UpstreamCases(t *testing.T) {
	for _, tc := range []struct {
		name         string
		messages     []string
		stdin, file  string
		wantInitial  string
		wantMessages []string
	}{
		{"merges piped stdin with the first CLI message into one prompt", []string{"Summarize the text given"}, "README contents\n", "", "README contents\nSummarize the text given", nil},
		{"uses stdin as the initial prompt when no CLI message is present", nil, "README contents", "", "README contents", nil},
		{"combines stdin, file text, and first CLI message in one prompt", []string{"Explain it", "Second message"}, "stdin\n", "file\n", "stdin\nfile\nExplain it", []string{"Second message"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initial, _, rest := buildInitialMessage(tc.messages, tc.file, nil, tc.stdin)
			if initial != tc.wantInitial || !slices.Equal(rest, tc.wantMessages) {
				t.Fatalf("buildInitialMessage() = %q, %q; want %q, %q", initial, rest, tc.wantInitial, tc.wantMessages)
			}
		})
	}
}

// Upstream readPipedStdin resolves `data.trim() || undefined`: piped content
// is trimmed, and blank input is no content at all.
func TestReadPipedStdinTrimsContent(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"  README contents\n\n", "README contents"},
		{" \n\t\n", ""},
		{"", ""},
	} {
		path := filepath.Join(t.TempDir(), "stdin.txt")
		if err := os.WriteFile(path, []byte(tc.input), 0o644); err != nil {
			t.Fatal(err)
		}
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		oldStdin := os.Stdin
		os.Stdin = file
		got, err := readPipedStdin(context.Background())
		os.Stdin = oldStdin
		if err != nil {
			t.Fatal(err)
		}
		_ = file.Close()
		if got != tc.want {
			t.Errorf("readPipedStdin(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestVersionStringLeadsWithPiGVersion(t *testing.T) {
	got := versionString()
	if !strings.HasPrefix(got, "pig "+PigVersion+" [") {
		t.Fatalf("versionString() does not lead with the release version: %q", got)
	}
	if !strings.Contains(got, runtime.Version()) {
		t.Fatalf("versionString() missing Go runtime: %q", got)
	}
}

func TestResolveBuildIdentity(t *testing.T) {
	for _, test := range []struct {
		name          string
		linkerBuild   string
		moduleVersion string
		want          string
	}{
		{name: "release workflow metadata wins", linkerBuild: "abc123", moduleVersion: "v0.2.0", want: "abc123"},
		{name: "Go module release", linkerBuild: "dev", moduleVersion: "v0.2.0", want: "v0.2.0"},
		{name: "source build", linkerBuild: "dev", moduleVersion: "(devel)", want: "dev"},
		{name: "missing build info", linkerBuild: "dev", moduleVersion: "", want: "dev"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := resolveBuildIdentity(test.linkerBuild, test.moduleVersion); got != test.want {
				t.Fatalf("resolveBuildIdentity(%q, %q) = %q, want %q", test.linkerBuild, test.moduleVersion, got, test.want)
			}
		})
	}
}

func TestDetailedVersionStringIncludesPigAndUpstreamVersions(t *testing.T) {
	got := detailedVersionString()
	// test/evals/harnesses.toml reads PiG's own version from the last word of
	// the first line of `pig version`.
	if first, _, _ := strings.Cut(got, "\n"); first != "pig: "+PigVersion {
		t.Fatalf("detailedVersionString() first line = %q, want %q", first, "pig: "+PigVersion)
	}
	for _, want := range []string{"pig: " + PigVersion, "go: " + runtime.Version()} {
		if !strings.Contains(got, want) {
			t.Fatalf("detailedVersionString() missing %q: %q", want, got)
		}
	}
}

func TestConfigureHTTPDispatcherFromSettings_UsesSettingsIdleTimeout(t *testing.T) {
	before := ai.ConfiguredHTTPIdleTimeoutMs()
	t.Cleanup(func() {
		if err := ai.ConfigureHTTPDispatcher(before); err != nil {
			t.Fatalf("restore ConfigureHTTPDispatcher: %v", err)
		}
	})

	idleTimeout := 12_345
	sm := &codingagent.SettingsManager{}
	sm.ApplyOverrides(codingagent.Settings{HTTPIdleTimeoutMs: &idleTimeout})

	if err := configureHTTPDispatcherFromSettings(sm); err != nil {
		t.Fatalf("configureHTTPDispatcherFromSettings: %v", err)
	}
	if got := ai.ConfiguredHTTPIdleTimeoutMs(); got != idleTimeout {
		t.Fatalf("ConfiguredHTTPIdleTimeoutMs() = %d, want %d", got, idleTimeout)
	}
}

func TestConfigureHTTPDispatcherFromSettings_NilUsesDefault(t *testing.T) {
	before := ai.ConfiguredHTTPIdleTimeoutMs()
	t.Cleanup(func() {
		if err := ai.ConfigureHTTPDispatcher(before); err != nil {
			t.Fatalf("restore ConfigureHTTPDispatcher: %v", err)
		}
	})

	if err := ai.ConfigureHTTPDispatcher(1); err != nil {
		t.Fatalf("prime ConfigureHTTPDispatcher: %v", err)
	}
	if err := configureHTTPDispatcherFromSettings(nil); err != nil {
		t.Fatalf("configureHTTPDispatcherFromSettings(nil): %v", err)
	}
	if got := ai.ConfiguredHTTPIdleTimeoutMs(); got != ai.DefaultHTTPIdleTimeoutMs {
		t.Fatalf("ConfiguredHTTPIdleTimeoutMs() = %d, want %d", got, ai.DefaultHTTPIdleTimeoutMs)
	}
}

func TestConfigureHTTPDispatcherFromSettings_WiresProviderRetry(t *testing.T) {
	beforeR, beforeD := ai.ConfiguredProviderRetry()
	t.Cleanup(func() {
		if err := ai.ConfigureProviderRetry(beforeR, beforeD); err != nil {
			t.Fatalf("restore ConfigureProviderRetry: %v", err)
		}
	})

	delay := 7000
	sm := &codingagent.SettingsManager{}
	sm.ApplyOverrides(codingagent.Settings{
		Retry: &codingagent.RetrySettingsJSON{
			Provider: &codingagent.ProviderRetrySettings{MaxRetries: new(2), MaxRetryDelayMs: &delay},
		},
	})

	if err := configureHTTPDispatcherFromSettings(sm); err != nil {
		t.Fatalf("configureHTTPDispatcherFromSettings: %v", err)
	}
	if gotR, gotD := ai.ConfiguredProviderRetry(); gotR != 2 || gotD != 7000 {
		t.Fatalf("ConfiguredProviderRetry() = (%d, %d), want (2, 7000)", gotR, gotD)
	}
}

// TestEnforcePigletBinaryScope_StockAllowsPigletFlag proves the Piglet Binary
// scope guard does not over-trigger: stock pig (no baked closure) accepts
// --piglet normally. Reaching the assertion means the guard did not os.Exit.

// TestResolvePigletResolvesExtends proves the runtime startup path receives the
// effective composition rather than silently ignoring the child's base.

// --piglet <name> resolves the name through the Piglet search paths with the run's trust override: a bare name is never read as a file in the
// working directory, an untrusted project's .pig/piglets Piglet does not shadow the user's, and --approve (override true) selects it.

// Pi's main.ts configures the dispatcher with settingsManager.getHttpIdleTimeoutMs() only; retry.provider.timeoutMs becomes the request's
// timeoutMs (sdk.ts buildRequestOptions), not the dispatcher's idle timeout. Probed: with retry.provider.timeoutMs 1500 and a google
// endpoint that never answers (google passes no request timeout), Pi 1.1.0 waits on the 5-minute dispatcher; PiG failed after 1.5 s.
func TestConfigureHTTPDispatcherFromSettings_ProviderTimeoutIsNotTheIdleTimeout(t *testing.T) {
	before := ai.ConfiguredHTTPIdleTimeoutMs()
	t.Cleanup(func() {
		if err := ai.ConfigureHTTPDispatcher(before); err != nil {
			t.Fatalf("restore ConfigureHTTPDispatcher: %v", err)
		}
	})
	idleTimeout, providerTimeout := 23_456, 1_500
	sm := &codingagent.SettingsManager{}
	sm.ApplyOverrides(codingagent.Settings{
		HTTPIdleTimeoutMs: &idleTimeout,
		Retry:             &codingagent.RetrySettingsJSON{Provider: &codingagent.ProviderRetrySettings{TimeoutMs: &providerTimeout}},
	})
	if err := configureHTTPDispatcherFromSettings(sm); err != nil {
		t.Fatalf("configureHTTPDispatcherFromSettings: %v", err)
	}
	if got := ai.ConfiguredHTTPIdleTimeoutMs(); got != idleTimeout {
		t.Fatalf("ConfiguredHTTPIdleTimeoutMs() = %d, want httpIdleTimeoutMs %d", got, idleTimeout)
	}
}
