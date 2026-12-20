package codingagent

// pi: packages/coding-agent/src/modes/interactive/interactive-mode.ts

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/inproc"
	"github.com/Pi-in-Go/PiG/internal/compactprogress"
	"github.com/Pi-in-Go/PiG/tui"
)

// ─── classifyKey (extended: base cases in input_split_test.go) ───────────────

func TestHasAssistantUsageAfterCompaction(t *testing.T) {
	before := mustEntry(t, map[string]any{
		"type": "message", "id": "a-before", "parentId": nil, "timestamp": "2026-01-01T00:00:00Z",
		"message": map[string]any{
			"role":    "assistant",
			"content": []map[string]any{{"type": "text", "text": "before"}},
			"usage":   map[string]any{"input": 900, "output": 100, "totalTokens": 1000},
		},
	})
	compact := mustEntry(t, map[string]any{
		"type": "compaction", "id": "c1", "parentId": "a-before", "timestamp": "2026-01-01T00:00:01Z",
		"summary": "summary", "firstKeptEntryId": "a-before", "tokensBefore": 1000,
	})
	if latest := GetLatestCompactionEntry([]SessionEntry{before, compact}); latest == nil || latest.ID != "c1" {
		t.Fatalf("GetLatestCompactionEntry = %+v, want c1", latest)
	}
	if hasAssistantUsageAfter([]SessionEntry{before, compact}, 1) {
		t.Fatal("pre-compaction assistant usage was treated as post-compaction usage")
	}

	after := mustEntry(t, map[string]any{
		"type": "message", "id": "a-after", "parentId": "c1", "timestamp": "2026-01-01T00:00:02Z",
		"message": map[string]any{
			"role":    "assistant",
			"content": []map[string]any{{"type": "text", "text": "after"}},
			"usage":   map[string]any{"input": 200, "output": 50, "totalTokens": 250},
		},
	})
	if !hasAssistantUsageAfter([]SessionEntry{before, compact, after}, 1) {
		t.Fatal("post-compaction assistant usage was not detected")
	}
}

func TestClassifyKey_Extended(t *testing.T) {
	tui.SetKittyProtocolActive(false)
	t.Cleanup(func() { tui.SetKittyProtocolActive(false) })
	tests := []struct {
		name string
		data string
		want keyAction
	}{
		// Direct byte mappings not covered by input_split_test.go
		{"Ctrl+L model picker", "\x0c", actionModelPicker},
		{"Ctrl+T toggle thinking", "\x14", actionToggleThinking},
		// Ctrl+V (paste) and Ctrl+Z (suspend) diverge by platform; asserted
		// platform-correctly in TestPlatformDivergentControlKeys.
		{"Ctrl+P cycle model fwd", "\x10", actionCycleModelForward},

		// Mode-aware newline variants
		// Legacy ESC+CR follow-up is platform-dependent; see
		// TestPlatformDivergentControlKeys.
		{"ESC+LF insert", "\x1b\n", actionInsert},
		{"kitty Shift+Enter", "\x1b[13;2u", actionNewline},
		{"unrecognized CSI-tilde", "\x1b[13;2~", actionInsert},
		{"xterm modifyOtherKeys Shift+Enter", "\x1b[27;2;13~", actionNewline},

		// Alt+Enter follow-up
		{"kitty Alt+Enter", "\x1b[13;3u", actionFollowUp},
		{"xterm Alt+Enter", "\x1b[27;3;13~", actionFollowUp},

		// Alt+Up dequeue
		{"CSI-u Alt+Up", "\x1b[1;3A", actionDequeue},

		// Shift+Tab cycle thinking
		{"Shift+Tab", "\x1b[Z", actionCycleThinking},

		// Shift+Ctrl+P cycle model backward is platform-dependent; see
		// TestPlatformDivergentControlKeys.

		// Bracketed paste
		{"bracketed paste", "\x1b[200~hello world\x1b[201~", actionBracketedPaste},
	}
	km := otherColumnKeys()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := classifyKeyWithBindings(tc.data, km)
			if got != tc.want {
				t.Errorf("classifyKey(%q) = %d, want %d", tc.data, got, tc.want)
			}
		})
	}
}

func TestInteractiveMode_CSIShiftEnterTildeReachesEditorNewline(t *testing.T) {
	m := &InteractiveMode{
		tuiInst:     tui.NewWithOutput(io.Discard, 120, 40),
		editor:      tui.NewEditor(),
		keybindings: DefaultKeybindingsManager(),
		isIdle:      true,
	}
	for _, input := range []string{"a", "\x1b[13;2~", "b"} {
		if err := m.dispatchKey(context.Background(), input); err != nil {
			t.Fatalf("dispatchKey(%q): %v", input, err)
		}
	}
	if got := m.editor.Text(); got != "a\nb" {
		t.Fatalf("editor text = %q, want %q", got, "a\nb")
	}
}

func TestPersistScopedModelIDsUpdatesSettings(t *testing.T) {
	agentDir := t.TempDir()
	m := NewInteractiveMode(nil, InteractiveModeOptions{
		SettingsManager: NewSettingsManager(t.TempDir(), agentDir),
		Model:           &ai.Model{ID: "m", DisplayName: "m"},
	})
	m.statusLine = NewFooterComponent(m.opts.Model, "", nil)

	m.persistScopedModelIDs([]string{"openai/gpt-4o", "anthropic/claude-sonnet"})

	got := m.opts.SettingsManager.GetEnabledModels()
	want := []string{"openai/gpt-4o", "anthropic/claude-sonnet"}
	if !slices.Equal(got, want) {
		t.Fatalf("enabled models = %v, want %v", got, want)
	}
}

// ─── resolveOutcome ───────────────────────────────────────────────────────────

func TestResolveOutcome(t *testing.T) {
	tests := []struct {
		name        string
		action      keyAction
		idle        bool
		editorEmpty bool
		want        dispatchOutcome
	}{
		// Exit (Ctrl+D) is dual-bound with tui.editor.deleteCharForward.
		// Upstream custom-editor.ts exits only when the editor is empty
		// ("Exit when editor is empty"); a non-empty editor falls through to
		// the Editor, which deletes the character forward. The guard is
		// editorEmpty, not idle.
		{"exit empty idle", actionExit, true, true, outcomeExit},
		{"exit empty working", actionExit, false, true, outcomeExit},
		{"ctrl-d nonempty idle deletes forward, not exit", actionExit, true, false, outcomeInsert},
		{"ctrl-d nonempty working deletes forward, not exit", actionExit, false, false, outcomeInsert},

		// Submit always reaches the submit handler. While working, it queues a steering message.
		{"submit idle", actionSubmit, true, false, outcomeSubmit},
		{"submit working steer", actionSubmit, false, false, outcomeSubmit},

		// Newline always
		{"newline idle", actionNewline, true, true, outcomeNewline},
		{"newline working", actionNewline, false, false, outcomeNewline},

		// FollowUp always
		{"followup idle", actionFollowUp, true, true, outcomeFollowUp},
		{"followup working", actionFollowUp, false, false, outcomeFollowUp},

		// Dequeue always
		{"dequeue idle", actionDequeue, true, true, outcomeDequeue},
		{"dequeue working", actionDequeue, false, false, outcomeDequeue},

		// Toggle tools always
		{"toggle tools idle", actionToggleTools, true, true, outcomeToggleTools},
		{"toggle tools working", actionToggleTools, false, false, outcomeToggleTools},

		// Interrupt (Esc): abort when working, nop when idle
		{"esc working abort", actionInterrupt, false, false, outcomeAbort},
		{"esc idle nop", actionInterrupt, true, true, outcomeNop},

		// ClearEditor (Ctrl+C): abort when working; clear when idle+nonempty; nop when idle+empty
		{"ctrl-c working clears (never aborts; abort is Esc)", actionClearEditor, false, false, outcomeClearEditor},
		{"ctrl-c idle nonempty clear", actionClearEditor, true, false, outcomeClearEditor},
		{"ctrl-c idle empty still routes to clear (arms exit timer)", actionClearEditor, true, true, outcomeClearEditor},

		// External editor: idle only
		{"ext editor idle", actionExternalEditor, true, true, outcomeExternalEditor},
		{"ext editor working", actionExternalEditor, false, false, outcomeExternalEditor},

		// Paste image: edits pending editor buffer in any state
		{"paste idle", actionPasteImage, true, true, outcomePasteImage},
		{"paste working", actionPasteImage, false, false, outcomePasteImage},

		// Model picker: idle only
		{"model picker idle", actionModelPicker, true, true, outcomeModelPicker},
		{"model picker working", actionModelPicker, false, false, outcomeModelPicker},

		// Suspend: always
		{"suspend idle", actionSuspend, true, true, outcomeSuspend},
		{"suspend working", actionSuspend, false, false, outcomeSuspend},

		// Thinking: state-invariant
		{"cycle thinking idle", actionCycleThinking, true, true, outcomeCycleThinking},
		{"cycle thinking working", actionCycleThinking, false, false, outcomeCycleThinking},
		{"toggle thinking idle", actionToggleThinking, true, true, outcomeToggleThinking},
		{"toggle thinking working", actionToggleThinking, false, false, outcomeToggleThinking},

		// Model cycling: state-invariant
		{"cycle model fwd idle", actionCycleModelForward, true, true, outcomeCycleModelForward},
		{"cycle model fwd working", actionCycleModelForward, false, false, outcomeCycleModelForward},
		{"cycle model bwd idle", actionCycleModelBackward, true, true, outcomeCycleModelBackward},
		{"cycle model bwd working", actionCycleModelBackward, false, false, outcomeCycleModelBackward},

		// Bracketed paste: edits pending editor buffer in any state
		{"paste bracket idle", actionBracketedPaste, true, true, outcomeBracketedPaste},
		{"paste bracket working", actionBracketedPaste, false, false, outcomeBracketedPaste},

		// Insert fallthrough
		{"insert", actionInsert, true, true, outcomeInsert},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveOutcome(tc.action, tc.idle, tc.editorEmpty)
			if got != tc.want {
				t.Errorf("resolveOutcome(%d, idle=%v, empty=%v) = %d, want %d",
					tc.action, tc.idle, tc.editorEmpty, got, tc.want)
			}
		})
	}
}

func TestShowStatus_Coalesces(t *testing.T) {
	m := &InteractiveMode{chatContainer: tui.NewContainer()}
	m.showStatus("first")
	m.showStatus("second")

	if got := m.chatContainer.ChildCount(); got != 2 {
		t.Fatalf("child count = %d, want 2", got)
	}
	if m.lastStatusText == nil {
		t.Fatal("lastStatusText is nil")
	}
	if got, want := lastStatusContent(m), tui.ActiveTheme().Fg("dim", "second"); got != want {
		t.Fatalf("status content = %q, want %q", got, want)
	}
}

