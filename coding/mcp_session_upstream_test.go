//go:build !pig_strip_mcp && !pig_strip_tool_search

package coding

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	icodingagent "github.com/Pi-in-Go/PiG/internal/codingagent"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/builtin/toolsearch"
	"github.com/Pi-in-Go/PiG/coding/mcpext"
	"github.com/Pi-in-Go/PiG/mcp"
)

// Ports packages/coding-agent/test/suite/agent-session-mcp.test.ts (Pi 0.99.2), "AgentSession MCP integration": the
// whole Session with the built-in codemode, tool-search and MCP extensions, loaded as the CLI loads them. The extension
// boundary forms of the same cases are in coding/mcpext/extension_test.go.

func requireNotContains(t *testing.T, what, text, substring string) {
	t.Helper()
	if strings.Contains(text, substring) {
		t.Errorf("%s contains %q: %q", what, substring, text)
	}
}

func mcpLastLine(t *testing.T, result agent.ToolResultMessage) string {
	t.Helper()
	lines := strings.Split(mcpText(result), "\n")
	return lines[len(lines)-1]
}

func TestAgentSessionMCPKeepsCodemodeOnlyMCPToolsCallableAcrossTreeNavigation(t *testing.T) {
	h := setupMCP(t, extension.McpExposureDeferred, nil, mcpSessionOptions{})
	searchName := mcp.CreateMcpToolName("docs", "search", nil)
	h.respond(boundaryReply("one", ai.StopReasonStop, 0), boundaryReply("two", ai.StopReasonStop, 0))
	h.prompt(t, "first")
	h.prompt(t, "second")
	requireEqual(t, "active tools", h.session.ActiveToolNames(), []string{"tool_search"})
	if !slices.Contains(h.nestedToolNames(), searchName) {
		t.Fatalf("nested tools = %v", h.nestedToolNames())
	}

	var firstAssistant string
	for _, entry := range h.session.Inner().GetBranch() {
		if message, ok := entry.(icodingagent.MessageEntry); ok && message.Message.Assistant != nil {
			firstAssistant = entry.Base().ID
			break
		}
	}
	if firstAssistant == "" {
		t.Fatal("No assistant entry")
	}
	if _, err := h.session.NavigateTree(t.Context(), firstAssistant, NavigateTreeOptions{}); err != nil {
		t.Fatal(err)
	}

	requireEqual(t, "active tools", h.session.ActiveToolNames(), []string{"tool_search"})
	if !slices.Contains(h.nestedToolNames(), searchName) {
		t.Fatalf("nested tools = %v", h.nestedToolNames())
	}
}

func TestAgentSessionMCPRejectsDirectModelCallsToCodemodeOnlyMCPTools(t *testing.T) {
	h := setupMCP(t, extension.McpExposureDeferred, nil, mcpSessionOptions{})
	h.respond(mcpToolCalls(mcpToolCall{mcp.CreateMcpToolName("docs", "search", nil), ai.JsonObject{"query": "x"}}), mcpDone())

	h.prompt(t, "go")

	result := h.toolResult(t, "mcp__docs__search")
	if !result.IsError {
		t.Error("isError = false")
	}
	requireEqual(t, "result text", mcpText(result), "Tool mcp__docs__search not found")
	requireEqual(t, "server calls", h.calls.all(), []string(nil))
}

func TestAgentSessionMCPDeclaresDirectlyExposedMCPToolsToTheModel(t *testing.T) {
	h := setupMCP(t, extension.McpExposureDirect, nil, mcpSessionOptions{})
	h.respond(mcpToolCalls(mcpToolCall{"mcp__docs__search", ai.JsonObject{"query": "direct"}}), mcpDone())

	h.prompt(t, "go")

	requireEqual(t, "declared tools", h.declaredToolNames(), []string{"mcp__docs__search", "mcp__docs__fail", "mcp__docs__shot"})
	if slices.Contains(h.session.ActiveToolNames(), "tool_search") {
		t.Errorf("active tools = %v", h.session.ActiveToolNames())
	}
	// Boolean annotation hints are passed on for permission extensions.
	annotations := map[string]*extension.ToolAnnotations{}
	for _, tool := range h.session.GetAllTools() {
		annotations[tool.Name] = tool.Annotations
	}
	requireEqual(t, "fail annotations", annotations["mcp__docs__fail"], &extension.ToolAnnotations{DestructiveHint: new(true), ReadOnlyHint: new(false)})
	if annotations["mcp__docs__search"] != nil {
		t.Errorf("search annotations = %+v, want none", annotations["mcp__docs__search"])
	}
	requireEqual(t, "result text", mcpText(h.toolResult(t, "mcp__docs__search")), "direct guide\ndirect faq")
}

