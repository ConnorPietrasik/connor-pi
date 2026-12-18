//go:build !pig_strip_changelog && !pig_strip_docs && !pig_strip_export_html && !pig_strip_extension_sdk_go && !pig_strip_llama_cpp && !pig_strip_mcp && !pig_strip_mistral_conversations && !pig_strip_node_extensions && !pig_strip_pig_login && !pig_strip_piglet_builder && !pig_strip_syntax_highlight && !pig_strip_tool_search && !pig_strip_word_dictionaries

package piglet

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// These two tests strip tools and extensions in the process and compare the agent line with the text of a process that strips nothing
// else. A build that compiles a built-in out with a strip tag lists it on the line too, so they run in a build without tags. This
// build links no mermaid renderer, so internal/codingagent registers mermaid as stripped unconditionally and the line names it.
// The line also names the cloud APIs ai/removed_apis.go strips unconditionally, because this fork builds no provider for them.

// The agent line states the most the agent can reach in this process: it leaves out what the strip lists remove.
func TestToolScopeSummaryLeavesOutStrippedTools(t *testing.T) {
	list := []string{"read", "bash"}
	undoTool := pigstrip.Strip(pigstrip.ListTools, "bash")
	defer undoTool()
	undoMCP := pigstrip.Strip(pigstrip.ListExtensions, "mcp")
	defer undoMCP()
	if got, want := ToolScopeSummary(&Piglet{BuiltinTools: &list}), "built-in tools read; no MCP tools"; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
	if got, want := ToolScopeSummary(&Piglet{}), "all built-in tools except bash; no MCP tools"; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
}

// The agent line names the Piglet, the most it can reach, what the strip lists removed and where the details are.
func TestAgentToolScopeLineNamesStripsAndDetails(t *testing.T) {
	undo := pigstrip.Strip(pigstrip.ListTools, "bash")
	defer undo()
	undoExt := pigstrip.Strip(pigstrip.ListExtensions, "mcp")
	defer undoExt()
	p := &Piglet{Name: "demo", sourcePath: "/p/demo.yaml"}
	want := "Active Piglet: demo. Tool scope, at most: all built-in tools except bash; no MCP tools. Stripped: tools bash; extensions mcp; " +
		"apis anthropic-messages, google-generative-ai, google-interactions, mistral-conversations, openai-codex-responses; " +
		"features mermaid. Details: pig piglet show /p/demo.yaml."
	if got := AgentToolScopeLine(p, false); got != want {
		t.Errorf("line = %q, want %q", got, want)
	}
	p.lineage = []LineageEntry{{Source: "binary:base"}}
	if got := AgentToolScopeLine(p, false); !strings.HasPrefix(got, "Active Piglet: demo (overlay /p/demo.yaml on Piglet Binary base). ") {
		t.Errorf("overlay line = %q", got)
	}
}