func TestInteractiveMode_UsesChatContainerChildCountForUserSpacer(t *testing.T) {
	m := &InteractiveMode{chatContainer: tui.NewContainer()}
	if !m.chatContainer.IsEmpty() {
		t.Fatal("new chat container should be empty")
	}
	m.appendToChat(tui.NewUserMessageComponent("first", nil, 1, nil, "", ""))
	if m.chatContainer.IsEmpty() {
		t.Fatal("chat container should not be empty after first message")
	}
}

func TestInteractiveMode_SubmitAtFileRendersAndSendsLiteralToken(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/attached.txt", []byte("INLINE_FILE_PAYLOAD\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	seen := make(chan capturedStreamRequest, 1)
	provider := captureStreamOptionsProvider{seen: seen}
	model := &ai.Model{
		ID:          "capture-1",
		DisplayName: "capture-1",
		Provider:    provider,
		Capabilities: ai.ModelCapabilities{
			ContextWindow: 8000,
		},
	}
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: dir, Model: model})
	m.chatContainer = tui.NewContainer()
	m.statusContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.tuiInst = tui.NewWithOutput(io.Discard, 100, 30)
	m.statusLine = NewFooterComponent(model, "", nil)
	events := make(chan agent.AgentEvent, 256)
	m.agent = mustNewAgent(agent.AgentOptions{Model: model, EventCh: events})
	m.abortCtx = context.Background()
	m.abortFn = func() {}

	input := "@attached.txt reply with exactly: ok"
	m.handleSubmit(context.Background(), input)

	var opts capturedStreamRequest
	select {
	case opts = <-seen:
	case <-time.After(2 * time.Second):
		t.Fatal("provider was not called")
	}
	handleUserMessageStart(t, m, events)
	rendered := strings.Join(m.chatContainer.Render(100), "\n")
	if !strings.Contains(rendered, input) {
		t.Fatalf("rendered user message should keep @file token; got:\n%s", rendered)
	}
	if strings.Contains(rendered, "INLINE_FILE_PAYLOAD") || strings.Contains(rendered, "<file name=") {
		t.Fatalf("rendered user message expanded @file content; got:\n%s", rendered)
	}
	got := lastUserMessageText(t, opts.Messages)
	if got != input {
		t.Fatalf("provider prompt = %q, want literal input %q", got, input)
	}
	if strings.Contains(got, "INLINE_FILE_PAYLOAD") || strings.Contains(got, "<file name=") {
		t.Fatalf("provider prompt expanded @file content: %q", got)
	}
}

func TestInteractiveMode_WorkingMessagePersistsOnExtUIContext(t *testing.T) {
	m := &InteractiveMode{statusLine: NewFooterComponent(nil, "", nil)}
	ui := &ExtUIContext{m: m}
	ui.SetWorkingMessage("loading assets")
	if got := m.workingMessage; got == nil || *got != "loading assets" {
		t.Fatalf("workingMessage = %v, want %q", got, "loading assets")
	}
	if got := m.statusLine.GetWorkingMessage(); got != "loading assets" {
		t.Fatalf("statusLine working message = %q, want %q", got, "loading assets")
	}
}

func TestInteractiveMode_WorkingVisiblePersistsOnExtUIContext(t *testing.T) {
	m := &InteractiveMode{statusLine: NewFooterComponent(nil, "", nil)}
	ui := &ExtUIContext{m: m}
	if m.workingMessage != nil {
		t.Fatalf("initial workingMessage = %q, want the default (nil)", *m.workingMessage)
	}
	ui.SetWorkingVisible(false)
	if got := m.workingVisible; got {
		t.Fatal("workingVisible should be false after SetWorkingVisible(false)")
	}
	ui.SetWorkingVisible(true)
	if !m.workingVisible {
		t.Fatal("workingVisible should be true after SetWorkingVisible(true)")
	}
}

// StdinBuffer base cases live in input_split_test.go.
// Extended cases for bracketed paste:

func TestStdinBuffer_BracketedPasteDispatch(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"bracketed paste", "\x1b[200~hello\nworld\x1b[201~", []string{"\x1b[200~hello\nworld\x1b[201~"}},
		{"text before paste", "x\x1b[200~p\x1b[201~", []string{"x", "\x1b[200~p\x1b[201~"}},
		{"paste no end marker stays pending", "\x1b[200~orphan", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var b StdinBuffer
			got := b.ProcessString(tc.in)
			if len(got) != len(tc.want) {
				t.Fatalf("StdinBuffer.ProcessString(%q) = %q (len %d), want %q (len %d)",
					tc.in, got, len(got), tc.want, len(tc.want))
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("chunk[%d] = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// ─── filterAllowedTools ───────────────────────────────────────────────────────

// stubTool implements agent.AgentTool for testing.
type stubTool struct {
	name string
}

func (s *stubTool) Name() string                           { return s.name }
func (s *stubTool) Label() string                          { return "" }
func (s *stubTool) Schema() ai.ToolSchema                  { return ai.ToolSchema{Name: s.name} }
func (s *stubTool) ExecutionMode() agent.ToolExecutionMode { return agent.ToolModeSequential }
func (s *stubTool) Execute(_ context.Context, _ string, _ json.RawMessage, _ agent.ToolUpdateCallback) (agent.AgentToolResult, error) {
	return agent.AgentToolResult{}, nil
}

// Verify stubTool satisfies AgentTool at compile time.
var _ agent.AgentTool = (*stubTool)(nil)

func TestFilterAllowedTools(t *testing.T) {
	tools := []agent.AgentTool{
		&stubTool{"bash"},
		&stubTool{"read"},
		&stubTool{"write"},
	}

	t.Run("nil allowlist returns empty", func(t *testing.T) {
		// nil map: no keys match
		got := filterAllowedTools(tools, nil)
		if len(got) != 0 {
			t.Errorf("expected 0 tools, got %d", len(got))
		}
	})

	t.Run("empty map returns empty", func(t *testing.T) {
		got := filterAllowedTools(tools, map[string]struct{}{})
		if len(got) != 0 {
			t.Errorf("expected 0 tools, got %d", len(got))
		}
	})

	t.Run("partial match", func(t *testing.T) {
		allow := map[string]struct{}{"bash": {}, "write": {}}
		got := filterAllowedTools(tools, allow)
		if len(got) != 2 {
			t.Fatalf("expected 2, got %d", len(got))
		}
		if got[0].Name() != "bash" || got[1].Name() != "write" {
			t.Errorf("got names %s, %s", got[0].Name(), got[1].Name())
		}
	})

	t.Run("all match", func(t *testing.T) {
		allow := map[string]struct{}{"bash": {}, "read": {}, "write": {}}
		got := filterAllowedTools(tools, allow)
		if len(got) != 3 {
			t.Errorf("expected 3, got %d", len(got))
		}
	})
}

// ─── levelsForModel ────────────────────────────────────────────────────────────

func TestLevelsForModel(t *testing.T) {
	t.Run("nil model", func(t *testing.T) {
		levels := levelsForModel(nil)
		// nil model → GetSupportedThinkingLevels returns ["off"] only.
		if len(levels) != 1 || levels[0] != "off" {
			t.Errorf("expected [off], got %v", levels)
		}
	})

	t.Run("model without xhigh", func(t *testing.T) {
		// A reasoning model with no ThinkingLevelMap entries → all standard
		// levels are available (off, minimal, low, medium, high).
		m := &ai.Model{
			Capabilities:     ai.ModelCapabilities{MaxThinking: ai.ThinkingLevelHigh},
			ThinkingLevelMap: ai.ThinkingLevelMap{},
		}
		levels := levelsForModel(m)
		if len(levels) != 5 {
			t.Errorf("expected 5 levels, got %d: %v", len(levels), levels)
		}
	})

	t.Run("model with xhigh", func(t *testing.T) {
		xh := "xhigh"
		m := &ai.Model{
			Capabilities:     ai.ModelCapabilities{MaxThinking: ai.ThinkingLevelXHigh},
			ThinkingLevelMap: ai.ThinkingLevelMap{ai.ThinkingXHigh: &xh},
		}
		levels := levelsForModel(m)
		if len(levels) != 6 {
			t.Errorf("expected 6 levels, got %d: %v", len(levels), levels)
		}
		if levels[5] != "xhigh" {
			t.Errorf("expected last level xhigh, got %s", levels[5])
		}
	})

	t.Run("model with off mapped to nil", func(t *testing.T) {
		// Mirrors gpt-5-mini: reasoning=true, thinkingLevelMap={"off": null}.
		// "off" is excluded because mapped=nil, so levels start at minimal.
		m := &ai.Model{
			Capabilities:     ai.ModelCapabilities{MaxThinking: ai.ThinkingLevelHigh},
			ThinkingLevelMap: ai.ThinkingLevelMap{ai.ThinkingOff: nil},
		}
		levels := levelsForModel(m)
		if len(levels) != 4 {
			t.Errorf("expected 4 levels (minimal..high), got %d: %v", len(levels), levels)
		}
		if levels[0] != "minimal" {
			t.Errorf("expected first level minimal, got %s", levels[0])
		}
	})
}

// ─── thinkingLevelToAI ───────────────────────────────────────────────────────

// ─── shortenPath ──────────────────────────────────────────────────────────────

func TestShortenPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("cannot determine home dir")
	}

	tests := []struct {
		name string
		in   string
		want string
	}{
		{"home itself", home, "~"},
		// Pi's shortenHomePath writes the rest with the platform's separator ("~\projects\foo" on Windows).
		{"subdir", filepath.Join(home, "projects", "foo"), filepath.Join("~", "projects", "foo")},
		{"not under home", "/tmp/bar", "/tmp/bar"},
		{"empty", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := shortenPath(tc.in); got != tc.want {
				t.Errorf("shortenPath(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// ─── jsonNoEscape ─────────────────────────────────────────────────────────────

func TestJsonNoEscape(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want string
	}{
		{"ampersand", map[string]string{"cmd": "a && b"}, `{"cmd":"a && b"}`},
		{"angle brackets", map[string]string{"x": "<div>"}, `{"x":"<div>"}`},
		{"plain", map[string]string{"a": "b"}, `{"a":"b"}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := jsonNoEscape(tc.in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("jsonNoEscape() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestInteractiveMode_WriteDebugLog(t *testing.T) {
	dir := t.TempDir()
	m := &InteractiveMode{
		chatContainer: tui.NewContainer(),
		tuiInst:       tui.NewWithOutput(io.Discard, 120, 40),
		agent:         mustNewAgent(agent.AgentOptions{}),
		opts:          InteractiveModeOptions{AgentDir: dir},
	}
	m.agent.SetMessages([]agent.AgentMessage{{User: &agent.UserMessage{
		Role:    agent.RoleUser,
		Content: ai.UserContentBlocks{ai.TextContent{Text: "hello debug"}},
	}}})

	path, err := m.writeDebugLog()
	if err != nil {
		t.Fatalf("writeDebugLog: %v", err)
	}
	if filepath.Base(path) != AppName+"-debug.log" {
		t.Errorf("debug log name = %q, want %s-debug.log", filepath.Base(path), AppName)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read debug log: %v", err)
	}
	s := string(data)
	for _, want := range []string{
		"Debug output at ",
		"Terminal: 120x40",
		"=== All rendered lines with visible widths ===",
		"=== Agent messages (JSONL) ===",
		"hello debug",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("debug log missing %q\n---\n%s", want, s)
		}
	}
}

// TestInteractiveMode_HasActiveAgentTurn_PreStreamWindow guards the
// concurrent-turn race. runPromptTurn commits a turn synchronously
// (turnActive=true) but starts the agent in a goroutine, so
// Agent.IsStreaming() stays false until the goroutine reaches runLoop (after
// the before_agent_start hook and any pre-prompt auto-compaction). The
// keystroke submit path used IsStreaming() to decide steer-vs-new-turn, so a
// submit in that window started a SECOND concurrent turn. Two turns then
// persisted back-to-back assistant messages, breaking tool_use/tool_result
// pairing ("tool_use_id ... has no corresponding tool_use") and wedging the
// session. hasActiveAgentTurn must report the committed turn as active (case A,
// steer) while still reporting a finished turn with a stale isIdle=false as
// inactive (case B, new turn: see
// TestPendingDisplay_EnterAfterAgentStoppedStartsNewTurn). Mirrors upstream
// isStreaming == _isAgentRunActive, set synchronously in prompt()
// (agent-session.ts:874).
func TestInteractiveMode_HasActiveAgentTurn_PreStreamWindow(t *testing.T) {
	m := &InteractiveMode{agent: mustNewAgent(agent.AgentOptions{})}

	// Idle: no committed turn, not streaming.
	if m.hasActiveAgentTurn() {
		t.Fatal("idle session reported an active turn")
	}

	// Case A: turn committed by runPromptTurn (turnActive=true) but the agent
	// goroutine has not reached runLoop yet, so IsStreaming() is still false.
	// The submit must be treated as active so it steers.
	if m.agent.IsStreaming() {
		t.Fatal("precondition: fresh agent must not be streaming")
	}
	m.turnActive.Store(true)
	if !m.hasActiveAgentTurn() {
		t.Fatal("committed-but-not-yet-streaming turn read as inactive; a second submit would start a concurrent turn and corrupt the session")
	}

	// Case B: turn finished (goroutine cleared turnActive) but isIdle is still
	// stale-false because its runOnMain reset has not run. Enter must start a
	// new turn, not steer into a queue nothing drains.
	m.turnActive.Store(false)
	m.isIdle = false
	if m.hasActiveAgentTurn() {
		t.Fatal("finished turn with stale isIdle=false read as active; Enter would steer into a dead queue")
	}

	// Standalone auto-compaction (turnActive can be false while compacting).
	m.isCompacting = true
	if !m.hasActiveAgentTurn() {
		t.Fatal("compaction in progress read as inactive")
	}
}

func TestInteractiveMode_RendersSteeredUserMessageFromAgentEvent(t *testing.T) {
	chat := tui.NewContainer()
	m := &InteractiveMode{
		chatContainer:            chat,
		tuiInst:                  tui.NewWithOutput(io.Discard, 120, 40),
		pendingMessagesContainer: tui.NewContainer(),
		agent:                    mustNewAgent(agent.AgentOptions{}),
	}
	msg := agent.AgentMessage{User: &agent.UserMessage{
		Role:    agent.RoleUser,
		Content: ai.UserContentBlocks{ai.TextContent{Text: "steer now"}},
	}}

	m.handleAgentEvent(agent.MessageStartEvent{Message: msg})

	rendered := strings.Join(chat.Render(120), "\n")
	if !strings.Contains(rendered, "steer now") {
		t.Fatalf("steered user message was not rendered inline; got:\n%s", rendered)
	}
}

func TestInteractiveMode_RendersProviderErrorInAssistantBlock(t *testing.T) {
	chat := tui.NewContainer()
	m := &InteractiveMode{
		chatContainer: chat,
		tuiInst:       tui.NewWithOutput(io.Discard, 120, 40),
		statusLine:    NewFooterComponent(nil, "", nil),
		agent:         mustNewAgent(agent.AgentOptions{}),
	}
	errMsg := `400 {"error":{"message":"output_config.effort \"high\" is not supported by model claude-opus-4.7; supported values: [medium]","code":"invalid_reasoning_effort"}}`
	msg := agent.AgentMessage{Assistant: &agent.AssistantMessage{
		Role:         agent.RoleAssistant,
		StopReason:   "error",
		ErrorMessage: errMsg,
		Content:      []ai.AssistantContentBlock{ai.TextContent{Text: ""}},
	}}
	ch := make(chan agent.AgentEvent, 2)
	ch <- agent.MessageStartEvent{Message: msg}
	ch <- agent.MessageEndEvent{Message: msg}
	close(ch)

	for ev := range ch {
		m.handleAgentEvent(ev)
	}

	rendered := strings.Join(chat.Render(120), "\n")
	if !strings.Contains(rendered, "Error: 400") {
		t.Fatalf("assistant block did not render provider error; got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "invalid_reasoning_effort") {
		t.Fatalf("assistant block missing provider error details; got:\n%s", rendered)
	}
	if strings.Contains(rendered, "Provider request failed") {
		t.Fatalf("assistant block should show provider details, not generic status text; got:\n%s", rendered)
	}
}

// A resumed registered tool without renderers draws upstream's fallback call header: the arguments on the title line
// while collapsed and one per line after the global toggle
// (.upstream/v0.99.1/packages/coding-agent/src/modes/interactive/components/tool-execution.ts:155-157). It replaces the
// resumed-card test of the 0.87.1 structured-args view.
func TestInteractiveMode_ResumedRegisteredToolFallbackToggle(t *testing.T) {
	sess := NewSession("resume-tools", t.TempDir())
	args := map[string]any{"find": "RESUME_ALPHA_BRAVO_CHARLIE_DELTA_ECHO_FOXTROT_GOLF_HOTEL_TAIL"}
	_, err := sess.AppendMessage(agent.AgentMessage{Assistant: &agent.AssistantMessage{
		Role: agent.RoleAssistant,
		Content: []ai.AssistantContentBlock{ai.ToolCall{
			ID:        "resume-call",
			Name:      "generic_extension",
			Arguments: ai.JsonObject(args),
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = sess.AppendMessage(agent.AgentMessage{ToolResult: &agent.ToolResultMessage{
		Role:       agent.RoleToolResult,
		ToolCallID: "resume-call",
		ToolName:   "generic_extension",
		Content:    []ai.ToolResultMessageContent{ai.TextContent{Text: "resumed result"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	runner := inproc.NewRunner([]extension.Extension{{
		Name: "test-extension",
		Tools: map[string]extension.RegisteredTool{
			"generic_extension": {Definition: extension.ToolDefinition{Name: "generic_extension"}},
		},
	}}, "")
	m := &InteractiveMode{
		opts:          InteractiveModeOptions{SessionHandle: &recordingCompactHandle{inner: sess}},
		newRunner:     runner,
		chatContainer: tui.NewContainer(),
		tuiInst:       tui.NewWithOutput(io.Discard, 54, 30),
		toolByID:      make(map[string]*tui.ToolExecutionComponent),
		toolStarts:    make(map[string]time.Time),
	}
	m.tuiInst.Add(m.chatContainer)

	m.renderSessionEntries()
	if len(m.toolOrder) != 1 {
		t.Fatalf("resumed tool order has %d components, want 1", len(m.toolOrder))
	}
	component := m.toolOrder[0]
	collapsed := strings.NewReplacer("\n", "", " ", "").Replace(stripANSITest(strings.Join(component.Render(54), "\n")))
	if !strings.Contains(collapsed, `generic_extensionfind="RESUME_ALPHA_BRAVO_CHARLIE_DELTA_ECHO_FOXTROT_GOLF_HOTEL_TAIL"`) {
		t.Fatalf("resumed fallback card did not show its arguments on the title line: %s", collapsed)
	}

	m.toggleAllTools()
	expanded := strings.NewReplacer("\n", "", " ", "").Replace(stripANSITest(strings.Join(component.Render(54), "\n")))
	if !strings.Contains(expanded, "find:RESUME_ALPHA_BRAVO_CHARLIE_DELTA_ECHO_FOXTROT_GOLF_HOTEL_TAIL") {
		t.Fatalf("Ctrl+O did not expand resumed fallback arguments: %s", expanded)
	}

	m.toggleAllTools()
	collapsedAgain := strings.NewReplacer("\n", "", " ", "").Replace(stripANSITest(strings.Join(component.Render(54), "\n")))
	if !strings.Contains(collapsedAgain, `generic_extensionfind="RESUME_`) {
		t.Fatalf("second Ctrl+O did not collapse resumed fallback header:\n%s", collapsedAgain)
	}
}

// TestInteractiveMode_AbortPushesErrorIntoPendingTools verifies that on abort
// with pending (streaming) tool calls, each tool component receives
// SetResult("Operation aborted", isError=true) instead of SetArgsComplete().
// Mirrors upstream interactive-mode.ts:2778-2787.
func TestInteractiveMode_AbortPushesErrorIntoPendingTools(t *testing.T) {
	chat := tui.NewContainer()
	m := &InteractiveMode{
		chatContainer: chat,
		tuiInst:       tui.NewWithOutput(io.Discard, 120, 40),
		statusLine:    NewFooterComponent(nil, "", nil),
		toolByID:      make(map[string]*tui.ToolExecutionComponent),
		toolStarts:    make(map[string]time.Time),
		pendingArgs:   make(map[int]*pendingToolArg),
	}

	// Build a message with a tool call that was being streamed when abort hit.
	msg := agent.AgentMessage{Assistant: &agent.AssistantMessage{
		Role:       agent.RoleAssistant,
		StopReason: "aborted",
		Content: []ai.AssistantContentBlock{
			ai.TextContent{Text: "Let me read that file"},
		},
	}}

	ch := make(chan agent.AgentEvent, 4)
	ch <- agent.MessageStartEvent{Message: msg}
	// Simulate a tool-call delta during streaming: this populates pendingArgs.
	toolPartial := &ai.AssistantMessage{Content: []ai.AssistantContentBlock{
		ai.ToolCall{ID: "tc_1", Name: "read", Arguments: ai.JsonObject{"path": "foo.go"}},
	}, StopReason: ai.StopReasonPending}
	ch <- agent.MessageUpdateEvent{
		Message: msg,
		AssistantMessageEvent: ai.ToolCallDeltaEvent{
			ContentIndex: 0, Delta: `{"path":"foo.go"}`, Partial: toolPartial,
		},
	}
	ch <- agent.MessageEndEvent{Message: msg}
	close(ch)

	// Each event passes the mode's Session listener before the owner loop applies it, as in production (subscribeSessionListener): the listener gives the aborted message its text.
	session := &recordingCompactHandle{}
	var comp *tui.ToolExecutionComponent
	for ev := range ch {
		m.handleSessionEvent(session, ev)
		m.handleAgentEvent(ev)
		if pending := m.toolByID["tc_1"]; pending != nil {
			comp = pending
		}
	}

	// The retained transcript component should have received the error result.
	if comp == nil {
		t.Fatal("expected tool component tc_1 to be created during streaming")
	}
	if comp.State != tui.ToolStateError {
		t.Fatalf("tool state = %d, want ToolStateError(%d)", comp.State, tui.ToolStateError)
	}
	rendered := strings.Join(comp.Render(80), "\n")
	if !strings.Contains(rendered, "Operation aborted") {
		t.Fatalf("tool component should show 'Operation aborted', got:\n%s", rendered)
	}
	if !comp.Aborted() {
		t.Fatal("aborted pending tool is not marked aborted for a frontend session")
	}
}

// upstream: interactive-mode.ts:3686-3697 (message_end) replaces an aborted message's errorMessage with "Operation aborted",
// or "Aborted after N retry attempt(s)" while automatic retries ran, before the assistant block and every pending tool
// component show it. A provider's own errorMessage ("Request was aborted") never reaches either. The replacement is made on
// the message itself by the mode's Session listener, which the Session calls before it persists and publishes the event.
func TestInteractiveMode_AbortedMessageNamesRetryAttempts(t *testing.T) {
	for _, tc := range []struct {
		name     string
		attempts int
		provider string
		want     string
	}{
		{"no retries", 0, "", "Operation aborted"},
		{"provider text is replaced", 0, "Request was aborted", "Operation aborted"},
		{"one retry", 1, "Request was aborted", "Aborted after 1 retry attempt"},
		{"several retries", 3, "", "Aborted after 3 retry attempts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &InteractiveMode{
				chatContainer: tui.NewContainer(),
				tuiInst:       tui.NewWithOutput(io.Discard, 120, 40),
				statusLine:    NewFooterComponent(nil, "", nil),
				toolByID:      make(map[string]*tui.ToolExecutionComponent),
				toolStarts:    make(map[string]time.Time),
				pendingArgs:   make(map[int]*pendingToolArg),
			}
			session := &recordingCompactHandle{retryAttempt: tc.attempts}
			m.opts.SessionHandle = session
			msg := agent.AgentMessage{Assistant: &agent.AssistantMessage{Role: agent.RoleAssistant, StopReason: ai.StopReasonAborted, ErrorMessage: tc.provider}}
			toolPartial := &ai.AssistantMessage{Content: []ai.AssistantContentBlock{
				ai.ToolCall{ID: "tc_1", Name: "read", Arguments: ai.JsonObject{"path": "foo.go"}},
			}, StopReason: ai.StopReasonPending}
			var comp *tui.ToolExecutionComponent
			for _, ev := range []agent.AgentEvent{
				agent.MessageStartEvent{Message: msg},
				agent.MessageUpdateEvent{Message: msg, AssistantMessageEvent: ai.ToolCallDeltaEvent{ContentIndex: 0, Delta: `{"path":"foo.go"}`, Partial: toolPartial}},
				agent.MessageEndEvent{Message: msg},
			} {
				m.handleSessionEvent(session, ev)
				m.handleAgentEvent(ev)
				if pending := m.toolByID["tc_1"]; pending != nil {
					comp = pending
				}
			}
			if comp == nil {
				t.Fatal("expected tool component tc_1 to be created during streaming")
			}
			if got := msg.Assistant.ErrorMessage; got != tc.want {
				t.Errorf("the message's errorMessage = %q, want %q", got, tc.want)
			}
			if got := stripANSITest(strings.Join(comp.Render(80), "\n")); !strings.Contains(got, tc.want) {
				t.Errorf("tool component = %q, want %q", got, tc.want)
			}
			if got := stripANSITest(strings.Join(m.chatContainer.Render(100), "\n")); strings.Count(got, tc.want) < 2 {
				t.Errorf("assistant block and tool component should both show %q:\n%s", tc.want, got)
			}
		})
	}
}

// A tool still running when the user aborts (Esc) must be frozen immediately,
// not only at agent_end. A hung tool (ssh that ignores the cancelled context)
// does not emit ToolExecutionEnd promptly, so before this fix its component
// kept recomputing the live "Elapsed X.Xs" footer on every render; once the
// block had scrolled above the viewport each recompute forced a full clearing
// repaint (the flicker after Esc). finalizeRunningTools freezes it at abort
// time. Pre-fix (no finalize in the abort dispatch) this test's Render still
// shows "Elapsed" and State stays ToolStateRunning.
func TestInteractiveMode_FinalizeRunningTools_FreezesElapsed(t *testing.T) {
	running := newToolCardForTest("bash", "$ ssh host 'sleep 999'")
	running.MarkExecutionStarted()
	running.StartedAt = time.Now().Add(-437 * time.Second) // long-running, scrolled off
	running.SetStreaming("partial output line")
	if running.State != tui.ToolStateRunning ||
		!strings.Contains(strings.Join(running.Render(80), "\n"), "Elapsed") {
		t.Fatal("precondition: bash tool must be Running with a live Elapsed line")
	}

	// A read tool that already completed must be left untouched (no-op).
	done := newToolCardForTest("read", "read x.go")
	done.SetResult("contents", false, 2*time.Second)

	m := &InteractiveMode{
		toolByID:   map[string]*tui.ToolExecutionComponent{"tc_run": running, "tc_done": done},
		toolStarts: map[string]time.Time{"tc_run": time.Now().Add(-437 * time.Second)},
	}

	m.finalizeRunningTools()

	if running.State == tui.ToolStateRunning {
		t.Error("finalizeRunningTools must transition the running bash tool out of Running")
	}
	if got := strings.Join(running.Render(80), "\n"); strings.Contains(got, "Elapsed") {
		t.Errorf("frozen tool must not render a live Elapsed footer, got:\n%s", got)
	}
	if got := strings.Join(running.Render(80), "\n"); !strings.Contains(got, "partial output line") {
		t.Errorf("partial streamed output must be preserved, got:\n%s", got)
	}
	if done.State != tui.ToolStateDone {
		t.Errorf("already-terminal tool must be left untouched; state=%d", done.State)
	}
	if !running.Aborted() || done.Aborted() {
		t.Errorf("aborted marks: running=%t done=%t", running.Aborted(), done.Aborted())
	}
	if len(m.toolStarts) != 0 {
		t.Errorf("toolStarts must be drained after finalize; have %d", len(m.toolStarts))
	}
}

// End-to-end: pressing Esc while a bash tool runs routes through the real
// dispatchKey → outcomeAbort path and freezes the tool. Guards the production
// wiring, not just the helper.
func TestInteractiveMode_EscAbortFreezesRunningTool(t *testing.T) {
	ctx := context.Background()
	running := newToolCardForTest("bash", "$ ssh host 'sleep 999'")
	running.MarkExecutionStarted()
	running.StartedAt = time.Now().Add(-120 * time.Second)

	abortCtx, abortFn := context.WithCancel(ctx)
	m := &InteractiveMode{
		tuiInst:     tui.NewWithOutput(io.Discard, 120, 40),
		editor:      tui.NewEditor(),
		keybindings: DefaultKeybindingsManager(),
		isIdle:      false, // agent working → Esc means abort
		abortCtx:    abortCtx,
		abortFn:     abortFn,
		toolByID:    map[string]*tui.ToolExecutionComponent{"tc_run": running},
		toolStarts:  map[string]time.Time{"tc_run": time.Now().Add(-120 * time.Second)},
	}

	if err := m.dispatchKey(ctx, "\x1b"); err != nil {
		t.Fatalf("dispatchKey(Esc) returned error: %v", err)
	}

	if running.State == tui.ToolStateRunning {
		t.Error("Esc abort must freeze the running tool immediately")
	}
	if got := strings.Join(running.Render(80), "\n"); strings.Contains(got, "Elapsed") {
		t.Errorf("Esc abort must stop the live Elapsed footer, got:\n%s", got)
	}
	select {
	case <-abortCtx.Done():
	default:
		t.Error("Esc abort must cancel the in-flight abort context")
	}
}

func TestInteractiveMode_EscCancelsCompactionWhileAgentIsIdle(t *testing.T) {
	handle := &recordingCompactHandle{}
	m := &InteractiveMode{
		tuiInst:      tui.NewWithOutput(io.Discard, 120, 40),
		editor:       tui.NewEditor(),
		keybindings:  DefaultKeybindingsManager(),
		isIdle:       true,
		isCompacting: true,
		opts:         InteractiveModeOptions{SessionHandle: handle},
	}
	if err := m.dispatchKey(context.Background(), "\x1b"); err != nil {
		t.Fatal(err)
	}
	if handle.abortCompactionCount != 1 {
		t.Fatalf("AbortCompaction calls = %d, want 1", handle.abortCompactionCount)
	}
}

// While compaction runs Pi keeps the editor active, and CustomEditor runs the replaced onEscape only when no autocomplete is showing
// (custom-editor.ts:106-116, interactive-mode.ts:3678): Escape over an open autocomplete closes it and the compaction continues.
func TestInteractiveMode_EscapeClosesAutocompleteDuringCompactionWithoutAborting(t *testing.T) {
	handle := &recordingCompactHandle{}
	m := &InteractiveMode{
		tuiInst:      tui.NewWithOutput(io.Discard, 120, 40),
		editor:       tui.NewEditor(),
		keybindings:  DefaultKeybindingsManager(),
		isIdle:       true,
		isCompacting: true,
		opts:         InteractiveModeOptions{SessionHandle: handle},
	}
	m.editor.SetAutocomplete(tui.NewSlashOnlyProvider([]tui.SlashCommand{{Name: "settings"}}))
	if err := m.dispatchKey(context.Background(), "/"); err != nil {
		t.Fatal(err)
	}
	if !m.editor.AutocompleteOpen() {
		t.Fatal("slash input did not open autocomplete")
	}
	if err := m.dispatchKey(context.Background(), "\x1b"); err != nil {
		t.Fatal(err)
	}
	if handle.abortCompactionCount != 0 || m.editor.AutocompleteOpen() || m.editor.Text() != "/" {
		t.Fatalf("Escape over autocomplete: AbortCompaction calls = %d, autocomplete open = %v, text = %q; want 0, closed, \"/\"",
			handle.abortCompactionCount, m.editor.AutocompleteOpen(), m.editor.Text())
	}
	if err := m.dispatchKey(context.Background(), "\x1b"); err != nil {
		t.Fatal(err)
	}
	if handle.abortCompactionCount != 1 {
		t.Fatalf("Escape with no autocomplete: AbortCompaction calls = %d, want 1", handle.abortCompactionCount)
	}
}

// compaction_start replaces the editor's Escape with abortCompaction and compaction_end restores the previous handler
// (interactive-mode.ts:3672-3693): Escape aborts only between the two events.
func TestInteractiveMode_EscapeAbortsCompactionOnlyBetweenStartAndEnd(t *testing.T) {
	handle := &recordingCompactHandle{}
	m := &InteractiveMode{
		chatContainer:   tui.NewContainer(),
		statusContainer: tui.NewContainer(),
		tuiInst:         tui.NewWithOutput(io.Discard, 120, 40),
		statusLine:      NewFooterComponent(nil, "", nil),
		editor:          tui.NewEditor(),
		keybindings:     DefaultKeybindingsManager(),
		isIdle:          true,
		opts:            InteractiveModeOptions{SessionHandle: handle},
	}
	m.editor.SetText("draft") // an empty idle editor's double Escape would open the tree selector
	escape := func() {
		t.Helper()
		if err := m.dispatchKey(context.Background(), "\x1b"); err != nil {
			t.Fatal(err)
		}
	}
	escape()
	if handle.abortCompactionCount != 0 {
		t.Fatalf("Escape before compaction aborted it %d times", handle.abortCompactionCount)
	}
	m.handleAgentEvent(agent.CompactionStartEvent{Reason: "manual"})
	escape()
	if handle.abortCompactionCount != 1 {
		t.Fatalf("Escape during compaction: AbortCompaction calls = %d, want 1", handle.abortCompactionCount)
	}
	m.handleAgentEvent(agent.CompactionEndEvent{Reason: "manual", Aborted: true})
	escape()
	if handle.abortCompactionCount != 1 {
		t.Fatalf("Escape after compaction_end aborted again: %d calls", handle.abortCompactionCount)
	}
}

func TestInteractiveMode_ManualCompactionCancellationPersistsInConversation(t *testing.T) {
	chat := tui.NewContainer()
	m := &InteractiveMode{
		chatContainer:   chat,
		statusContainer: tui.NewContainer(),
		tuiInst:         tui.NewWithOutput(io.Discard, 120, 40),
		statusLine:      NewFooterComponent(nil, "", nil),
		isCompacting:    true,
	}
	m.handleAgentEvent(agent.CompactionEndEvent{Reason: "manual", Aborted: true})
	if got := strings.Join(chat.Render(120), "\n"); !strings.Contains(got, "Error: Compaction cancelled") {
		t.Fatalf("manual cancellation was not retained in conversation: %q", got)
	}
}

// Local slash commands (/model, /session, /help, ...) must dispatch immediately
// during compaction, mirroring upstream where the builtin command if-chain runs
// before the isCompacting queue. Only model-bound input (plain prompts, unknown
// slashes forwarded to the LLM) is queued. Before the fix the gate queued every
// non-bash input, so "/session" showed up as a "Steering:" message and stalled
// until compaction finished.
// Upstream renders the prompt from the agent's message_start event, which
// prompt() reaches only after every before_agent_start handler completes.
func TestInteractiveMode_RendersPromptAfterBeforeAgentStartHook(t *testing.T) {
	dir := t.TempDir()
	seen := make(chan capturedStreamRequest, 1)
	provider := captureStreamOptionsProvider{seen: seen}
	model := &ai.Model{
		ID:           "capture-1",
		DisplayName:  "capture-1",
		Provider:     provider,
		Capabilities: ai.ModelCapabilities{ContextWindow: 8000},
	}
	started := make(chan struct{})
	unblock := make(chan struct{})
	var closed atomic.Bool
	fresh := makeFreshWithHandler(t, EventBeforeAgentStart, func() {
		if closed.CompareAndSwap(false, true) {
			close(started)
		}
		<-unblock
	})
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: dir, Model: model})
	m.chatContainer = tui.NewContainer()
	m.statusContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.tuiInst = tui.NewWithOutput(io.Discard, 100, 30)
	m.editor = tui.NewEditor()
	m.statusLine = NewFooterComponent(model, "", nil)
	events := make(chan agent.AgentEvent, 256)
	m.agent = mustNewAgent(agent.AgentOptions{Model: model, EventCh: events})
	m.newRunner = fresh
	m.runCtx = context.Background()
	m.abortCtx = context.Background()
	m.abortFn = func() {}

	m.handleSubmit(context.Background(), "render after hook")

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(unblock)
		t.Fatal("before_agent_start did not run")
	}
	if rendered := strings.Join(m.chatContainer.Render(100), "\n"); strings.Contains(rendered, "render after hook") {
		close(unblock)
		t.Fatalf("prompt rendered while before_agent_start was still running; got:\n%s", rendered)
	}
	select {
	case <-seen:
		close(unblock)
		t.Fatal("provider request started before before_agent_start completed")
	default:
	}
	close(unblock)
	select {
	case opts := <-seen:
		if got := lastUserMessageText(t, opts.Messages); got != "render after hook" {
			t.Fatalf("provider prompt = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("provider was not called after before_agent_start completed")
	}
	handleUserMessageStart(t, m, events)
	if rendered := strings.Join(m.chatContainer.Render(100), "\n"); !strings.Contains(rendered, "render after hook") {
		t.Fatalf("prompt did not render from message_start; got:\n%s", rendered)
	}
}

// handleUserMessageStart feeds the agent's first user message_start event to
// the mode, as the interactive event loop does.
func handleUserMessageStart(t *testing.T, m *InteractiveMode, events <-chan agent.AgentEvent) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case event := <-events:
			if start, ok := event.(agent.MessageStartEvent); ok && start.Message.User != nil {
				m.handleAgentEvent(start)
				return
			}
		case <-deadline:
			t.Fatal("agent emitted no user message_start")
		}
	}
}