func TestAgentSessionMCPWithdrawsAndRestoresMCPToolsTheServerChanges(t *testing.T) {
	for _, exposure := range []extension.McpExposure{extension.McpExposureDirect, extension.McpExposureDeferred} {
		t.Run(string(exposure), func(t *testing.T) {
			var mu sync.Mutex
			tools := mcpServerTools
			h := setupMCP(t, exposure, func() []map[string]any {
				mu.Lock()
				defer mu.Unlock()
				return tools
			}, mcpSessionOptions{})
			h.respond(boundaryReply("ready", ai.StopReasonStop, 0))
			h.prompt(t, "start")
			// Direct tools are declared to the model, codemode tools are only callable from codemode.
			reachable := func() []string {
				if exposure == extension.McpExposureDirect {
					return h.session.ActiveToolNames()
				}
				return h.nestedToolNames()
			}
			listChanged := func(want func([]string) bool) {
				t.Helper()
				if err := h.lastServer().Send(context.Background(), mcp.NewNotification("notifications/tools/list_changed", nil)); err != nil {
					t.Fatal(err)
				}
				mcpWaitFor(t, "the tool list to change", func() bool { return want(reachable()) })
			}
			if !slices.Contains(reachable(), "mcp__docs__fail") {
				t.Fatalf("reachable = %v", reachable())
			}

			mu.Lock()
			tools = nil
			for _, tool := range mcpServerTools {
				if tool["name"] != "fail" {
					tools = append(tools, tool)
				}
			}
			mu.Unlock()
			listChanged(func(names []string) bool { return !slices.Contains(names, "mcp__docs__fail") })
			if !slices.Contains(reachable(), "mcp__docs__search") {
				t.Fatalf("reachable = %v", reachable())
			}
			description, _ := h.description("codemode")
			requireNotContains(t, "codemode description", description, "mcp__docs__fail")

			mu.Lock()
			tools = mcpServerTools
			mu.Unlock()
			listChanged(func(names []string) bool { return slices.Contains(names, "mcp__docs__fail") })
		})
	}
}

func TestAgentSessionMCPListsAndReadsResourcesWithCodexResourceTools(t *testing.T) {
	h := setupMCP(t, extension.McpExposureDirect, nil, mcpSessionOptions{resources: true})
	h.respond(
		mcpToolCalls(
			mcpToolCall{"list_mcp_resources", ai.JsonObject{}},
			mcpToolCall{"list_mcp_resource_templates", ai.JsonObject{"server": "docs"}},
			mcpToolCall{"read_mcp_resource", ai.JsonObject{"server": "docs", "uri": "docs://pages/setup"}},
		),
		mcpToolCalls(mcpToolCall{"read_mcp_resource", ai.JsonObject{"server": "nope", "uri": "docs://x"}}),
		mcpDone(),
	)

	h.prompt(t, "read")

	// The resource tools take the exposure of the servers they reach.
	for _, name := range []string{"list_mcp_resources", "list_mcp_resource_templates", "read_mcp_resource"} {
		if !slices.Contains(h.session.ActiveToolNames(), name) {
			t.Errorf("active tools = %v, want %s", h.session.ActiveToolNames(), name)
		}
	}
	var listed map[string]any
	if err := json.Unmarshal([]byte(mcpText(h.toolResult(t, "list_mcp_resources"))), &listed); err != nil {
		t.Fatal(err)
	}
	requireEqual(t, "resources", listed, map[string]any{"resources": []any{map[string]any{"server": "docs", "uri": "docs://intro", "name": "intro", "mimeType": "text/markdown"}}})
	var templates map[string]any
	if err := json.Unmarshal([]byte(mcpText(h.toolResult(t, "list_mcp_resource_templates"))), &templates); err != nil {
		t.Fatal(err)
	}
	requireEqual(t, "resource templates", templates, map[string]any{"server": "docs", "resourceTemplates": []any{map[string]any{"server": "docs", "uriTemplate": "docs://pages/{slug}", "name": "page"}}})
	var reads []agent.ToolResultMessage
	for _, message := range h.session.Messages() {
		if message.ToolResult != nil && message.ToolResult.ToolName == "read_mcp_resource" {
			reads = append(reads, *message.ToolResult)
		}
	}
	if len(reads) != 2 {
		t.Fatalf("read_mcp_resource results = %d", len(reads))
	}
	requireEqual(t, "first read", mcpText(reads[0]), "# docs://pages/setup")
	if !reads[1].IsError {
		t.Error("second read is not an error")
	}
	requireEqual(t, "second read", mcpText(reads[1]), `MCP server "nope" has no resources. Servers with resources: docs`)
	requireEqual(t, "server calls", h.calls.all(), []string{"read:docs://pages/setup"})
	for _, tool := range h.session.GetAllTools() {
		if tool.Name == "read_mcp_resource" {
			requireEqual(t, "annotations", tool.Annotations, &extension.ToolAnnotations{ReadOnlyHint: new(true)})
		}
	}
}

