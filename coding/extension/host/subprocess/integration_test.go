package subprocess

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/inproc"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

const (
	envFixtureExtBin = "PIG_TEST_FIXTURE_EXT_BIN"
	envSDKFixtureBin = "PIG_TEST_SDK_FIXTURE_BIN"
)

func mustUsePrebuilt(t *testing.T, envKey string) (string, bool) {
	t.Helper()
	if p := os.Getenv(envKey); p != "" {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s=%q does not exist: %v", envKey, p, err)
		}
		return p, true
	}
	return "", false
}

func testExtensionBinaryPath(dir, name string) string {
	return filepath.Join(dir, name+strings.TrimPrefix(extensionArtifactName, "bin"))
}

// buildFixture returns the package-owned wire fixture, or the caller's prebuilt artifact.
func buildFixture(t *testing.T) string {
	t.Helper()
	testenv.RequireSubprocess(t, "go-fixture")
	if p, ok := mustUsePrebuilt(t, envFixtureExtBin); ok {
		return p
	}
	path, err := wireFixtureBinary.Do(t, func(ctx context.Context) (string, error) { return compileGoFixture(ctx, "fixture-ext") })
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// shortSockDir returns an isolated short socket directory path (macOS
// 104-byte Unix socket limit). Each test gets its own /tmp child: using a
// shared /tmp/pig-test directory made subprocess tests flaky under package
// parallelism because one package's cleanup could remove another package's
// live listener socket.
func shortSockDir(t *testing.T) string {
	t.Helper()
	parent := "/tmp"
	if runtime.GOOS == "windows" {
		parent = os.TempDir()
	}
	sockDir, err := os.MkdirTemp(parent, "pig-test-*")
	if err != nil {
		t.Fatalf("mkdir short socket dir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	t.Setenv("XDG_RUNTIME_DIR", sockDir)
	t.Setenv("TMPDIR", sockDir)
	t.Setenv("TMP", sockDir)
	t.Setenv("TEMP", sockDir)
	return sockDir
}

// newTestHost creates a Host rooted in a test directory.
func newTestHost(t *testing.T) *Host {
	t.Helper()
	h := NewHost(t.TempDir())
	return h
}

// Under heavy parallel execution (go test -p 12 ./... -count=3), CPU
// starvation makes fixed 2-5s deadlines flaky. This helper returns a
// minimum of minDur, scaled up if the test's own deadline is generous.
// For tests invoked with -timeout, the go test framework sets a deadline
// on the test context; we use that as a signal for available budget.
func testTimeout(t *testing.T, minDur time.Duration) time.Duration {
	t.Helper()
	// Under contention, subprocess IPC (Node startup + JSON-RPC) can be
	// 10-20x slower than uncontended. Scale the minimum by 5x to absorb
	// scheduler jitter without making tests unnecessarily slow in fast
	// environments. Node overlay startup (tsx transpile + a dynamic
	// @earendil-works/pi-coding-agent import) has been observed to need more
	// than 45s on a cold, memory-pressured CI container, so the floor here is
	// what keeps TSCustomOverlay and its siblings deterministic there.
	return max(minDur, 5*minDur)
}

// pollUntil spins until cond() returns true or timeout expires.
// Uses exponential backoff starting at 10ms to reduce CPU waste during
// contended parallel runs while still responding quickly in fast environments.
func pollUntil(t *testing.T, timeout time.Duration, msg string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	sleep := 10 * time.Millisecond
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("pollUntil timed out after %v: %s", timeout, msg)
		}
		time.Sleep(sleep)
		sleep = min(sleep*2, 200*time.Millisecond)
	}
}

// ── Gap 1: Runner integration ────────────────────────────────────────────────

// TestHost_Integration_RunnerToolsSurface proves the full chain:
// exact source → Host.Load → extension.Extension → inproc.Runner.Tools()
// contains the subprocess tool. This is 's primary acceptance criterion.
func TestHost_Integration_RunnerToolsSurface(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := buildFixture(t)
	shortSockDir(t)

	h := newTestHost(t)
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout(t, 15*time.Second))
	defer cancel()

	ext, err := h.Load(ctx, ExtConfig{Name: "fixture", Path: binPath, Enabled: true})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// Feed the extension into inproc.Runner: exactly what cmd/pig does.
	runner := inproc.NewRunner([]extension.Extension{*ext}, "/tmp")

	// Runner.Tools() must include the subprocess tool.
	tools := runner.Tools()
	found := false
	for _, tool := range tools {
		if tool.Definition.Name == "greet" {
			found = true
			if tool.Definition.Description != "Says hello" {
				t.Errorf("tool description = %q", tool.Definition.Description)
			}
			if tool.Definition.Execute == nil {
				t.Error("tool Execute is nil")
			}
			break
		}
	}
	if !found {
		names := make([]string, len(tools))
		for i, tool := range tools {
			names[i] = tool.Definition.Name
		}
		t.Fatalf("Runner.Tools() does not include 'greet'. Got: %v", names)
	}

	// Runner.Commands() must include the subprocess command.
	cmds := runner.Commands()
	cmdFound := false
	for _, cmd := range cmds {
		if cmd.Name == "hello" {
			cmdFound = true
			break
		}
	}
	if !cmdFound {
		t.Error("Runner.Commands() does not include 'hello'")
	}

	h.Shutdown("test done")
}

func TestHostLoadsSourceExtensionWithBrokenVCSMetadata(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("testdata", "fixture-ext", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/broken-vcs-extension\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), source, 0o644); err != nil {
		t.Fatal(err)
	}
	git := exec.Command("git", "init", "--quiet")
	git.Dir = root
	git.Env = withoutGitEnvironmentOverrides(os.Environ())
	if output, err := git.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, output)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "index"), []byte("broken index"), 0o644); err != nil {
		t.Fatal(err)
	}

	shortSockDir(t)
	host := NewHostWithConfigRoot(t.TempDir(), t.TempDir())
	defer host.Shutdown("test done")
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout(t, 15*time.Second))
	defer cancel()
	ext, err := host.Load(ctx, ExtConfig{Name: "fixture", Source: root, Enabled: true})
	if err != nil {
		t.Fatalf("Load source extension: %v", err)
	}
	if _, ok := ext.Tools["greet"]; !ok {
		t.Fatalf("loaded extension tools = %v, want greet", reflect.ValueOf(ext.Tools).MapKeys())
	}
}