func TestInteractiveMode_PrePromptCompactionRunsBeforeBeforeAgentStart(t *testing.T) {
	dir := t.TempDir()
	seen := make(chan capturedStreamRequest, 1)
	provider := captureStreamOptionsProvider{seen: seen}
	model := &ai.Model{
		ID:           "capture-1",
		DisplayName:  "capture-1",
		Provider:     provider,
		Capabilities: ai.ModelCapabilities{ContextWindow: 20000},
	}
	handle := &recordingCompactHandle{}
	compactsSeenByHook := make(chan int, 1)
	unblock := make(chan struct{})
	fresh := makeFreshWithHandler(t, EventBeforeAgentStart, func() {
		compactsSeenByHook <- handle.compactCount
		<-unblock
	})
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: dir, Model: model, SessionHandle: handle})
	m.chatContainer = tui.NewContainer()
	m.statusContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.tuiInst = tui.NewWithOutput(io.Discard, 100, 30)
	m.editor = tui.NewEditor()
	m.statusLine = NewFooterComponent(model, "", nil)
	m.agent = mustNewAgent(agent.AgentOptions{Model: model})
	m.agent.SetMessages([]agent.AgentMessage{
		mkUserMsg("previous"),
		{Assistant: &agent.AssistantMessage{
			Role:       agent.RoleAssistant,
			Content:    []ai.AssistantContentBlock{ai.TextContent{Text: "large"}},
			StopReason: "stop",
			Usage:      &ai.Usage{Input: 20000, Output: 1},
		}},
	})
	handle.agent = m.agent
	m.newRunner = fresh
	m.runCtx = context.Background()
	m.abortCtx = context.Background()
	m.abortFn = func() {}

	m.handleSubmit(context.Background(), "next prompt")

	select {
	case got := <-compactsSeenByHook:
		if got != 1 {
			close(unblock)
			t.Fatalf("before_agent_start saw compactCount=%d, want 1", got)
		}
	case <-time.After(2 * time.Second):
		close(unblock)
		t.Fatal("before_agent_start did not run")
	}
	select {
	case <-seen:
		close(unblock)
		t.Fatal("provider request started before before_agent_start completed")
	default:
	}
	close(unblock)
	select {
	case <-seen:
	case <-time.After(2 * time.Second):
		t.Fatal("provider was not called after hook completed")
	}
}