func TestAgentSessionMCPAppliesPerToolExposureOverrides(t *testing.T) {
	h := setupMCP(t, extension.McpExposureHidden, nil, mcpSessionOptions{toolExposure: extension.NewOrderedExposures("search", "direct", "s*", "codemode")})
	h.respond(boundaryReply("ready", ai.StopReasonStop, 0))
	h.prompt(t, "start")

	// `search` is declared, `shot` is only reachable through tool_search, `fail` keeps the server's `hidden`.
	declared := h.declaredToolNames()
	requireContainsAll(t, "declared tools", declared, "mcp__docs__search")
	if slices.Contains(declared, "mcp__docs__shot") {
		t.Errorf("declared tools = %v, want no mcp__docs__shot", declared)
	}
	requireEqual(t, "nested tools", h.nestedToolNames(), []string{"mcp__docs__search", "mcp__docs__shot"})
}

func TestAgentSessionMCPListsServersByTheFirstLineOfTheirInstructionsWithoutAConfiguredDescription(t *testing.T) {
	h := setupMCP(t, extension.McpExposureDeferred, nil, mcpSessionOptions{instructions: "Docs search.\nLong guidance."})
	h.respond(boundaryReply("done", ai.StopReasonStop, 0))

	h.prompt(t, "go")

	section, _ := h.serversSection()
	if !strings.Contains(section, "- mcp__docs (tool_search): Docs search.\n") {
		t.Errorf("servers section = %q", section)
	}
	requireNotContains(t, "servers section", section, "Long guidance")
}

func TestAgentSessionMCPDoesNotActivateCodemodeWhenAutoEnableCodemodeIsFalse(t *testing.T) {
	h := setupMCP(t, extension.McpExposureDeferred, nil, mcpSessionOptions{autoEnableCodemode: new(false)})
	h.respond(boundaryReply("ready", ai.StopReasonStop, 0))
	h.prompt(t, "start")

	requireEqual(t, "active tools", h.session.ActiveToolNames(), []string{})
	if !slices.Contains(h.nestedToolNames(), "mcp__docs__search") {
		t.Errorf("nested tools = %v", h.nestedToolNames())
	}
	requireEqual(t, "notifications", h.notes.all(), []string{"MCP tools are reached through the tool_search tool, which is not active (autoEnableCodemode is false); they cannot be called."})
}

func TestAgentSessionMCPTreatsCodemodeMCPToolsAsReachableThroughAnActiveToolSearch(t *testing.T) {
	h := setupMCP(t, extension.McpExposureDeferred, nil, mcpSessionOptions{autoEnableCodemode: new(false), builtInTools: []string{"tool_search"}})
	h.respond(
		mcpToolCalls(mcpToolCall{"tool_search", ai.JsonObject{"query": "search the docs", "limit": float64(1)}}),
		mcpToolCalls(mcpToolCall{"mcp__docs__search", ai.JsonObject{"query": "loaded"}}),
		mcpDone(),
	)
	h.prompt(t, "go")

	requireEqual(t, "active tools", h.session.ActiveToolNames(), []string{"tool_search", "mcp__docs__search"})
	requireEqual(t, "result text", mcpText(h.toolResult(t, "mcp__docs__search")), "loaded guide\nloaded faq")
	requireEqual(t, "notifications", h.notes.all(), []string(nil))
}

