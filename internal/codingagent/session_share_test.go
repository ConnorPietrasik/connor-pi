package codingagent

// The pi.share presentation entry appended to exported transcripts (used by
// /bug's local report bundle). There is no upload: /share is cut.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent/tools"
)

// The export appends one pi.share entry after the unchanged branch, and the
// file still imports.
func TestShareExportAddsPresentationDataWithoutChangingConversationLinks(t *testing.T) {
	dir := t.TempDir()
	session := NewSession("share-session", dir)
	userID := exportTestUser(t, session, "hello")
	assistantID, err := session.AppendMessage(agent.AgentMessage{Assistant: &agent.AssistantMessage{
		Role:       "assistant",
		Content:    []ai.AssistantContentBlock{ai.ToolCall{ID: "call-1", Name: "share_tool", Arguments: ai.JsonObject{"value": "example"}}},
		StopReason: ai.StopReasonToolUse,
		Timestamp:  2,
	}})
	if err != nil {
		t.Fatal(err)
	}
	resultID, err := session.AppendMessage(agent.AgentMessage{ToolResult: &agent.ToolResultMessage{
		Role: "toolResult", ToolCallID: "call-1", ToolName: "share_tool",
		Content: []ai.ToolResultMessageContent{ai.TextContent{Text: "done"}}, Timestamp: 3,
	}})
	if err != nil {
		t.Fatal(err)
	}
	originalIDs := []any{userID, assistantID, resultID}
	state := ShareState{SystemPrompt: "SYSTEM <prompt>", Tools: []ShareTool{{
		Name: "share_tool", Description: "Render a value for sharing",
		Parameters: map[string]any{"type": "object", "properties": map[string]any{"value": map[string]any{"type": "string"}}},
	}}}

	normalPath := filepath.Join(dir, "normal.jsonl")
	if _, err := ExportSessionToJsonl(session, normalPath, nil); err != nil {
		t.Fatal(err)
	}
	normal, _ := os.ReadFile(normalPath)
	if strings.Contains(string(normal), "pi.share") {
		t.Fatal("a normal export carries the pi.share entry")
	}

	sharePath := filepath.Join(dir, "share.jsonl")
	if _, err := ExportSessionToJsonl(session, sharePath, shareTrailingEntries(state)); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(sharePath)
	records := parseJSONL(t, string(data))
	conversation := records[1 : len(records)-1]
	if got := recordIDs(conversation, "id"); !slices.Equal(got, originalIDs) {
		t.Fatalf("ids = %v, want %v", got, originalIDs)
	}
	if got := recordIDs(conversation, "parentId"); !slices.Equal(got, []any{nil, userID, assistantID}) {
		t.Fatalf("parentIds = %v", got)
	}
	share := records[len(records)-1]
	if share["type"] != "custom" || share["customType"] != "pi.share" || share["parentId"] != resultID || share["timestamp"] == nil {
		t.Fatalf("share entry = %v", share)
	}
	if share["timestamp"] != records[0]["timestamp"] {
		t.Fatalf("share timestamp = %v, want the header timestamp %v", share["timestamp"], records[0]["timestamp"])
	}
	if id, _ := share["id"].(string); len(id) != 8 {
		t.Fatalf("share id = %q, want 8 characters", id)
	}
	shareData, _ := share["data"].(map[string]any)
	if shareData["systemPrompt"] != "SYSTEM <prompt>" {
		t.Fatalf("systemPrompt = %v", shareData["systemPrompt"])
	}
	for _, absent := range []string{"renderedTools", "theme", "version"} {
		if _, ok := shareData[absent]; ok {
			t.Fatalf("share data has %q", absent)
		}
	}
	shareTools, _ := shareData["tools"].([]any)
	if len(shareTools) != 1 || shareTools[0].(map[string]any)["name"] != "share_tool" || shareTools[0].(map[string]any)["description"] != "Render a value for sharing" {
		t.Fatalf("tools = %v", shareData["tools"])
	}
	if !strings.HasSuffix(strings.TrimSpace(string(data)), `}`) || !strings.Contains(string(data), `{"type":"custom","customType":"pi.share","id":"`) {
		t.Fatalf("share entry key order differs:\n%s", data)
	}

	imported, err := NewSessionManagerWithDir(dir, dir).Load(sharePath)
	if err != nil {
		t.Fatal(err)
	}
	if leaf := imported.GetLeafID(); leaf == nil || *leaf != share["id"] {
		t.Fatalf("imported leaf = %v, want the share entry %v", leaf, share["id"])
	}
	var roles []string
	for _, message := range imported.BuildContext(imported.GetLeafID()) {
		switch {
		case message.User != nil:
			roles = append(roles, "user")
		case message.Assistant != nil:
			roles = append(roles, "assistant")
		case message.ToolResult != nil:
			roles = append(roles, "toolResult")
		}
	}
	if !slices.Equal(roles, []string{"user", "assistant", "toolResult"}) {
		t.Fatalf("imported roles = %v", roles)
	}
}