func TestInteractiveMode_CompactionLetsLocalSlashCommandsThrough(t *testing.T) {
	ctx := context.Background()
	var ran bool
	reg := NewSlashRegistry()
	reg.Register(BuiltinSlashCommand{
		Name:        "pingtest",
		Description: "test-only local command",
		Handler:     func(_ *SlashContext) error { ran = true; return nil },
	})
	m := &InteractiveMode{
		isCompacting:             true,
		slashRegistry:            reg,
		chatContainer:            tui.NewContainer(),
		pendingMessagesContainer: tui.NewContainer(),
		tuiInst:                  tui.NewWithOutput(io.Discard, 120, 40),
		editor:                   tui.NewEditor(),
		statusLine:               NewFooterComponent(nil, "", nil),
		agent:                    mustNewAgent(agent.AgentOptions{}),
		keybindings:              DefaultKeybindingsManager(),
	}

	// A resolvable local command runs now and is not queued.
	m.handleSubmit(ctx, "/pingtest")
	if !ran {
		t.Error("a resolvable slash command must dispatch during compaction, not queue")
	}
	if len(m.compactionQueue) != 0 {
		t.Errorf("slash command must not be queued during compaction; queue=%v", m.compactionQueue)
	}

	// A plain message is still queued for after compaction.
	m.handleSubmit(ctx, "please refactor this")
	if got := m.compactionQueue; len(got) != 1 || got[0].text != "please refactor this" || got[0].mode != compactionQueueSteer {
		t.Errorf("plain message must queue during compaction; queue=%v", got)
	}

	// An unknown /slash (forwarded to the LLM) is queued too.
	m.handleSubmit(ctx, "/notacommand xyz")
	if got := m.compactionQueue; len(got) != 2 || got[1].text != "/notacommand xyz" || got[1].mode != compactionQueueSteer {
		t.Errorf("unknown slash must queue (forwarded to LLM after compaction); queue=%v", got)
	}
}

type capturedStreamRequest struct {
	ai.StreamOptions
	Messages []ai.Message
}

type captureStreamOptionsProvider struct {
	seen chan capturedStreamRequest
}

func (p captureStreamOptionsProvider) ID() string { return "capture" }

func (p captureStreamOptionsProvider) Stream(_ context.Context, transcript ai.TranscriptContext, options ai.StreamOptions) (*ai.AssistantMessageEventStream, error) {
	p.seen <- capturedStreamRequest{StreamOptions: options, Messages: transcript.Messages()}
	partial := &ai.AssistantMessage{Provider: p.ID(), Model: "capture", StopReason: ai.StopReasonPending}
	final := &ai.AssistantMessage{Provider: p.ID(), Model: "capture", StopReason: ai.StopReasonStop}
	stream := ai.NewAssistantMessageEventStream()
	if err := stream.Push(ai.StartEvent{Partial: partial}); err != nil {
		return nil, err
	}
	if err := stream.Push(ai.DoneEvent{Reason: ai.StopReasonStop, Message: final}); err != nil {
		return nil, err
	}
	return stream, nil
}