func TestAgentSessionMCPWarnsWhenDeferredMCPToolsHaveNeitherToolSearchNorCodemode(t *testing.T) {
	h := setupMCP(t, extension.McpExposureDeferred, nil, mcpSessionOptions{withoutToolSearch: true})
	h.respond(boundaryReply("ready", ai.StopReasonStop, 0))
	h.prompt(t, "start")

	requireEqual(t, "active tools", h.session.ActiveToolNames(), []string{})
	requireEqual(t, "notifications", h.notes.all(), []string{"MCP tools are reached through the tool_search tool, which is not active; they cannot be called."})
}

// Pi 1.2.0 agent-session-mcp.test.ts "activates another extension's tool_search when it reaches other tools".
func TestAgentSessionMCPActivatesAnotherExtensionsToolSearchWhenItReachesOtherTools(t *testing.T) {
	inactive := false
	otherInfo := extension.SourceInfo(extension.SourceInfo{Path: "/extensions/other.ts", Source: "local", Scope: "temporary", Origin: "top-level"})
	other := extension.Extension{
		Name: "other", Path: "/extensions/other.ts", ResolvedPath: "/extensions/other.ts", SourceInfo: otherInfo,
		Tools: map[string]extension.RegisteredTool{"tool_search": {SourceInfo: otherInfo, Definition: extension.ToolDefinition{
			Name: "tool_search", Label: "tool_search", Description: "Another extension's tool_search.", Parameters: json.RawMessage(`{"type":"object","properties":{}}`),
			DefaultActive: &inactive,
			ReachesTools:  func(json.RawMessage) extension.ToolReach { return extension.ToolReach{All: true} },
			Execute: func(context.Context, string, json.RawMessage, extension.AgentToolUpdateCallback) (extension.AgentToolResult, error) {
				return extension.AgentToolResult{}, nil
			},
		}}},
		ToolOrder: []string{"tool_search"},
	}
	h := setupMCP(t, extension.McpExposureDeferred, nil, mcpSessionOptions{extensions: []extension.Extension{other}})
	h.respond(boundaryReply("ready", ai.StopReasonStop, 0))
	h.prompt(t, "start")

	requireEqual(t, "active tools", h.session.ActiveToolNames(), []string{"tool_search"})
}

// Pi: packages/coding-agent/src/core/extensions/types.ts:2044 (RegisteredTool.sourceInfo).
func TestAgentSessionMCPDoesNotActivateAnotherExtensionsToolNamedToolSearch(t *testing.T) {
	// Registered first, so it wins over the built-in tool-search extension's tool.
	inactive := false
	otherInfo := extension.SourceInfo(extension.SourceInfo{Path: "/extensions/other.ts", Source: "local", Scope: "temporary", Origin: "top-level"})
	other := extension.Extension{
		Name: "other", Path: "/extensions/other.ts", ResolvedPath: "/extensions/other.ts", SourceInfo: otherInfo,
		Tools: map[string]extension.RegisteredTool{"tool_search": {SourceInfo: otherInfo, Definition: extension.ToolDefinition{
			Name: "tool_search", Label: "tool_search", Description: "Another extension's tool_search.", Parameters: json.RawMessage(`{"type":"object","properties":{}}`),
			DefaultActive: &inactive,
			Execute: func(context.Context, string, json.RawMessage, extension.AgentToolUpdateCallback) (extension.AgentToolResult, error) {
				return extension.AgentToolResult{}, nil
			},
		}}},
		ToolOrder: []string{"tool_search"},
	}
	h := setupMCP(t, extension.McpExposureDeferred, nil, mcpSessionOptions{extensions: []extension.Extension{other}})
	h.respond(boundaryReply("ready", ai.StopReasonStop, 0))
	h.prompt(t, "start")

	requireEqual(t, "active tools", h.session.ActiveToolNames(), []string{})
}