// CreateShareTrailingEntries records session.state.tools as
// {name, description, parameters}.
func TestNewShareStateRecordsActiveToolSchemas(t *testing.T) {
	active := tools.CreateCodingTools(t.TempDir(), tools.ToolsOptionsFromSettings(Settings{}, t.TempDir()))
	state := NewShareState("prompt", active)
	if state.SystemPrompt != "prompt" || len(state.Tools) != len(active) {
		t.Fatalf("state = %+v", state)
	}
	for i, tool := range active {
		schema := tool.Schema()
		got := state.Tools[i]
		if got.Name != tool.Name() || got.Description != schema.Description || got.Parameters == nil {
			t.Fatalf("tool %d = %+v", i, got)
		}
	}
}

// /bug attaches the pi.share entry to the transcript.
func TestBugTranscriptEndsWithTheShareEntry(t *testing.T) {
	dir := chdirTemp(t)
	session := bugReportSession(t)
	script := &bugDialogScript{t: t, editor: "", choices: []string{"Yes, include the transcript", bugReportExport}}
	sc := script.context(session)
	sc.ShareState = func() ShareState {
		return ShareState{SystemPrompt: "BUG-SYSTEM", Tools: []ShareTool{{Name: "read", Description: "Read"}}}
	}
	lastID := *session.GetLeafID()
	if err := bugHandler(sc); err != nil {
		t.Fatal(err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "pig-bug-report-*.zip"))
	if len(matches) != 1 {
		t.Fatalf("archives = %v", matches)
	}
	records := parseJSONL(t, string(readZip(t, matches[0])["session.jsonl"]))
	share := records[len(records)-1]
	data, _ := json.Marshal(share["data"])
	if share["customType"] != "pi.share" || share["parentId"] != lastID || !strings.Contains(string(data), "BUG-SYSTEM") {
		t.Fatalf("last transcript record = %v", share)
	}
}

func TestAgentStateSystemPromptReplaysTranscriptSystemMessages(t *testing.T) {
	base := agent.AgentMessage{System: &ai.SystemMessage{Content: ai.SystemText(""), Sections: ai.OrderedSections{{Name: "preamble", Value: new("Test")}, {Name: "cwd", Value: new("<cwd>\n/w\n</cwd>")}}}}
	run := agent.AgentMessage{System: &ai.SystemMessage{Content: ai.SystemText(""), Sections: ai.OrderedSections{{Name: "runmark", Value: new("<runmark>\nRUN\n</runmark>")}}}}
	user := userMsg("hi")
	for _, tc := range []struct {
		name     string
		messages []agent.AgentMessage
		want     string
	}{
		{"empty", nil, ""},
		{"no system message", []agent.AgentMessage{user}, ""},
		{"baseline", []agent.AgentMessage{base, user}, "Test\n\n<cwd>\n/w\n</cwd>"},
		{"later section diff", []agent.AgentMessage{base, user, run, user}, "Test\n\n<cwd>\n/w\n</cwd>\n\n<runmark>\nRUN\n</runmark>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := AgentStateSystemPrompt(tc.messages); got != tc.want {
				t.Fatalf("AgentStateSystemPrompt = %q, want %q", got, tc.want)
			}
		})
	}
}