func (p captureStreamOptionsProvider) Close() error { return nil }

func lastUserMessageText(t *testing.T, messages []ai.Message) string {
	t.Helper()
	if len(messages) == 0 {
		t.Fatal("provider received no messages")
	}
	last, ok := messages[len(messages)-1].(ai.UserMessage)
	if !ok {
		t.Fatalf("last provider message = %T, want ai.UserMessage", messages[len(messages)-1])
	}
	switch content := last.Content.(type) {
	case ai.UserText:
		return string(content)
	case ai.UserContentBlocks:
		for _, block := range content {
			if text, ok := block.(ai.TextContent); ok {
				return text.Text
			}
		}
	}
	t.Fatal("last provider user message had no text block")
	return ""
}

func TestInteractiveMode_EnterDuringCompactionUsesCompactionQueue(t *testing.T) {
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: t.TempDir()})
	m.chatContainer = tui.NewContainer()
	m.statusContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.tuiInst = tui.NewWithOutput(io.Discard, 100, 30)
	m.statusLine = NewFooterComponent(nil, "", nil)
	m.editor = tui.NewEditor()
	m.agent = mustNewAgent(agent.AgentOptions{})
	m.keybindings = DefaultKeybindingsManager()
	m.isCompacting = true
	m.isIdle = true
	m.editor.SetText("send after compaction")

	if err := m.dispatchKey(context.Background(), "\r"); err != nil {
		t.Fatal(err)
	}

	if got := m.compactionQueue; len(got) != 1 || got[0].text != "send after compaction" || got[0].mode != compactionQueueSteer {
		t.Fatalf("Enter during compaction queued %v, want one compaction steering message", got)
	}
	steering, followUps := m.agent.PendingMessages()
	if len(steering) != 0 || len(followUps) != 0 {
		t.Fatalf("Enter during compaction leaked into agent queues: steering=%v followUps=%v", steering, followUps)
	}
}

func TestInteractiveMode_QueuedEnterSendsAfterCompactionEnd(t *testing.T) {
	seen := make(chan capturedStreamRequest, 1)
	model := &ai.Model{
		ID:           "capture-compaction-enter",
		DisplayName:  "capture-compaction-enter",
		Provider:     captureStreamOptionsProvider{seen: seen},
		Capabilities: ai.ModelCapabilities{ContextWindow: 8000},
	}
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: t.TempDir(), Model: model})
	m.chatContainer = tui.NewContainer()
	m.statusContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.tuiInst = tui.NewWithOutput(io.Discard, 100, 30)
	m.statusLine = NewFooterComponent(model, "", nil)
	m.editor = tui.NewEditor()
	m.agent = mustNewAgent(agent.AgentOptions{Model: model})
	m.keybindings = DefaultKeybindingsManager()
	m.runCtx = context.Background()
	m.abortCtx, m.abortFn = context.WithCancel(m.runCtx)
	m.isCompacting = true
	m.isIdle = true
	m.editor.SetText("send after compaction")

	if err := m.dispatchKey(context.Background(), "\r"); err != nil {
		t.Fatal(err)
	}
	m.handleAgentEvent(agent.CompactionEndEvent{Aborted: true, Reason: "manual"})

	select {
	case options := <-seen:
		if got := lastUserMessageText(t, options.Messages); got != "send after compaction" {
			t.Fatalf("post-compaction turn started with %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("message entered during compaction did not start automatically after compaction ended")
	}
}

// D-H: a message queued while compaction runs must be SENT when compaction
// ends. The agent is idle at compaction_end, so the old steer-only flush
// enqueued into a steering queue that no running loop drains: the message was
// silently dropped. The fix starts a turn with the first queued message.
// Before the fix this test times out (provider never called).
func TestInteractiveMode_CompactionQueueFlushStartsTurn(t *testing.T) {
	dir := t.TempDir()
	seen := make(chan capturedStreamRequest, 1)
	provider := captureStreamOptionsProvider{seen: seen}
	model := &ai.Model{
		ID:           "capture-1",
		DisplayName:  "capture-1",
		Provider:     provider,
		Capabilities: ai.ModelCapabilities{ContextWindow: 8000},
	}
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: dir, Model: model})
	m.chatContainer = tui.NewContainer()
	m.statusContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.tuiInst = tui.NewWithOutput(io.Discard, 100, 30)
	m.statusLine = NewFooterComponent(model, "", nil)
	m.agent = mustNewAgent(agent.AgentOptions{Model: model})
	m.runCtx = context.Background()
	m.abortCtx = context.Background()
	m.abortFn = func() {}

	m.compactionQueue = []compactionQueuedMessage{{text: "queued during compaction", mode: compactionQueueSteer}}
	m.flushCompactionQueue(m.runCtx, false)

	select {
	case opts := <-seen:
		if got := lastUserMessageText(t, opts.Messages); got != "queued during compaction" {
			t.Fatalf("turn started with wrong prompt: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("flush did not start a turn: queued message was dropped")
	}
	if len(m.compactionQueue) != 0 {
		t.Fatalf("queue should be cleared after flush, got %v", m.compactionQueue)
	}
}

func TestAC49CompactionEndWillRetryQueuesMessageForRetryTurn(t *testing.T) {
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: t.TempDir()})
	m.chatContainer = tui.NewContainer()
	m.statusContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.tuiInst = tui.NewWithOutput(io.Discard, 100, 30)
	m.statusLine = NewFooterComponent(nil, "", nil)
	m.agent = mustNewAgent(agent.AgentOptions{})
	m.keybindings = DefaultKeybindingsManager()
	m.runCtx = context.Background()
	m.isCompacting = true
	m.compactionQueue = []compactionQueuedMessage{
		{text: "steer after retry compaction", mode: compactionQueueSteer},
		{text: "follow up after retry compaction", mode: compactionQueueFollowUp},
	}

	m.handleAgentEvent(agent.CompactionEndEvent{Aborted: true, Reason: "auto", WillRetry: true})

	steering, followUps := m.agent.PendingMessages()
	if len(steering) != 1 || len(followUps) != 1 {
		t.Fatalf("retry queue = steering:%v followUps:%v", steering, followUps)
	}
	if got := extractAgentMessageText(steering[0]); got != "steer after retry compaction" {
		t.Fatalf("retry queued message = %q", got)
	}
	if got := extractAgentMessageText(followUps[0]); got != "follow up after retry compaction" {
		t.Fatalf("retry follow-up message = %q", got)
	}
	if len(m.compactionQueue) != 0 {
		t.Fatalf("compaction queue was not drained: %v", m.compactionQueue)
	}
}

// TestInteractiveMode_CompactionQueueFlushSkipsTurnWhenBusy verifies the
// isIdle guard: when a turn is already running (auto-compaction fired
// mid-turn), flushing must NOT start a second concurrent turn: it steers the
// queued messages instead. Starting a second turn would race the agent loop.
func TestInteractiveMode_CompactionQueueFirstFollowUpPreservesModeWhenTurnSettles(t *testing.T) {
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: t.TempDir()})
	m.chatContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.tuiInst = tui.NewWithOutput(io.Discard, 100, 30)
	m.statusLine = NewFooterComponent(nil, "", nil)
	m.agent = mustNewAgent(agent.AgentOptions{})
	m.keybindings = DefaultKeybindingsManager()
	m.runCtx = context.Background()
	m.turnActive.Store(true)
	m.compactionQueue = []compactionQueuedMessage{{text: "follow after compact", mode: compactionQueueFollowUp}}

	m.flushCompactionQueue(m.runCtx, false)
	steering, followUps := m.agent.PendingMessages()
	if len(steering) != 0 || len(followUps) != 1 || extractAgentMessageText(followUps[0]) != "follow after compact" {
		t.Fatalf("first queued follow-up lost mode: steering=%v followUps=%v", steering, followUps)
	}
}

func TestInteractiveMode_CompactionQueueFlushSkipsTurnWhenBusy(t *testing.T) {
	dir := t.TempDir()
	seen := make(chan capturedStreamRequest, 1)
	provider := captureStreamOptionsProvider{seen: seen}
	model := &ai.Model{
		ID:           "capture-1",
		DisplayName:  "capture-1",
		Provider:     provider,
		Capabilities: ai.ModelCapabilities{ContextWindow: 8000},
	}
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: dir, Model: model})
	m.chatContainer = tui.NewContainer()
	m.statusContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.tuiInst = tui.NewWithOutput(io.Discard, 100, 30)
	m.statusLine = NewFooterComponent(model, "", nil)
	m.agent = mustNewAgent(agent.AgentOptions{Model: model})
	m.keybindings = DefaultKeybindingsManager()
	m.runCtx = context.Background()
	m.abortCtx = context.Background()
	m.abortFn = func() {}

	// Simulate an in-flight turn. turnActive is what "a turn is running" means:
	// it marks exactly the interval in which a run goroutine exists to drain the
	// steering queue. Setting only isIdle described the state auto-compaction
	// leaves *after* a turn ends, where steering strands the message.
	m.keybindings = DefaultKeybindingsManager()
	m.isIdle = false
	m.turnActive.Store(true)
	m.compactionQueue = []compactionQueuedMessage{{text: "queued mid-turn", mode: compactionQueueSteer}}
	m.flushCompactionQueue(m.runCtx, false)

	select {
	case <-seen:
		t.Fatal("flush started a concurrent turn while a turn was running")
	case <-time.After(300 * time.Millisecond):
		// Expected: steered, no new Send.
	}
	if len(m.compactionQueue) != 0 {
		t.Fatalf("queue should be cleared after flush, got %v", m.compactionQueue)
	}
}

// recordingCompactHandle is a minimal InteractiveSessionHandle that records
// compaction requests, so the mode's calls into the Session can be asserted
// without a live model. Its run loop only continues from queued input: retry
// and compaction decisions belong to coding.Session and are tested there.
type recordingCompactHandle struct {
	lastAssistant        *string
	progress             *compactprogress.Progress
	agent                *agent.Agent
	thinkingSettings     *SettingsManager
	inner                *Session
	compactCount         int
	abortCompactionCount int
	abortRetryCount      int
	retryAttempt         int
	cacheWarming         *CacheWarmingStatus
	bashRecordErr        error
	cacheWarmingModes    []CacheWarmingMode
	agentSettledCount    int
	cycleResults         []*ModelCycleResult
	cycleDirections      []string
	cycleOptions         [][]ModelMutationOptions
	cycled, switched     []*ai.Model
	scopedModels         []extension.ScopedModel
	available            []*ai.Model
	compacted            []*extension.CompactOptions
	streaming            bool
	deferred             []agent.AgentMessage
	flushedDeferred      []agent.AgentMessage
}