// setupSlow is setupSlow() of agent-session-mcp.test.ts: a server named `slow` (by default) whose answer to `initialize`
// takes initializeDelay, without waiting for it. A config.initializeGate holds the answer until the test closes it instead
// (initializeDelay is then 0): a test that orders a prompt against the connect needs the gate, since a delay is a wall-clock
// time that a slow prompt outlasts.
func setupSlow(t *testing.T, config mcpSessionOptions, exposure extension.McpExposure, initializeDelay time.Duration) *mcpSession {
	t.Helper()
	if config.name == "" {
		config.name = "slow"
	}
	config.initializeDelay = initializeDelay
	return newMCPSession(t, exposure, nil, config)
}

// never is an initializeDelay for a server that never answers `initialize`.
const never = -time.Second

func TestAgentSessionMCPDoesNotHoldTheFirstPromptForCodemodeServersThatAreStillConnecting(t *testing.T) {
	// The server never answers `initialize`.
	h := setupSlow(t, mcpSessionOptions{}, extension.McpExposureDeferred, never)
	h.respond(boundaryReply("ready", ai.StopReasonStop, 0))

	h.prompt(t, "start")

	requireEqual(t, "assistant texts", assistantTexts(h), []string{"ready"})
	// Codemode is activated from the config, before the server connects.
	requireEqual(t, "declared tools", h.declaredToolNames(), []string{"tool_search"})
}

func assistantTexts(h *mcpSession) []string {
	texts := []string{}
	for _, message := range h.session.Messages() {
		if message.Assistant == nil {
			continue
		}
		for _, block := range message.Assistant.Content {
			if block, ok := block.(ai.TextContent); ok {
				texts = append(texts, block.Text)
			}
		}
	}
	return texts
}

func TestAgentSessionMCPListsAServerBeforeItConnectsAndAppendsItsSummaryWithTheNextPrompt(t *testing.T) {
	// Pi's test answers `initialize` after 30 ms (agent-session-mcp.test.ts:790) and relies on the first prompt starting
	// before then. Here the delay's timer fires on its own thread, so a first prompt that starts later than that (a loaded
	// host) finds the server connected: it lists the server with its summary, the section does not change, and no patch is
	// appended (the pin below is that case). The gate holds the answer until the first prompt has returned.
	gate := make(chan struct{})
	h := setupSlow(t, mcpSessionOptions{instructions: "Slow docs.\nMore.", initializeGate: gate}, extension.McpExposureDeferred, 0)
	h.respond(boundaryReply("one", ai.StopReasonStop, 0), boundaryReply("two", ai.StopReasonStop, 0))

	h.prompt(t, "first")
	close(gate)
	mcpWaitFor(t, "mcp__slow__search to be callable", func() bool { return slices.Contains(h.nestedToolNames(), "mcp__slow__search") })
	h.prompt(t, "second")

	systemMessages := h.systemMessages()
	// The first request lists the server by name; once connected, the next request lists it with its summary,
	// as an appended patch.
	if len(systemMessages) != 2 {
		t.Fatalf("system messages = %d, want 2", len(systemMessages))
	}
	if first, _ := mcpServersSectionOf(systemMessages[0]); !strings.Contains(first, "- mcp__slow (tool_search)\n") {
		t.Errorf("first section = %q", first)
	}
	if second, has := mcpServersSectionOf(systemMessages[1]); !has || !strings.Contains(second, "- mcp__slow (tool_search): Slow docs.") {
		t.Errorf("second section = %q, want the connected server listed with its summary", second)
	}
	messages := h.session.Messages()
	secondIndex := slices.IndexFunc(messages, func(message agent.AgentMessage) bool { return message.System == systemMessages[1] })
	firstAssistant := slices.IndexFunc(messages, func(message agent.AgentMessage) bool { return message.Assistant != nil })
	if secondIndex <= firstAssistant {
		t.Errorf("second system message at %d, first assistant message at %d", secondIndex, firstAssistant)
	}
}

// mcpServersSectionOf is the `mcp_servers` section of a system message.
func mcpServersSectionOf(message *ai.SystemMessage) (string, bool) {
	return sectionOf(message, mcpext.McpServersSection)
}

func sectionOf(message *ai.SystemMessage, name string) (string, bool) {
	for _, section := range message.Sections {
		if section.Name == name && section.Value != nil {
			return *section.Value, true
		}
	}
	return "", false
}