// ── Gap 2: Graceful shutdown ─────────────────────────────────────────────────

// TestHost_Integration_GracefulShutdown proves the extension receives the
// shutdown message and exits cleanly (process exit code 0).
func TestHost_Integration_GracefulShutdown(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := buildFixture(t)
	shortSockDir(t)

	h := newTestHost(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	_, err := h.Load(ctx, ExtConfig{Name: "fixture", Path: binPath, Enabled: true})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// Get the managed ext to check its process.
	h.mu.Lock()
	me := h.exts["fixture"]
	h.mu.Unlock()

	if me == nil || me.proc == nil {
		t.Fatal("managed ext or process is nil")
	}

	// Shutdown sends shutdown message + closes.
	h.Shutdown("test done")

	// Wait for process to exit (it should have received shutdown and returned).
	proc := me.proc
	pollUntil(t, testTimeout(t, 3*time.Second),
		fmt.Sprintf("extension process (pid %d) did not exit after shutdown", proc.Pid),
		func() bool {
			return proc.Signal(os.Signal(nil)) != nil
		})
}

// ── Gap 4 & 5: Widget push + UI call through socket ──────────────────────────

// TestHost_Integration_WidgetPushAndUICall proves the full socket-level path:
// 1. Extension pushes widget_push → Host routes to UIBridge → PushProxy has lines
// 2. Extension calls ui.notify → Host routes to UIBridge → UIHandler.Notify called
// 3. Tool execution triggers both (fixture sends notify + widget_push during tool_call)
func TestHost_Integration_WidgetPushAndUICall(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := buildFixture(t)
	shortSockDir(t)

	// Track UI calls.
	var mu sync.Mutex
	var notifyCalls []string

	fakeUI := newTestUIContext()
	fakeUI.onNotify = func(msg, level string) {
		mu.Lock()
		notifyCalls = append(notifyCalls, msg+":"+level)
		mu.Unlock()
	}

	h := newTestHost(t)
	bridge := NewUIBridge(func() {})
	bridge.SetUIContext(fakeUI)
	h.SetUIBridge(bridge)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ext, err := h.Load(ctx, ExtConfig{Name: "fixture", Path: binPath, Enabled: true})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// The fixture pushes an initial widget_push("status", ["fixture: ready"])
	// during startup (after receiving ready). Give it time to arrive.
	pollUntil(t, testTimeout(t, 2*time.Second), "initial widget push did not arrive", func() bool {
		return bridge.GetWidget("fixture", "status") != nil
	})

	// Gap 4: Verify initial widget push arrived through the socket.
	proxy := bridge.GetWidget("fixture", "status")
	if proxy == nil {
		t.Fatal("initial widget push did not arrive: proxy is nil")
	}
	// A widget_push without a width is a string list widget, laid out as Pi's
	// Text(line, 1, 0) (interactive-mode.ts:2321-2336).
	lines := proxy.Render(80)
	if want := " fixture: ready" + strings.Repeat(" ", 80-1-len("fixture: ready")); len(lines) != 1 || lines[0] != want {
		t.Errorf("initial widget = %q, want [%q]", lines, want)
	}

	// Execute a tool: fixture sends ui.notify + widget_push + response.
	params := json.RawMessage(`{"name":"pig"}`)
	result, err := ext.Tools["greet"].Definition.Execute(ctx, "tc-1", params, nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	tr, ok := result, true
	if !ok {
		t.Fatalf("result type = %T, want agent.AgentToolResult", result)
	}
	if tr.Text() != "Hello, pig!" {
		t.Errorf("content = %q", tr.Text())
	}

	// Gap 5: Verify ui.notify was called through the socket.
	pollUntil(t, testTimeout(t, 2*time.Second), "notify was never called through socket", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(notifyCalls) > 0
	})
	mu.Lock()
	notifyCount := len(notifyCalls)
	var lastNotify string
	if notifyCount > 0 {
		lastNotify = notifyCalls[notifyCount-1]
	}
	mu.Unlock()

	if notifyCount == 0 {
		t.Error("ui.notify was never called: extension→host call did not arrive")
	} else if lastNotify != "Greeting pig:info" {
		t.Errorf("notify = %q, want %q", lastNotify, "Greeting pig:info")
	}

	// Verify widget was updated after tool execution.
	pollUntil(t, testTimeout(t, 2*time.Second), "widget not updated after tool execution", func() bool {
		// Pi replaces the component when a string list is set again.
		proxy := bridge.GetWidget("fixture", "status")
		if proxy == nil {
			return false
		}
		lines := proxy.Render(80)
		return len(lines) == 1 && lines[0] == " fixture: greeted pig"+strings.Repeat(" ", 80-1-len("fixture: greeted pig"))
	})

	h.Shutdown("test done")
}

func TestHostIntegrationPreservesGenericExtensionProvidedEdit(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the neutral subprocess fixture")
	}
	binPath := buildFixture(t)
	shortSockDir(t)
	host := newTestHost(t)
	host.SetUIBridge(NewUIBridge(func() {}))
	t.Cleanup(func() { host.Shutdown("test done") })
	ext, err := host.Load(t.Context(), ExtConfig{Name: "fixture", Path: binPath, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	registered, ok := ext.Tools["edit"]
	if !ok {
		t.Fatalf("generic extension tool edit was filtered from registration: %v", ext.Tools)
	}
	result, err := registered.Definition.Execute(t.Context(), "edit-call", json.RawMessage(`{"name":"neutral"}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	toolResult, ok := result, true
	if !ok || toolResult.Text() != "Hello, neutral!" {
		t.Fatalf("generic extension edit result = %#v", result)
	}
}

// ── Gap 1 revisited: Full tool dispatch roundtrip ────────────────────────────

// TestHost_Integration_SpawnAndRegister is the original integration test,
// kept for regression coverage. Tests spawn → register → tool execute → command
// → event → shutdown.
func TestHost_Integration_SpawnAndRegister(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := buildFixture(t)
	shortSockDir(t)

	h := newTestHost(t)
	// Wire UIBridge so widget pushes don't get dropped.
	bridge := NewUIBridge(func() {})
	h.SetUIBridge(bridge)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ext, err := h.Load(ctx, ExtConfig{Name: "fixture", Path: binPath, Enabled: true})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if ext == nil {
		t.Fatal("ext is nil")
		return
	}

	// Check tools.
	greet, ok := ext.Tools["greet"]
	if !ok {
		t.Fatal("missing 'greet' tool")
	}
	if greet.Definition.Name != "greet" {
		t.Errorf("tool name = %q", greet.Definition.Name)
	}
	if greet.Definition.Description != "Says hello" {
		t.Errorf("tool description = %q", greet.Definition.Description)
	}
	if greet.Definition.Execute == nil {
		t.Fatal("tool Execute is nil")
	}

	// Check commands.
	helloCmd, ok := ext.Commands["hello"]
	if !ok {
		t.Fatal("missing 'hello' command")
	}
	if helloCmd.Description != "Greet from extension" {
		t.Errorf("command description = %q", helloCmd.Description)
	}

	// Check handlers.
	if len(ext.Handlers["session_start"]) != 1 {
		t.Errorf("session_start handlers = %d, want 1", len(ext.Handlers["session_start"]))
	}

	// Execute the tool.
	params := json.RawMessage(`{"name":"pig"}`)
	result, err := greet.Definition.Execute(ctx, "tc-1", params, nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	tr, ok := result, true
	if !ok {
		t.Fatalf("result type = %T, want agent.AgentToolResult", result)
	}
	if tr.Text() != "Hello, pig!" {
		t.Errorf("content = %q, want %q", tr.Text(), "Hello, pig!")
	}

	// Execute the command.
	if helloCmd.Handler != nil {
		err = helloCmd.Handler(ctx, "test args")
		if err != nil {
			t.Fatalf("command handler: %v", err)
		}
	}

	// Dispatch an event.
	if len(ext.Handlers["session_start"]) > 0 {
		handler := ext.Handlers["session_start"][0]
		_, err := handler(map[string]any{"reason": "startup"})
		if err != nil {
			t.Fatalf("session_start handler: %v", err)
		}
	}

	h.Shutdown("test done")
}

// ── Helpers ──────────────────────────────────────────────────────────────────

// findModuleRoot walks up from cwd to find the go.mod file.
func findModuleRoot(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find go.mod")
		}
		dir = parent
	}
}

// testUIContext implements extension.UIContext for testing by embedding the
// noop and overriding Notify and SetStatus with callback hooks.
type testUIContext struct {
	extension.UIContext // embed NoopUIContext
	onNotify            func(msg, level string)
	onSetWorkingVisible func(visible bool)
	onStatus            func(key, text string)

	// terminalInput captures the raw-input handler the bridge registers, so a
	// test can feed keystrokes through the real host→extension path.
	terminalInputMu sync.Mutex
	terminalInput   extension.RemoteTerminalInputHandler

	// stateMu guards the UI-state fields below. An extension's handleIncoming
	// dispatches each host call on its own goroutine, so these setters can run
	// concurrently: mirroring the real specialLinesComponent, which is mutex
	// guarded. Tests read a locked snapshot via uiSnapshot.
	stateMu               sync.Mutex
	workingIndicators     []any
	hiddenLabels          []string
	footerCleared         bool
	headerCleared         bool
	editorCleared         bool
	footerLines           []string
	headerLines           []string
	editorLines           []string
	remoteEditor          extension.RemoteEditor
	autocompleteMu        sync.Mutex
	autocompleteSource    *extension.AutocompleteProvider
	autocompleteFactories []extension.AutocompleteProviderFactory
	allThemes             []extension.ThemeMeta
	themeByName           map[string]extension.Theme

	uiStateMu     sync.Mutex
	editorText    string
	toolsExpanded bool

	overlayMu     sync.Mutex
	overlayHandle *testOverlayHandle
	overlayHost   extension.RemoteOverlayHost
	overlayOpts   extension.RemoteOverlayOptions
	overlayOpenCh chan struct{}
}

func newTestUIContext() *testUIContext {
	return &testUIContext{UIContext: extension.NoopUIContext, overlayOpenCh: make(chan struct{}, 1)}
}

func (h *testUIContext) OnRemoteTerminalInput(_ string, handler extension.RemoteTerminalInputHandler) func() {
	h.terminalInputMu.Lock()
	h.terminalInput = handler
	h.terminalInputMu.Unlock()
	return func() {
		h.terminalInputMu.Lock()
		h.terminalInput = nil
		h.terminalInputMu.Unlock()
	}
}

// sendTerminalInput feeds one chunk to the registered handler, reporting
// whether an extension consumed it. ok is false when nothing is subscribed.
func (h *testUIContext) sendTerminalInput(data string) (consumed, ok bool) {
	h.terminalInputMu.Lock()
	handler := h.terminalInput
	h.terminalInputMu.Unlock()
	if handler == nil {
		return false, false
	}
	return handler(context.Background(), data).Consume, true
}

func (h *testUIContext) Notify(msg, level string) {
	if h.onNotify != nil {
		h.onNotify(msg, level)
	}
}

func (h *testUIContext) SetStatus(key, text string) {
	if h.onStatus != nil {
		h.onStatus(key, text)
	}
}

func (h *testUIContext) SetWorkingIndicator(opts extension.WorkingIndicatorOptions) {
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	h.workingIndicators = append(h.workingIndicators, opts)
}

func (h *testUIContext) SetHiddenThinkingLabel(label string) {
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	h.hiddenLabels = append(h.hiddenLabels, label)
}

func (h *testUIContext) SetFooter(build extension.FooterFactory) {
	factory := frameOf(build, 3)
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	if frame, ok := factory.(extension.WidthLines); ok {
		factory = frame.Lines
	}
	if lines, ok := factory.([]string); ok {
		h.footerLines = append([]string(nil), lines...)
		return
	}
	if factory == nil {
		h.footerCleared = true
	}
}

func (h *testUIContext) SetHeader(build extension.HeaderFactory) {
	factory := frameOf(build, 2)
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	if frame, ok := factory.(extension.WidthLines); ok {
		factory = frame.Lines
	}
	if lines, ok := factory.([]string); ok {
		h.headerLines = append([]string(nil), lines...)
		return
	}
	if factory == nil {
		h.headerCleared = true
	}
}
func (h *testUIContext) SetLogin(extension.LoginDefinition) error { return nil }

func (h *testUIContext) SetEditorComponent(factory extension.EditorFactory) {
	editor := remoteEditorOfFactory(factory)
	h.stateMu.Lock()
	h.editorCleared = factory == nil
	h.remoteEditor = editor
	h.stateMu.Unlock()
	if editor != nil {
		editor.Bind(&testEditorHost{ui: h})
		editor.Configure(extension.RemoteEditorConfig{Focused: true})
		editor.SetText("")
	}
}

type testEditorHost struct {
	extension.RemoteEditorHost
	ui *testUIContext
}

func (h *testEditorHost) EditorFrame(lines []string, _ int, _ bool) {
	h.ui.stateMu.Lock()
	h.ui.editorLines = append([]string(nil), lines...)
	h.ui.stateMu.Unlock()
}
func (h *testEditorHost) EditorChanged(text, _ string) {
	h.ui.uiStateMu.Lock()
	h.ui.editorText = text
	h.ui.uiStateMu.Unlock()
}
func (h *testEditorHost) EditorInputDone() {}
func (h *testEditorHost) EditorClosed()    {}

// uiStateSnapshot is a lock-free copy of testUIContext's concurrently-mutated
// UI state, for tests to assert against without racing the dispatch goroutines.
type uiStateSnapshot struct {
	workingIndicators int
	hiddenLabels      []string
	footerCleared     bool
	headerCleared     bool
	editorCleared     bool
	footerLines       []string
	headerLines       []string
	editorLines       []string
	remoteEditor      extension.RemoteEditor
}

func (h *testUIContext) uiSnapshot() uiStateSnapshot {
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	return uiStateSnapshot{
		workingIndicators: len(h.workingIndicators),
		hiddenLabels:      append([]string(nil), h.hiddenLabels...),
		footerCleared:     h.footerCleared,
		headerCleared:     h.headerCleared,
		editorCleared:     h.editorCleared,
		footerLines:       append([]string(nil), h.footerLines...),
		headerLines:       append([]string(nil), h.headerLines...),
		editorLines:       append([]string(nil), h.editorLines...),
		remoteEditor:      h.remoteEditor,
	}
}

func (h *testUIContext) GetAllThemes() []extension.ThemeMeta { return h.allThemes }
func (h *testUIContext) SetWorkingVisible(visible bool) {
	if h.onSetWorkingVisible != nil {
		h.onSetWorkingVisible(visible)
	}
}
func (h *testUIContext) GetEditorText() string {
	h.uiStateMu.Lock()
	defer h.uiStateMu.Unlock()
	return h.editorText
}
func (h *testUIContext) GetToolsExpanded() bool {
	h.uiStateMu.Lock()
	defer h.uiStateMu.Unlock()
	return h.toolsExpanded
}
func (h *testUIContext) setUIState(text string, expanded bool) {
	h.uiStateMu.Lock()
	defer h.uiStateMu.Unlock()
	h.editorText, h.toolsExpanded = text, expanded
}

func (h *testUIContext) GetTheme(name string) (extension.Theme, error) {
	if h.themeByName == nil {
		return nil, nil
	}
	return h.themeByName[name], nil
}

// testOverlayHandle is the handle returned by testUIContext.RunRemoteOverlay.
// It records pushed lines and unblocks the originating call when Close is
// invoked.
type testOverlayHandle struct {
	mu      sync.Mutex
	lines   []string
	updates int
	result  any
	closed  chan struct{}
	// retired is closed by Retire; retireOnce makes a second Retire a no-op.
	retired    chan struct{}
	retireOnce sync.Once
}

func newTestOverlayHandle() *testOverlayHandle {
	return &testOverlayHandle{closed: make(chan struct{}), retired: make(chan struct{})}
}

func (h *testOverlayHandle) UpdateLines(lines []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lines = append([]string(nil), lines...)
	h.updates++
}

func (h *testOverlayHandle) Close(result any) {
	h.mu.Lock()
	if h.result == nil {
		h.result = result
	}
	select {
	case <-h.closed:
	default:
		close(h.closed)
	}
	h.mu.Unlock()
}

func (h *testOverlayHandle) Lines() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, len(h.lines))
	copy(out, h.lines)
	return out
}

func (h *testOverlayHandle) Done() <-chan struct{} { return h.closed }

// Retire records that the overlay was taken off the screen and leaves the originating call blocked, as the interactive UI's overlay does
// (extension.RemoteOverlayRetirer).
func (h *testOverlayHandle) Retire() {
	h.retireOnce.Do(func() { close(h.retired) })
}

// Retired is closed once the overlay was retired.
func (h *testOverlayHandle) Retired() <-chan struct{} { return h.retired }

func (h *testOverlayHandle) UpdateCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.updates
}

// RunRemoteOverlay records the handle/host and blocks until the host signals
// close. Mirrors the real ExtUIContext.RunRemoteOverlay contract in a way
// that lets tests drive the protocol without a real TTY.
func (h *testUIContext) AddAutocompleteProvider(factory extension.AutocompleteProviderFactory) error {
	h.autocompleteMu.Lock()
	defer h.autocompleteMu.Unlock()
	h.autocompleteFactories = append(h.autocompleteFactories, factory)
	provider := &extension.AutocompleteProvider{
		GetSuggestions: func(context.Context, []string, int, int, bool) (*extension.AutocompleteSuggestions, error) {
			return nil, nil
		},
		ApplyCompletion: func(_ context.Context, lines []string, line, col int, _ extension.AutocompleteItem, _ string) (extension.AutocompleteCompletion, error) {
			return extension.AutocompleteCompletion{Lines: lines, CursorLine: line, CursorCol: col}, nil
		},
	}
	for _, factory := range h.autocompleteFactories {
		var err error
		provider, err = factory(context.Background(), provider)
		if err != nil {
			return err
		}
	}
	h.autocompleteSource = provider
	return nil
}

func (h *testUIContext) AutocompleteProvider(context.Context) (*extension.AutocompleteProvider, error) {
	h.autocompleteMu.Lock()
	defer h.autocompleteMu.Unlock()
	if h.autocompleteSource != nil {
		return h.autocompleteSource, nil
	}
	return testAutocompleteBase(), nil
}

func testAutocompleteBase() *extension.AutocompleteProvider {
	return &extension.AutocompleteProvider{
		GetSuggestions: func(context.Context, []string, int, int, bool) (*extension.AutocompleteSuggestions, error) {
			return nil, nil
		},
		ApplyCompletion: func(_ context.Context, lines []string, line, col int, _ extension.AutocompleteItem, _ string) (extension.AutocompleteCompletion, error) {
			return extension.AutocompleteCompletion{Lines: lines, CursorLine: line, CursorCol: col}, nil
		},
	}
}

func (h *testUIContext) autocompleteProvider() *extension.AutocompleteProvider {
	h.autocompleteMu.Lock()
	defer h.autocompleteMu.Unlock()
	return h.autocompleteSource
}

func (h *testUIContext) RunRemoteOverlay(opts extension.RemoteOverlayOptions, host extension.RemoteOverlayHost, onHandle func(extension.RemoteOverlayHandle)) (any, bool) {
	handle := newTestOverlayHandle()
	if onHandle != nil {
		onHandle(handle)
	}
	h.overlayMu.Lock()
	h.overlayOpts = opts
	h.overlayHandle = handle
	h.overlayHost = host
	h.overlayMu.Unlock()
	select {
	case h.overlayOpenCh <- struct{}{}:
	default:
	}
	<-handle.closed
	handle.mu.Lock()
	res := handle.result
	handle.mu.Unlock()
	return res, true
}

func (h *testUIContext) awaitOverlay(t *testing.T, timeout time.Duration) (*testOverlayHandle, extension.RemoteOverlayHost) {
	t.Helper()
	select {
	case <-h.overlayOpenCh:
	case <-time.After(timeout):
		t.Fatalf("timed out waiting for ui.custom overlay open")
	}
	h.overlayMu.Lock()
	defer h.overlayMu.Unlock()
	return h.overlayHandle, h.overlayHost
}

// ── Gap 3: Crash supervisor integration ──────────────────────────────────────

// TestHost_Integration_CrashDetection proves that when a subprocess extension
// exits unexpectedly, the Host detects the crash and invokes the supervisor's
// crash recording (exponential backoff / circuit breaker).
func TestHost_Integration_CrashDetection(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Build the crashing fixture.
	modRoot := findModuleRoot(t)
	tmpDir := t.TempDir()
	binPath := testExtensionBinaryPath(tmpDir, "crash-ext")

	cmd := exec.Command("go", "build", "-o", binPath,
		"./coding/extension/host/subprocess/testdata/crash-ext/")
	cmd.Dir = modRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build crash fixture: %v\n%s", err, out)
	}

	shortSockDir(t)

	h := newTestHost(t)

	// Track crash notifications.
	var crashMu sync.Mutex
	var crashes []struct {
		name     string
		delay    time.Duration
		disabled bool
		reason   string
	}
	h.SetCrashHandler(func(name string, delay time.Duration, disabled bool, reason string) {
		crashMu.Lock()
		crashes = append(crashes, struct {
			name     string
			delay    time.Duration
			disabled bool
			reason   string
		}{name, delay, disabled, reason})
		crashMu.Unlock()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	_, err = h.Load(ctx, ExtConfig{
		Name:    "crash",
		Path:    binPath,
		Enabled: true,
		SupervisorConfig: SupervisorConfig{
			MaxCrashes:    3,
			CrashWindow:   60 * time.Second,
			InitialDelay:  50 * time.Millisecond,
			MaxDelay:      500 * time.Millisecond,
			BackoffFactor: 2.0,
		},
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// The crash-ext exits immediately after register+ready. Wait for crash detection.
	pollUntil(t, testTimeout(t, 5*time.Second), "crash was not detected: onCrash callback never called", func() bool {
		crashMu.Lock()
		defer crashMu.Unlock()
		return len(crashes) > 0
	})

	c := crashes[0]
	if c.name != "crash" {
		t.Errorf("crash name = %q, want %q", c.name, "crash")
	}
	if c.disabled {
		t.Error("should not be disabled after 1 crash (threshold is 3)")
	}
	if c.delay < 50*time.Millisecond {
		t.Errorf("delay = %v, want >= 50ms", c.delay)
	}
}

// TestHost_Integration_AutoRestartAfterCrash proves that a crashed extension is
// relaunched by the supervisor rather than staying dead until /reload. The
// crash-ext fixture exits immediately after register+ready; without automatic
// restart the host would record exactly one crash and never relaunch. With
// restart wired, the fixture is relaunched and re-crashes until the circuit
// breaker trips, so we observe multiple crashes ending in a disabled notice.
func TestHost_Integration_AutoRestartAfterCrash(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	modRoot := findModuleRoot(t)
	tmpDir := t.TempDir()
	binPath := testExtensionBinaryPath(tmpDir, "crash-ext")
	cmd := exec.Command("go", "build", "-o", binPath,
		"./coding/extension/host/subprocess/testdata/crash-ext/")
	cmd.Dir = modRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build crash fixture: %v\n%s", err, out)
	}

	shortSockDir(t)
	h := newTestHost(t)

	var crashMu sync.Mutex
	var crashCount int
	var disabled bool
	h.SetCrashHandler(func(name string, delay time.Duration, isDisabled bool, reason string) {
		crashMu.Lock()
		crashCount++
		if isDisabled {
			disabled = true
		}
		crashMu.Unlock()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	_, err := h.Load(ctx, ExtConfig{
		Name:    "crash",
		Path:    binPath,
		Enabled: true,
		SupervisorConfig: SupervisorConfig{
			MaxCrashes:    3,
			CrashWindow:   60 * time.Second,
			InitialDelay:  20 * time.Millisecond,
			MaxDelay:      100 * time.Millisecond,
			BackoffFactor: 2.0,
		},
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// A single crash means no relaunch happened; wait for the breaker to trip,
	// which requires the fixture to be relaunched and re-crash MaxCrashes times.
	pollUntil(t, testTimeout(t, 8*time.Second), "crashed extension was not relaunched (circuit breaker never tripped)", func() bool {
		crashMu.Lock()
		defer crashMu.Unlock()
		return disabled
	})

	crashMu.Lock()
	got := crashCount
	crashMu.Unlock()
	if got < 2 {
		t.Fatalf("crashCount = %d, want >= 2 (relaunch must produce repeat crashes)", got)
	}
}

// TestHost_Integration_GracefulShutdownNoCrash proves that a graceful shutdown
// does NOT trigger the crash supervisor. This is a regression test for the bug
// where Host.Shutdown → extension exits → handleIncoming records a crash.
func TestHost_Integration_GracefulShutdownNoCrash(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := buildFixture(t)
	shortSockDir(t)

	h := newTestHost(t)
	bridge := NewUIBridge(func() {})
	h.SetUIBridge(bridge)

	var crashMu sync.Mutex
	var crashCount int
	h.SetCrashHandler(func(name string, delay time.Duration, disabled bool, reason string) {
		crashMu.Lock()
		crashCount++
		crashMu.Unlock()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	_, err := h.Load(ctx, ExtConfig{Name: "fixture", Path: binPath, Enabled: true})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// Graceful shutdown.
	h.Shutdown("quit")

	// Wait for handleIncoming to process the closure: assert no crash recorded.
	pollUntil(t, testTimeout(t, 2*time.Second), "graceful shutdown did not complete", func() bool {
		// The incoming handler must have returned (closed the conn).
		// Just give it enough time for the async shutdown path.
		time.Sleep(50 * time.Millisecond)
		return true // non-polling: just need the grace period
	})

	crashMu.Lock()
	if crashCount > 0 {
		t.Errorf("graceful shutdown recorded %d crash(es): should be 0", crashCount)
	}
	crashMu.Unlock()
}

// ── SDK wire format behavioral tests ─────────────────────────────────────────
//
// These tests exercise the REAL Go SDK (extensions/sdk/) through the Host,
// proving the wire format round-trip works end-to-end. The fixture-ext tests
// above use hand-rolled JSON that matches host format by construction.
// These SDK tests catch mismatches like schema→parameters or []string→[]struct
// that only surface when the SDK serializes differently from the host.

// buildSDKFixture returns the package-owned SDK fixture, or the caller's prebuilt artifact.
func buildSDKFixture(t *testing.T) string {
	t.Helper()
	testenv.RequireSubprocess(t, "go-sdk-fixture")
	if p, ok := mustUsePrebuilt(t, envSDKFixtureBin); ok {
		return p
	}
	path, err := sdkFixtureBinary.Do(t, func(ctx context.Context) (string, error) { return compileGoFixture(ctx, "sdk-fixture", "GOWORK=off") })
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// TestHost_Integration_SDKRegister proves an extension built with the Go SDK
// registers successfully through the Host. This is the behavioral test that
// would have caught the schema→parameters wire format mismatch.
func TestHost_Integration_SDKRegister(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := buildSDKFixture(t)
	shortSockDir(t)

	h := newTestHost(t)
	defer h.Shutdown("test done")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ext, err := h.Load(ctx, ExtConfig{Name: "sdk-fixture", Path: binPath, Enabled: true})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// Verify tools registered with correct field mapping.
	echoTool, ok := ext.Tools["echo"]
	if !ok {
		names := make([]string, 0, len(ext.Tools))
		for name := range ext.Tools {
			names = append(names, name)
		}
		t.Fatalf("SDK extension missing 'echo' tool. Got: %v", names)
	}
	if echoTool.Definition.Description != "Echo back the input" {
		t.Errorf("tool description = %q, want %q", echoTool.Definition.Description, "Echo back the input")
	}
	if echoTool.Definition.Execute == nil {
		t.Error("tool Execute func is nil")
	}
	// Parameters (not Schema) must be non-nil: this is the exact field
	// that was mismatched (SDK sent "schema", host expected "parameters").
	if echoTool.Definition.Parameters == nil {
		t.Error("tool Parameters is nil: SDK→Host field mapping broken")
	}

	// Verify commands registered.
	pingCmd, ok := ext.Commands["ping"]
	if !ok {
		t.Fatal("SDK extension missing 'ping' command")
	}
	if pingCmd.Handler == nil {
		t.Error("command Handler is nil")
	}

	// Verify event handlers registered (was []string, must be []HandlerDecl).
	if len(ext.Handlers["session_start"]) == 0 {
		t.Error("SDK extension missing session_start handler: handler format mismatch?")
	}
}

// TestHost_Integration_SDKToolExecution proves a tool registered via the SDK
// can be invoked through the Host and returns a correct result.
func TestHost_Integration_SDKToolExecution(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := buildSDKFixture(t)
	shortSockDir(t)

	h := newTestHost(t)
	defer h.Shutdown("test done")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ext, err := h.Load(ctx, ExtConfig{Name: "sdk-fixture", Path: binPath, Enabled: true})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	echoTool, ok := ext.Tools["echo"]
	if !ok {
		t.Fatal("missing echo tool")
	}

	result, err := echoTool.Definition.Execute(ctx, "tc-1",
		json.RawMessage(`{"text":"hello"}`), nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(result.Content) == 0 {
		t.Fatal("result has no content")
	}
}

// TestHost_Integration_SDKUIParityMethods exercises the SDK UI wrappers
// through the real subprocess host bridge.
func TestHost_Integration_SDKUIParityMethods(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := buildSDKFixture(t)
	shortSockDir(t)

	var notifications []string
	fakeUI := newTestUIContext()
	fakeUI.onNotify = func(msg, level string) {
		notifications = append(notifications, msg)
	}
	fakeUI.allThemes = []extension.ThemeMeta{{Name: "dark", Path: "/tmp/dark.json"}}
	fakeUI.themeByName = map[string]extension.Theme{"dark": "dark-json"}

	h := newTestHost(t)
	bridge := NewUIBridge(func() {})
	bridge.SetUIContext(fakeUI)
	h.SetUIBridge(bridge)
	defer h.Shutdown("test done")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ext, err := h.Load(ctx, ExtConfig{Name: "sdk-fixture", Path: binPath, Enabled: true})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	cmd, ok := ext.Commands["ui-probe"]
	if !ok {
		t.Fatal("SDK extension missing ui-probe command")
	}
	if err := cmd.Handler(context.Background(), ""); err != nil {
		t.Fatalf("ui-probe: %v", err)
	}

	uiState := fakeUI.uiSnapshot()
	if uiState.workingIndicators != 1 {
		t.Fatalf("working indicator calls = %d, want 1", uiState.workingIndicators)
	}
	if len(uiState.hiddenLabels) != 1 || uiState.hiddenLabels[0] != "hidden-thoughts" {
		t.Fatalf("hidden labels = %v", uiState.hiddenLabels)
	}
	if !uiState.footerCleared || !uiState.headerCleared || !uiState.editorCleared {
		t.Fatalf("clear flags footer=%v header=%v editor=%v", uiState.footerCleared, uiState.headerCleared, uiState.editorCleared)
	}

	proxy := bridge.GetWidget("sdk-fixture", "status")
	if proxy == nil {
		t.Fatal("sdk ui-probe widget missing")
	}
	// A string list is content the host lays out with Pi's Text(line, 1, 0)
	// (interactive-mode.ts:2321-2336): one column of padding either side.
	lines := proxy.Render(80)
	if want := " sdk-fixture: ui-probe" + strings.Repeat(" ", 80-1-len("sdk-fixture: ui-probe")); len(lines) != 1 || lines[0] != want {
		t.Fatalf("widget lines = %q, want [%q]", lines, want)
	}
	proxy = bridge.GetWidget("sdk-fixture", "status-call")
	if proxy == nil {
		t.Fatal("sdk ui-probe call-path widget missing")
	}
	lines = proxy.Render(80)
	if want := " sdk-fixture: ui-probe call" + strings.Repeat(" ", 80-1-len("sdk-fixture: ui-probe call")); len(lines) != 1 || lines[0] != want {
		t.Fatalf("call-path widget lines = %q", lines)
	}

	if len(notifications) == 0 {
		t.Fatal("expected summary notification from ui-probe")
	}
	var summary struct {
		ThemesCount int    `json:"themesCount"`
		Theme       string `json:"theme"`
		ThemeErr    string `json:"themeErr"`
		CustomErr   string `json:"customErr"`
		AutoErr     string `json:"autoErr"`
		TermErr     string `json:"termErr"`
	}
	if err := json.Unmarshal([]byte(notifications[len(notifications)-1]), &summary); err != nil {
		t.Fatalf("summary notify json: %v\nraw=%q", err, notifications[len(notifications)-1])
	}
	if summary.ThemesCount != 1 || summary.Theme != "dark-json" || summary.ThemeErr != "" {
		t.Fatalf("summary theme payload = %+v", summary)
	}
	if !strings.Contains(summary.CustomErr, "unsupported") {
		t.Fatalf("customErr = %q, want unsupported (SDK no-key path)", summary.CustomErr)
	}
	if !strings.Contains(summary.AutoErr, "factory is missing") {
		t.Fatalf("autoErr = %q, want invalid factory rejection", summary.AutoErr)
	}
	// onTerminalInput is implemented for subprocess extensions: the host asks
	// the extension whether to consume each chunk, bounded so a slow extension
	// cannot stall the input loop. It previously returned "unsupported", and
	// this assertion pinned that stub.
	if summary.TermErr != "" {
		t.Fatalf("termErr = %q, want a successful subscription", summary.TermErr)
	}

	// Drive real keystrokes through the host→extension round trip. The fixture
	// consumes the sentinel only, so this proves both directions of the verdict
	// across the subprocess boundary rather than just that subscribing worked.
	consumed, ok := fakeUI.sendTerminalInput("\x1b[99~")
	if !ok {
		t.Fatal("extension subscribed but the host registered no input handler")
	}
	if !consumed {
		t.Error("sentinel chunk was not consumed by the subscribed extension")
	}
	if consumed, _ := fakeUI.sendTerminalInput("a"); consumed {
		t.Error("ordinary keystroke was consumed; the editor would never see it")
	}
}

func TestHost_Integration_SDKFocusedComponentOwnsInputUntilCompletion(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := buildSDKFixture(t)
	shortSockDir(t)
	fakeUI := newTestUIContext()
	notified := make(chan string, 1)
	fakeUI.onNotify = func(message, _ string) { notified <- message }

	h := newTestHost(t)
	bridge := NewUIBridge(func() {})
	bridge.SetUIContext(fakeUI)
	h.SetUIBridge(bridge)
	defer h.Shutdown("test done")

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ext, err := h.Load(ctx, ExtConfig{Name: "sdk-fixture", Path: binPath, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	cmd := ext.Commands["focused-probe"]
	commandDone := make(chan error, 1)
	go func() { commandDone <- cmd.Handler(context.Background(), "") }()

	handle, input := fakeUI.awaitOverlay(t, 5*time.Second)
	deadline := time.Now().Add(5 * time.Second)
	for {
		lines := handle.Lines()
		if len(lines) == 4 && strings.HasPrefix(lines[0], "focused width=") && lines[1] == "> alpha" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("initial focused lines = %v", lines)
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.NotifyWidth(91)
	deadline = time.Now().Add(5 * time.Second)
	for {
		lines := handle.Lines()
		if len(lines) == 4 && lines[0] == "focused width=91" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("resized focused lines = %v", lines)
		}
		time.Sleep(10 * time.Millisecond)
	}
	updates := handle.UpdateCount()
	h.NotifyWidth(91)
	time.Sleep(100 * time.Millisecond)
	if got := handle.UpdateCount(); got != updates {
		t.Fatalf("unchanged resize published another frame: before=%d after=%d", updates, got)
	}
	input.OnInput("\x1b[6~")
	deadline = time.Now().Add(5 * time.Second)
	for {
		lines := handle.Lines()
		if len(lines) == 4 && lines[3] == "> gamma" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("updated focused lines = %v", lines)
		}
		time.Sleep(10 * time.Millisecond)
	}
	input.OnInput("\r")

	select {
	case err := <-commandDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("focused component command did not complete")
	}
	select {
	case message := <-notified:
		if message != "focused=gamma disposed=true" {
			t.Fatalf("notification = %q", message)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("focused component did not notify its result")
	}

	errorDone := make(chan error, 1)
	go func() { errorDone <- cmd.Handler(context.Background(), "") }()
	errorHandle, errorInput := fakeUI.awaitOverlay(t, 5*time.Second)
	errorInput.OnInput("e")
	select {
	case <-errorHandle.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("focused component error did not close overlay")
	}
	select {
	case err := <-errorDone:
		if err == nil || !strings.Contains(err.Error(), "focused input failed") {
			t.Fatalf("focused input error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("focused component error did not return to command")
	}

	encodeDone := make(chan error, 1)
	go func() { encodeDone <- cmd.Handler(context.Background(), "") }()
	encodeHandle, encodeInput := fakeUI.awaitOverlay(t, 5*time.Second)
	encodeInput.OnInput("j")
	select {
	case <-encodeHandle.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("invalid focused result did not close overlay")
	}
	select {
	case err := <-encodeDone:
		if err == nil || !strings.Contains(err.Error(), "encode focused result") {
			t.Fatalf("invalid focused result error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("invalid focused result did not return to command")
	}
}

// tsFixtureAllTools and tsFixtureCommands are what the host reports to the TS
// fixture: an inactive built-in, an extension tool without prompt guidelines,
// and a command of each source.
var (
	tsFixtureAllTools = []ToolInfo{
		{Name: "read", Description: "Read the contents of a file.", Parameters: json.RawMessage(`{"type":"object","required":["path"],"properties":{"path":{"type":"string"}}}`),
			PromptGuidelines: []string{"Use read to examine files instead of cat or sed."},
			SourceInfo:       extension.SourceInfo{Path: "<builtin:read>", Source: "builtin", Scope: "temporary", Origin: "top-level"}},
		{Name: "grep", Description: "Search file contents for a pattern.", Parameters: json.RawMessage(`{"type":"object","required":["pattern"],"properties":{"pattern":{"type":"string"}}}`),
			SourceInfo: extension.SourceInfo{Path: "<builtin:grep>", Source: "builtin", Scope: "temporary", Origin: "top-level"}},
		{Name: "echo_ts", Description: "Echo from TS shim", Parameters: json.RawMessage(`{"type":"object","required":["text"],"properties":{"text":{"type":"string","description":"Text to echo"}}}`),
			SourceInfo: extension.SourceInfo{Path: "/ext/ts-fixture.ts", Source: "cli", Scope: "temporary", Origin: "top-level"}},
	}
	tsFixtureCommands = []CommandInfo{
		{Name: "ping_ts", Description: "Notify from TS shim", Source: "extension", SourceInfo: extension.SourceInfo{Path: "/ext/ts-fixture.ts", Source: "cli", Scope: "temporary", Origin: "top-level"}},
		{Name: "review", Source: "prompt", SourceInfo: extension.SourceInfo{Path: "/agent/prompts/review.md", Source: "local", Scope: "user", Origin: "top-level", BaseDir: "/agent/prompts"}},
		{Name: "skill:lint", Description: "Lint code", Source: "skill", SourceInfo: extension.SourceInfo{Path: "/agent/skills/lint/SKILL.md", Source: "local", Scope: "user", Origin: "top-level", BaseDir: "/agent/skills"}},
	}
)

// assertSameJSON reports whether got is the JSON encoding of want, ignoring
// object key order.
func assertSameJSON(t *testing.T, label string, got json.RawMessage, want any) {
	t.Helper()
	encoded, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("%s = %s: %v", label, got, err)
	}
	if err := json.Unmarshal(encoded, &wantValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Errorf("%s = %s\nwant %s", label, got, encoded)
	}
}

type themedTestUI struct {
	extension.UIContext
	theme extension.Theme
}

func (u *themedTestUI) Theme() extension.Theme { return u.theme }

// TestHost_Integration_SDKAgentControlMethods exercises agent-control wrappers.
func TestHost_Integration_SDKAgentControlMethods(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := buildSDKFixture(t)
	shortSockDir(t)

	var notifications []string
	fakeUI := newTestUIContext()
	fakeUI.onNotify = func(msg, level string) {
		notifications = append(notifications, msg)
	}

	h := newTestHost(t)
	bridge := NewUIBridge(func() {})
	bridge.SetUIContext(fakeUI)
	bridge.SetActions(&HostCallbacks{
		IsIdle:             func() bool { return true },
		HasPendingMessages: func() bool { return false },
		Compact:            func(context.Context, *extension.CompactOptions) { /* no-op */ },
	})
	h.SetUIBridge(bridge)
	defer h.Shutdown("test done")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ext, err := h.Load(ctx, ExtConfig{Name: "sdk-fixture", Path: binPath, Enabled: true})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	cmd, ok := ext.Commands["agent-probe"]
	if !ok {
		t.Fatal("SDK extension missing agent-probe command")
	}
	if err := cmd.Handler(context.Background(), ""); err != nil {
		t.Fatalf("agent-probe: %v", err)
	}

	if len(notifications) == 0 {
		t.Fatal("expected summary notification from agent-probe")
	}
	var summary struct {
		Idle    bool `json:"idle"`
		Pending bool `json:"pending"`
	}
	if err := json.Unmarshal([]byte(notifications[len(notifications)-1]), &summary); err != nil {
		t.Fatalf("summary json: %v\nraw=%q", err, notifications[len(notifications)-1])
	}
	if !summary.Idle {
		t.Fatalf("idle = %v, want true", summary.Idle)
	}
	if summary.Pending {
		t.Fatalf("pending = %v, want false", summary.Pending)
	}
}

// TestHost_Integration_SDKSessionControlMethods exercises session-control wrappers.
func TestHost_Integration_SDKSessionControlMethods(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	binPath := buildSDKFixture(t)
	shortSockDir(t)

	var notifications []string
	fakeUI := newTestUIContext()
	fakeUI.onNotify = func(msg, level string) {
		notifications = append(notifications, msg)
	}

	h := newTestHost(t)
	bridge := NewUIBridge(func() {})
	bridge.SetUIContext(fakeUI)
	bridge.SetActions(&HostCallbacks{
		WaitForIdle: func(context.Context) error { return nil },
		Reload:      func(context.Context) error { return nil },
	})
	h.SetUIBridge(bridge)
	defer h.Shutdown("test done")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ext, err := h.Load(ctx, ExtConfig{Name: "sdk-fixture", Path: binPath, Enabled: true})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	cmd, ok := ext.Commands["session-probe"]
	if !ok {
		t.Fatal("SDK extension missing session-probe command")
	}
	if err := cmd.Handler(context.Background(), ""); err != nil {
		t.Fatalf("session-probe: %v", err)
	}

	if len(notifications) == 0 {
		t.Fatal("expected summary notification from session-probe")
	}
	var summary struct {
		WaitErr   string `json:"waitErr"`
		ReloadErr string `json:"reloadErr"`
	}
	if err := json.Unmarshal([]byte(notifications[len(notifications)-1]), &summary); err != nil {
		t.Fatalf("summary json: %v\nraw=%q", err, notifications[len(notifications)-1])
	}
	if summary.WaitErr != "" {
		t.Fatalf("waitErr = %q", summary.WaitErr)
	}
	if summary.ReloadErr != "" {
		t.Fatalf("reloadErr = %q", summary.ReloadErr)
	}
}