func (h *recordingCompactHandle) CycleModel(direction string, options ...ModelMutationOptions) (*ModelCycleResult, error) {
	h.cycleDirections = append(h.cycleDirections, direction)
	h.cycleOptions = append(h.cycleOptions, options)
	index := len(h.cycled)
	if index >= len(h.cycleResults) || h.cycleResults[index] == nil {
		return nil, nil
	}
	result := h.cycleResults[index]
	h.cycled = append(h.cycled, result.Model)
	return result, nil
}

// BeginModelCycleOnMain records the cycle as its prefix; the fake has no notifications to await.
func (h *recordingCompactHandle) BeginModelCycleOnMain(_ context.Context, direction string, options ModelMutationOptions) (*ModelCycleResult, func(), error) {
	var mutation []ModelMutationOptions
	if options != (ModelMutationOptions{}) {
		mutation = append(mutation, options)
	}
	result, err := h.CycleModel(direction, mutation...)
	return result, nil, err
}
func (h *recordingCompactHandle) LastAssistantText() *string { return h.lastAssistant }

func (h *recordingCompactHandle) AvailableModelSnapshot() []*ai.Model { return h.available }

func (h *recordingCompactHandle) ScopedModels() []extension.ScopedModel {
	return h.scopedModels
}
func (h *recordingCompactHandle) SetScopedModels(models []extension.ScopedModel) {
	h.scopedModels = models
}
func (h *recordingCompactHandle) ExtensionCompact(options *extension.CompactOptions) {
	h.compacted = append(h.compacted, options)
}

func (h *recordingCompactHandle) IsIdle() bool { return h.agent == nil || !h.agent.IsStreaming() }
func (h *recordingCompactHandle) WaitForIdle(ctx context.Context) error {
	if h.agent == nil {
		return ctx.Err()
	}
	aborted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { h.agent.Abort(); close(aborted) })
	h.agent.WaitForIdle()
	if !stop() {
		<-aborted
	}
	return ctx.Err()
}

func (h *recordingCompactHandle) CacheWarmingStatus() *CacheWarmingStatus { return h.cacheWarming }
func (h *recordingCompactHandle) SetCacheWarmingMode(mode CacheWarmingMode) error {
	h.cacheWarmingModes = append(h.cacheWarmingModes, mode)
	return nil
}
func (h *recordingCompactHandle) OnAgentSettled() { h.agentSettledCount++ }

func (h *recordingCompactHandle) DeferCustomMessage(message agent.AgentMessage) bool {
	if !h.streaming {
		return false
	}
	h.deferred = append(h.deferred, message)
	return true
}
func (h *recordingCompactHandle) HasDeferredCustomMessages() bool { return len(h.deferred) > 0 }
func (h *recordingCompactHandle) FlushDeferredCustomMessages() error {
	h.flushedDeferred = append(h.flushedDeferred, h.deferred...)
	h.deferred = nil
	return nil
}

func (h *recordingCompactHandle) Agent() *agent.Agent             { return h.agent }
func (h *recordingCompactHandle) Inner() *Session                 { return h.inner }
func (h *recordingCompactHandle) Events() <-chan agent.AgentEvent { return nil }
func (h *recordingCompactHandle) CompactionStreamedTokens() int64 {
	if h.progress == nil {
		return 0
	}
	return int64(h.progress.Tokens())
}
func (h *recordingCompactHandle) SubscribeFunc(func(agent.AgentEvent)) func() {
	return func() {}
}
func (h *recordingCompactHandle) SetModel(model *ai.Model, options ...ModelMutationOptions) error {
	h.switched = append(h.switched, model)
	h.appendPersistedDefaultToScope(model, options)
	return nil
}

// appendPersistedDefaultToScope models Session.SetModel adding a persisted default to a nonempty scope (agent-session.ts:_addPersistedDefaultToNonEmptyScope).
func (h *recordingCompactHandle) appendPersistedDefaultToScope(model *ai.Model, options []ModelMutationOptions) {
	if len(options) == 0 || !options[0].Persist || len(h.scopedModels) == 0 {
		return
	}
	if !slices.ContainsFunc(h.scopedModels, func(entry extension.ScopedModel) bool { return ai.ModelsAreEqual(entry.Model, model) }) {
		h.scopedModels = append(h.scopedModels, extension.ScopedModel{Model: model})
	}
}
func (h *recordingCompactHandle) ExtensionSetModelOnMain(_ context.Context, model *ai.Model, dispatch func(func() error) error) (bool, error) {
	return true, dispatch(func() error { return h.SetModel(model) })
}
func (h *recordingCompactHandle) SetModelOnMain(_ context.Context, model *ai.Model, options ModelMutationOptions, dispatch func(func() error) error) error {
	return dispatch(func() error { return h.SetModel(model, options) })
}
func (h *recordingCompactHandle) SetSessionName(name string) error {
	_, err := h.inner.AppendSessionInfo(name)
	return err
}

func (h *recordingCompactHandle) SetThinkingLevelOnMain(level ai.ModelThinkingLevel, options ModelMutationOptions, dispatch func(func() error) error) error {
	return dispatch(func() error { return h.SetThinkingLevel(level, options) })
}

func (h *recordingCompactHandle) SetThinkingLevel(level ai.ModelThinkingLevel, options ...ModelMutationOptions) error {
	previous := h.agent.ThinkingLevel()
	effective := ai.ClampThinkingLevel(h.agent.Model(), level)
	h.agent.SetThinkingLevel(effective)
	if len(options) > 0 && options[0].Persist && h.thinkingSettings != nil {
		if err := h.thinkingSettings.SetDefaultThinkingLevel(ai.ThinkingLevel(level)); err != nil {
			return err
		}
	}
	if h.inner != nil && effective != previous {
		_, err := h.inner.AppendThinkingLevelChange(string(effective))
		return err
	}
	return nil
}
func (h *recordingCompactHandle) StreamModel(_ context.Context, _ *ai.Model, _ ai.Context, _ ai.StreamOptions) *ai.AssistantMessageEventStream {
	return completedTestStream("recording")
}
func (h *recordingCompactHandle) AbortCompaction() { h.abortCompactionCount++ }
func (h *recordingCompactHandle) CheckPromptCompaction(context.Context) error {
	h.compactCount++
	return nil
}
func (h *recordingCompactHandle) RunAgentPrompt(ctx context.Context, start func(context.Context) ([]agent.AgentMessage, error)) ([]agent.AgentMessage, error) {
	messages, err := start(ctx)
	for err == nil && ctx.Err() == nil && h.agent.HasQueuedMessages() {
		messages, err = h.agent.ContinueMessages(ctx)
	}
	return messages, err
}
func (h *recordingCompactHandle) RunInputHandlers(ctx context.Context, text string, images []ai.ImageContent, source extension.InputSource, behavior string) (string, []ai.ImageContent, bool, error) {
	return text, images, false, nil
}
func (h *recordingCompactHandle) AbortRetry()         { h.abortRetryCount++ }
func (h *recordingCompactHandle) AbortBranchSummary() {}
func (h *recordingCompactHandle) RetryAttempt() int   { return h.retryAttempt }
func (h *recordingCompactHandle) ExportToJsonl(outputPath string) (string, error) {
	return ExportSessionToJsonl(h.inner, outputPath, nil)
}
func (h *recordingCompactHandle) ReplaceInner(s *Session) { h.inner = s }

// QueuedUserMessage builds the plain user message a Session builds for text without images.
func (h *recordingCompactHandle) QueuedUserMessage(text string, images []ai.ImageContent) agent.AgentMessage {
	return agent.AgentMessage{User: &agent.UserMessage{Role: agent.RoleUser, Content: promptContent(text, images), Timestamp: time.Now().UnixMilli()}}
}

// RecordUserBashResult appends to the inner Session, or returns bashRecordErr, as coding.Session.recordBashResult does when idle.
func (h *recordingCompactHandle) RecordUserBashResult(command string, result BashResult, excludeFromContext bool) error {
	if h.bashRecordErr != nil {
		return h.bashRecordErr
	}
	if h.inner == nil {
		return nil
	}
	_, err := h.inner.AppendBashExecution(BashExecutionMessage{
		Role: "bashExecution", Command: command, Output: result.Output, ExitCode: result.ExitCode,
		Cancelled: result.Cancelled, Truncated: result.Truncated, FullOutputPath: result.FullOutputPath,
		ExcludeFromContext: &excludeFromContext, Timestamp: time.Now().UnixMilli(),
	})
	return err
}
func (h *recordingCompactHandle) NavigateTreeHandle(_ context.Context, _ string, _ NavigateTreeOptions) (NavigateTreeResult, error) {
	return NavigateTreeResult{}, nil
}
func (h *recordingCompactHandle) Compact(_ context.Context, _ string) (*CompactionResult, error) {
	h.compactCount++
	return &CompactionResult{}, nil
}

// TestDynamicProviderInModelSurfaces: models from a registered dynamic provider
// (e.g. example-provider, radius) are resolvable and completable in the interactive
// model surfaces, matching upstream's getAvailable()-backed picker. Regression
// for the gap where pig's surfaces used only the static ai.ListModels catalog.
func TestDynamicProviderInModelSurfaces(t *testing.T) {
	dir := t.TempDir()
	reg := NewModelRegistry(dir)
	if err := reg.RegisterExtensionProvider("example-provider", extension.ProviderConfig{
		BaseURL: "https://models.example/v1",
		APIKey:  "tok", // makes the provider count as authed in GetAvailable
		API:     "openai-completions",
		Models:  []extension.ProviderModelConfig{{ID: "test-model", Name: "Test Model"}},
	}); err != nil {
		t.Error(err)
	}
	m := &InteractiveMode{opts: InteractiveModeOptions{ModelRegistry: reg, AgentDir: dir}}

	if spec, ok := m.resolveAvailableModel("example-provider/test-model"); !ok || spec != "example-provider/test-model" {
		t.Fatalf("resolve(example-provider/test-model) = %q,%v want example-provider/test-model,true", spec, ok)
	}
	if spec, ok := m.resolveAvailableModel("test-model"); !ok || spec != "example-provider/test-model" {
		t.Fatalf("resolve(test-model) = %q,%v want example-provider/test-model,true", spec, ok)
	}

	found := false
	for _, c := range m.modelArgCompletions("test") {
		if c.Value == "example-provider/test-model" {
			found = true
		}
	}
	if !found {
		t.Fatal("modelArgCompletions omitted example-provider/test-model")
	}

	// Negative control: a provider with no configured auth is excluded.
	if err := reg.RegisterExtensionProvider("secret-ai", extension.ProviderConfig{
		API:     ai.APIOpenAICompletions,
		BaseURL: "https://secret.example/v1",
		Models:  []extension.ProviderModelConfig{{ID: "hidden", Name: "Hidden"}},
	}); err != nil {
		t.Error(err)
	}
	if _, ok := m.resolveAvailableModel("secret-ai/hidden"); ok {
		t.Fatal("unauthed dynamic provider must not resolve")
	}
}