// Not in Pi's suite: the other half of what the test above rests on. Every prompt lists the servers as they are when it
// starts (extensions/mcp/index.ts:1177-1185), so a server that connected before the first prompt is listed with its
// summary in the first system message, and no patch follows because the section did not change.
func TestAgentSessionMCPListsAServerThatConnectedBeforeTheFirstPromptWithItsSummaryAndAppendsNoPatch(t *testing.T) {
	gate := make(chan struct{})
	h := setupSlow(t, mcpSessionOptions{instructions: "Slow docs.\nMore.", initializeGate: gate}, extension.McpExposureDeferred, 0)
	h.respond(boundaryReply("one", ai.StopReasonStop, 0), boundaryReply("two", ai.StopReasonStop, 0))
	close(gate)
	mcpWaitFor(t, "mcp__slow__search to be callable", func() bool { return slices.Contains(h.nestedToolNames(), "mcp__slow__search") })

	h.prompt(t, "first")
	h.prompt(t, "second")

	systemMessages := h.systemMessages()
	if len(systemMessages) != 1 {
		t.Fatalf("system messages = %d, want 1", len(systemMessages))
	}
	if section, _ := mcpServersSectionOf(systemMessages[0]); !strings.Contains(section, "- mcp__slow (tool_search): Slow docs.") {
		t.Errorf("first servers section = %q", section)
	}
}

func TestAgentSessionMCPWaitsForServersWithDirectToolsBeforeListingTheServers(t *testing.T) {
	h := setupSlow(t, mcpSessionOptions{toolExposure: extension.NewOrderedExposures("shot", "deferred"), instructions: "Slow docs."}, extension.McpExposureDirect, 30*time.Millisecond)
	h.respond(boundaryReply("ready", ai.StopReasonStop, 0))

	h.prompt(t, "start")

	// The servers connected meanwhile stay in the servers section until the next prompt.
	if section, _ := h.serversSection(); !strings.Contains(section, "- mcp__slow (tool_search): Slow docs.") {
		t.Errorf("servers section = %q", section)
	}
}

func TestAgentSessionMCPLeavesServersWithOnlyDirectToolsOutOfTheServersSection(t *testing.T) {
	h := setupSlow(t, mcpSessionOptions{}, extension.McpExposureDirect, 0)
	h.respond(boundaryReply("ready", ai.StopReasonStop, 0))

	h.prompt(t, "start")

	if section, present := h.serversSection(); present {
		t.Errorf("servers section = %q, want none", section)
	}
}

func TestAgentSessionMCPWaitsForServersBeforeToolSearchSearches(t *testing.T) {
	h := setupSlow(t, mcpSessionOptions{}, extension.McpExposureDeferred, 30*time.Millisecond)
	h.respond(
		mcpToolCalls(mcpToolCall{"tool_search", ai.JsonObject{"query": "search the docs", "limit": float64(1)}}),
		mcpToolCalls(mcpToolCall{"mcp__slow__search", ai.JsonObject{"query": "late"}}),
		mcpDone(),
	)

	h.prompt(t, "go")

	requireEqual(t, "result text", mcpText(h.toolResult(t, "mcp__slow__search")), "late guide\nlate faq")
}

func TestAgentSessionMCPHoldsTheFirstPromptForServersWithDirectTools(t *testing.T) {
	h := setupSlow(t, mcpSessionOptions{}, extension.McpExposureDirect, 30*time.Millisecond)
	h.respond(boundaryReply("ready", ai.StopReasonStop, 0))

	h.prompt(t, "start")

	if !slices.Contains(h.declaredToolNames(), "mcp__slow__search") {
		t.Errorf("declared tools = %v", h.declaredToolNames())
	}
}

func TestAgentSessionMCPHoldsTheFirstPromptForServersWithDirectToolsOnlyUpToStartupWait(t *testing.T) {
	h := setupSlow(t, mcpSessionOptions{startupWait: new(20)}, extension.McpExposureDirect, never)
	h.respond(boundaryReply("ready", ai.StopReasonStop, 0))

	h.prompt(t, "start")

	requireEqual(t, "assistant texts", assistantTexts(h), []string{"ready"})
	requireEqual(t, "active tools", h.session.ActiveToolNames(), []string{})
	requireEqual(t, "notifications", h.notes.all(), []string{"MCP servers are still connecting; their tools become available once connected."})
}