// /bug reads session.state: the transcript's prompt, not a request-only
// forced prompt and not base-prompt changes the model has not seen yet.
func TestInteractiveShareStateReadsTheTranscriptSystemPrompt(t *testing.T) {
	m := sessionChromeMode(t)
	m.agent = mustNewAgent(agent.AgentOptions{})
	m.agent.SetTools(tools.CreateCodingTools(t.TempDir(), tools.ToolsOptionsFromSettings(Settings{}, t.TempDir()))[:2])
	m.agent.SetMessages([]agent.AgentMessage{
		{System: &ai.SystemMessage{Content: ai.SystemText(""), Sections: ai.OrderedSections{{Name: "preamble", Value: new("TRANSCRIPT")}}}},
		userMsg("hi"),
	})
	m.opts.SystemPrompt = "BASE-NOT-SENT"
	m.agent.SetSystemPrompt("FORCED")
	state := m.buildSlashContext(t.Context()).ShareState()
	if state.SystemPrompt != "TRANSCRIPT" {
		t.Fatalf("ShareState().SystemPrompt = %q, want the transcript prompt %q", state.SystemPrompt, "TRANSCRIPT")
	}
	active := m.agent.Tools()
	if len(active) != 2 || len(state.Tools) != len(active) {
		t.Fatalf("ShareState().Tools = %d entries, want the %d active tools", len(state.Tools), len(active))
	}
	for i, tool := range active {
		if state.Tools[i].Name != tool.Name() {
			t.Fatalf("ShareState().Tools[%d] = %q, want %q", i, state.Tools[i].Name, tool.Name())
		}
	}
}

// JSON.stringify writes tool.parameters in source key order without
// escaping "<", "&" or U+2028.
func TestNewShareStateKeepsToolParameterOrder(t *testing.T) {
	var read agent.AgentTool
	for _, tool := range tools.CreateCodingTools(t.TempDir(), tools.ToolsOptionsFromSettings(Settings{}, t.TempDir())) {
		if tool.Name() == "read" {
			read = tool
		}
	}
	if read == nil {
		t.Fatal("read tool not found")
	}
	encoded, err := json.Marshal(NewShareState("", []agent.AgentTool{read}).Tools[0].Parameters)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"object","required":["path"],"properties":{"path":{"type":"string","description":"Path to the file to read (relative or absolute)"},"offset":{"type":"number","description":"Line number to start reading from (1-indexed)"},"limit":{"type":"number","description":"Maximum number of lines to read"}}}`
	if string(encoded) != want {
		t.Fatalf("read parameters = %s, want %s", encoded, want)
	}

	var schema ai.ToolSchema
	if err := json.Unmarshal([]byte(`{"name":"zz","description":"d","parameters":{"type":"object","properties":{"zeta":{"type":"string","description":"a\u2028b <x> & y"},"alpha":{"type":"number"}},"required":["zeta"]}}`), &schema); err != nil {
		t.Fatal(err)
	}
	line, err := marshalJSONLine(ShareTool{Name: schema.Name, Description: schema.Description, Parameters: orderedToolParameters(schema)})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\"name\":\"zz\",\"description\":\"d\",\"parameters\":{\"type\":\"object\",\"properties\":{\"zeta\":{\"type\":\"string\",\"description\":\"a\u2028b <x> & y\"},\"alpha\":{\"type\":\"number\"}},\"required\":[\"zeta\"]}}"; string(line) != want {
		t.Fatalf("share tool = %s, want %s", line, want)
	}
}