// newSwitchTuiProbe builds an InteractiveMode hermetically: a buffered renderer
// output, the shared component containers, and an initial renderer mounted as Run would.
func newSwitchTuiProbe(t *testing.T) *InteractiveMode {
	t.Helper()
	model := &ai.Model{ID: "m", DisplayName: "m", Capabilities: ai.ModelCapabilities{ContextWindow: 8000}}
	return newSwitchTuiProbeWithOptions(t, InteractiveModeOptions{CWD: t.TempDir(), Model: model, AgentDir: t.TempDir(), Settings: Settings{}})
}

func newSwitchTuiProbeWithOptions(t *testing.T, opts InteractiveModeOptions) *InteractiveMode {
	t.Helper()
	m := newUnmountedSwitchTuiProbe(t, opts, &bytes.Buffer{})
	m.mountInteractiveTui(true)
	return m
}

// newUnmountedSwitchTuiProbe builds the probe's renderer writing to out without
// mounting it, so a caller can order raw mode before the first mount as Run does.
func newUnmountedSwitchTuiProbe(t *testing.T, opts InteractiveModeOptions, out io.Writer) *InteractiveMode {
	t.Helper()
	// A probe's test may select a theme, and /reload applies the theme of the settings, the system theme when none is set
	// (interactive-mode.ts:6680): the test ends with the theme it began with.
	restoreStartupTheme(t)
	m := NewInteractiveMode(nil, opts)
	m.runCtx = context.Background()
	m.rendererOut = out
	m.editor = tui.NewEditor()
	m.chatContainer = tui.NewContainer()
	m.statusContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.widgetContainer = tui.NewContainer()
	m.editorContainer = tui.NewContainer()
	m.editorContainer.Add(m.editor)
	m.extHeader = newSpecialLinesComponent(func() { m.tuiInst.Render() })
	m.extFooter = newSpecialLinesComponent(func() { m.tuiInst.Render() })
	m.statusLine = NewFooterComponent(opts.Model, "", nil)
	m.createInteractiveTui(m.runCtx)
	m.installRenderDispatcher()
	return m
}

// A message queued during compaction must still be sent when compaction ends
// after a turn has just finished.
//
// isIdle is reset through a queued runOnMain, so it reads stale-false for a
// window after the run goroutine exits. Auto-compaction that runs at the end of
// a turn lands in exactly that window. flushCompactionQueue used isIdle to
// decide whether a turn was running, so it took the steer path, and steering
// only drains inside a running turn: with the goroutine already gone the
// message reached neither the UI nor the session, and a restart lost it.
//
// turnActive is the signal that means what this decision needs, marking exactly
// the interval in which a run goroutine exists to drain the queue.
func TestCompactionFlushStartsTurnWhenIsIdleIsStaleFalse(t *testing.T) {
	dir := t.TempDir()
	seen := make(chan capturedStreamRequest, 1)
	model := &ai.Model{
		ID:           "capture-stale",
		DisplayName:  "capture-stale",
		Provider:     captureStreamOptionsProvider{seen: seen},
		Capabilities: ai.ModelCapabilities{ContextWindow: 8000},
	}
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: dir, Model: model})
	m.chatContainer = tui.NewContainer()
	m.statusContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.tuiInst = tui.NewWithOutput(io.Discard, 100, 30)
	m.statusLine = NewFooterComponent(model, "", nil)
	m.agent = mustNewAgent(agent.AgentOptions{Model: model})
	m.runCtx = context.Background()
	m.abortCtx = context.Background()
	m.abortFn = func() {}

	// The state auto-compaction leaves at the end of a turn: the run goroutine
	// has exited, so nothing will drain a steering queue, but the queued
	// runOnMain that restores isIdle has not run yet.
	m.isIdle = false
	m.turnActive.Store(false)

	m.compactionQueue = []compactionQueuedMessage{{text: "sent after compaction", mode: compactionQueueSteer}}
	m.flushCompactionQueue(m.runCtx, false)

	select {
	case opts := <-seen:
		if got := lastUserMessageText(t, opts.Messages); got != "sent after compaction" {
			t.Fatalf("turn started with wrong prompt: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no turn started: the queued message was stranded in a queue with no goroutine to drain it")
	}
	if len(m.compactionQueue) != 0 {
		t.Fatalf("queue should be cleared after flush, got %v", m.compactionQueue)
	}
}

// Extension-delivered user messages must reach a turn even when the previous
// turn has only just ended.
//
// The run goroutine clears turnActive and only then queues the cleanup that
// restores isIdle, so a UI task landing in that window sees isIdle false with
// no goroutine left to drain a steering queue. Deciding on isIdle sent the
// message to Steer/FollowUp and it was never delivered; deciding on turnActive
// starts a turn, which is what "no turn is running" has to mean.
func TestDeliverUserMessageStartsTurnWhenIsIdleIsStaleFalse(t *testing.T) {
	seen := make(chan capturedStreamRequest, 1)
	model := &ai.Model{
		ID:           "deliver-stale",
		DisplayName:  "deliver-stale",
		Provider:     captureStreamOptionsProvider{seen: seen},
		Capabilities: ai.ModelCapabilities{ContextWindow: 8000},
	}
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: t.TempDir(), Model: model})
	m.chatContainer = tui.NewContainer()
	m.statusContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.tuiInst = tui.NewWithOutput(io.Discard, 100, 30)
	m.statusLine = NewFooterComponent(model, "", nil)
	m.keybindings = DefaultKeybindingsManager()
	m.agent = mustNewAgent(agent.AgentOptions{Model: model})
	m.runCtx = context.Background()
	m.abortCtx = context.Background()
	m.abortFn = func() {}

	// The window after a turn's goroutine exits but before its cleanup runs.
	m.isIdle = false
	m.turnActive.Store(false)

	if err := m.deliverUserMessage("from an extension", extension.DeliverAsFollowUp); err != nil {
		t.Fatalf("deliverUserMessage: %v", err)
	}

	// Drain the UI task the delivery posted, as the main input loop would.
	select {
	case fn := <-m.uiTaskCh:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("no UI task was posted")
	}

	select {
	case opts := <-seen:
		if got := lastUserMessageText(t, opts.Messages); got != "from an extension" {
			t.Fatalf("turn started with wrong prompt: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no turn started: the message was handed to a queue with no goroutine to drain it")
	}
}

// A turn genuinely in flight must absorb the message instead of racing a second
// concurrent turn against the agent loop.
func TestDeliverUserMessageQueuesWhileATurnIsRunning(t *testing.T) {
	seen := make(chan capturedStreamRequest, 1)
	model := &ai.Model{
		ID:           "deliver-running",
		DisplayName:  "deliver-running",
		Provider:     captureStreamOptionsProvider{seen: seen},
		Capabilities: ai.ModelCapabilities{ContextWindow: 8000},
	}
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: t.TempDir(), Model: model})
	m.chatContainer = tui.NewContainer()
	m.statusContainer = tui.NewContainer()
	m.pendingMessagesContainer = tui.NewContainer()
	m.tuiInst = tui.NewWithOutput(io.Discard, 100, 30)
	m.statusLine = NewFooterComponent(model, "", nil)
	m.keybindings = DefaultKeybindingsManager()
	m.agent = mustNewAgent(agent.AgentOptions{Model: model})
	m.runCtx = context.Background()
	m.abortCtx = context.Background()
	m.abortFn = func() {}

	m.isIdle = true // stale in the other direction
	m.turnActive.Store(true)

	if err := m.deliverUserMessage("while running", extension.DeliverAsFollowUp); err != nil {
		t.Fatalf("deliverUserMessage: %v", err)
	}
	select {
	case fn := <-m.uiTaskCh:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("no UI task was posted")
	}

	select {
	case opts := <-seen:
		t.Fatalf("started a concurrent turn while one was running: %q",
			lastUserMessageText(t, opts.Messages))
	case <-time.After(200 * time.Millisecond):
	}
}

// handleDebugCommand (interactive-mode.ts:6941-6965) joins header, lines and messages with "\n" and ends with the empty string, so the file ends with one
// newline after the last message; the time is toISOString (milliseconds) and JSON.stringify writes <, > and & raw.
func TestInteractiveMode_WriteDebugLogFormat(t *testing.T) {
	dir := t.TempDir()
	m := &InteractiveMode{
		chatContainer: tui.NewContainer(),
		tuiInst:       tui.NewWithOutput(io.Discard, 20, 5),
		agent:         mustNewAgent(agent.AgentOptions{}),
		opts:          InteractiveModeOptions{AgentDir: dir},
	}
	path, err := m.writeDebugLog()
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !regexp.MustCompile(`^Debug output at \d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z\nTerminal: 20x5\nTotal lines: \d+\n\n=== All rendered lines with visible widths ===\n`).Match(data) {
		t.Fatalf("header:\n%s", data)
	}
	if !strings.HasSuffix(string(data), "\n\n=== Agent messages (JSONL) ===\n") {
		t.Fatalf("no messages must end after the section title:\n%q", data)
	}
	m.agent.SetMessages([]agent.AgentMessage{{User: &agent.UserMessage{Role: agent.RoleUser, Content: ai.UserContentBlocks{ai.TextContent{Text: "<b>&"}}}}})
	path, _ = m.writeDebugLog()
	data, _ = os.ReadFile(path)
	if !strings.HasSuffix(string(data), "=== Agent messages (JSONL) ===\n"+`{"role":"user","content":[{"type":"text","text":"<b>&"}],"timestamp":0}`+"\n") {
		t.Fatalf("message section:\n%q", data)
	}
}

// interactive-mode.ts setupKeyHandlers onEscape: the double-Escape shortcut runs when `!this.editor.getText().trim()`, so an idle editor that holds
// only JavaScript whitespace arms it like an empty one, and text does not.
func TestInteractiveMode_EscapeArmsTheDoubleEscapeOverAWhitespaceOnlyEditor(t *testing.T) {
	for text, armed := range map[string]bool{"": true, "  ": true, " \n\t\n": true, "\u00a0": true, "draft": false, "\u200b": false} {
		m := &InteractiveMode{
			chatContainer:   tui.NewContainer(),
			statusContainer: tui.NewContainer(),
			tuiInst:         tui.NewWithOutput(io.Discard, 120, 40),
			statusLine:      NewFooterComponent(nil, "", nil),
			editor:          tui.NewEditor(),
			keybindings:     DefaultKeybindingsManager(),
			isIdle:          true,
			opts:            InteractiveModeOptions{SessionHandle: &recordingCompactHandle{}},
		}
		m.editor.SetText(text)
		if err := m.dispatchKey(context.Background(), "\x1b"); err != nil {
			t.Fatal(err)
		}
		if got := !m.lastEscapeTime.IsZero(); got != armed {
			t.Errorf("editor %q: double Escape armed = %v, want %v", text, got, armed)
		}
	}
}