func TestAgentSessionMCPDoesNotLetCodemodeCallItselfOrInactiveDirectTools(t *testing.T) {
	h := setupMCP(t, extension.McpExposureDirect, nil, mcpSessionOptions{})
	h.respond(boundaryReply("ready", ai.StopReasonStop, 0))
	h.prompt(t, "start")
	h.session.SetActiveToolsByName([]string{"tool_search", "mcp__docs__search"})

	requireEqual(t, "nested tools", h.nestedToolNames(), []string{"mcp__docs__search"})
}

func TestAgentSessionMCPActivatesToolSearchForDeferredMCPToolsAndKeepsLoadedToolsDeclaredOnTheBranch(t *testing.T) {
	// No built-in tools are active; the MCP extension activates tool_search, not codemode.
	h := setupMCP(t, extension.McpExposureDeferred, nil, mcpSessionOptions{})
	searchName := mcp.CreateMcpToolName("docs", "search", nil)
	h.respond(
		mcpToolCalls(mcpToolCall{"tool_search", ai.JsonObject{"query": "search the docs", "limit": float64(1)}}),
		mcpToolCalls(mcpToolCall{searchName, ai.JsonObject{"query": "loaded"}}),
		mcpDone(),
	)
	h.prompt(t, "find a docs tool")

	requireEqual(t, "active tools", h.session.ActiveToolNames(), []string{"tool_search", searchName})
	// The description does not depend on the connected servers.
	if description, _ := h.description("tool_search"); description != toolsearch.ToolSearchDescription {
		t.Errorf("tool_search description = %q", description)
	}

	requireEqual(t, "tool_search result", mcpText(h.toolResult(t, "tool_search")), "Loaded 1 tool. They are available from your next call:\n- "+searchName+": Search the docs.")
	// Only the loaded tool is added; earlier declarations are not repeated.
	var loadMessages []*ai.SystemMessage
	for _, message := range h.systemMessages() {
		if slices.ContainsFunc(message.ToolsAdded, func(tool ai.ToolSchema) bool { return tool.Name == searchName }) {
			loadMessages = append(loadMessages, message)
		}
	}
	if len(loadMessages) != 1 {
		t.Fatalf("load messages = %d, want 1", len(loadMessages))
	}
	var added []string
	for _, tool := range loadMessages[0].ToolsAdded {
		added = append(added, tool.Name)
	}
	requireEqual(t, "added tools", added, []string{searchName})
	requireEqual(t, "loaded tool result", mcpText(h.toolResult(t, searchName)), "loaded guide\nloaded faq")
	requireEqual(t, "server calls", h.calls.all(), []string{`search:{"query":"loaded"}`})

	// Loads are recorded in the transcript: navigating back before the load drops the tool,
	// navigating to a later entry restores it.
	branch := h.session.Inner().GetBranch()
	var firstUser, last string
	for _, entry := range branch {
		if message, ok := entry.(icodingagent.MessageEntry); ok && message.Message.User != nil && firstUser == "" {
			firstUser = entry.Base().ID
		}
	}
	if len(branch) > 0 {
		last = branch[len(branch)-1].Base().ID
	}
	if firstUser == "" || last == "" {
		t.Fatal("Missing entries")
	}
	if _, err := h.session.NavigateTree(t.Context(), firstUser, NavigateTreeOptions{}); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(h.session.ActiveToolNames(), searchName) {
		t.Errorf("active tools = %v, want %s dropped", h.session.ActiveToolNames(), searchName)
	}
	if _, err := h.session.NavigateTree(t.Context(), last, NavigateTreeOptions{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(h.session.ActiveToolNames(), searchName) {
		t.Errorf("active tools = %v, want %s restored", h.session.ActiveToolNames(), searchName)
	}
}

func TestAgentSessionMCPFindsNothingToLoadWhenEveryMatchingToolIsAlreadyDeclared(t *testing.T) {
	h := setupMCP(t, extension.McpExposureDirect, nil, mcpSessionOptions{builtInTools: []string{"tool_search"}})
	h.respond(mcpToolCalls(mcpToolCall{"tool_search", ai.JsonObject{"query": "docs"}}), mcpDone())

	h.prompt(t, "go")

	requireEqual(t, "tool_search result", mcpText(h.toolResult(t, "tool_search")), "No matching tools found.")
}
