//go:build !pig_strip_mcp

package cli

import (
	"slices"
	"strings"
	"testing"
)

// A Piglet's tool scope bounds the Session's tool registry, as `--tools` and `--exclude-tools` do (Pi's _isAllowedTool,
// agent-session.ts:1557-1561, 3571-3574; pig additive (D23)). A tool the Piglet hides is not only inactive:
// tool_search cannot find it. The observation is the real binary in RPC mode against a scripted model and a stub stdio
// MCP server, with an isolated home, agent directory, working directory and session directory.

// pigletRegistryRun writes a Piglet with the given YAML extension entries (after the `scoped` extension, which registers
// the tools of scopedExtension) and runs RPC mode with the tool_search built-in.
type pigletRegistryRun struct {
	entries string
	// scopedExtension is the source of the `scoped` extension; empty registers no tools. scopedTools is the YAML after its
	// origins, such as a `tools` list.
	scopedExtension string
	scopedTools     string
	// noExtensionsSection writes a Piglet with no `extensions:` section. withoutBuiltins leaves `-e builtin:tool-search`
	// off the command line.
	noExtensionsSection bool
	withoutBuiltins     bool
	trustProject        bool
	// projectConfig puts mcp.json in the project's config directory, which gives the project resources to trust.
	projectConfig bool
	servers       []mcpBinaryServer
	steps         []chatStep
	args          []string
}

// docsServer serves the tools a and b with the given exposure.
func docsServer(exposure string) mcpBinaryServer {
	return mcpBinaryServer{name: "docs", config: map[string]any{"exposure": exposure}, env: map[string]string{"MCP_FIXTURE_TOOLS": "a,b"}}
}

// resultsMention reports whether a tool result of the request mentions text.
func resultsMention(results []string, text string) bool {
	return slices.ContainsFunc(results, func(result string) bool { return strings.Contains(result, text) })
}

// scopedToolsExtension registers one deferred tool of the `scoped` extension for each of the two names: the Piglet lists
// `shown_*` and hides `hidden_*`.
const scopedToolsExtension = `export default function (pi) {
  for (const prefix of ["shown", "hidden"]) {
    const name = prefix + "_deferred";
    pi.registerTool({ name, label: name, description: "a " + name + " registry probe", exposure: "deferred", parameters: { type: "object", properties: {} }, execute: async () => ({ content: [{ type: "text", text: "ran " + name }] }) });
  }
  // tool_search is registered inactive; the model needs it declared to reach the tools above.
  pi.on("session_start", async () => {
    pi.setActiveTools([...new Set([...pi.getActiveTools(), "tool_search"])]);
  });
}
`

// The stock rows of the rule table, without a Piglet: a bare `--tools` list keeps MCP tools registered for tool_search
// but does not offer them to the model, and an `mcp__` entry filters them.
func TestStockToolsFlagRowsOfTheScopeTable(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the pig binary and starts Node extensions")
	}
	t.Parallel()
	t.Run("--tools read offers no MCP tool", func(t *testing.T) {
		t.Parallel()
		result := runPigWithMCP(t, mcpBinaryRun{mode: "rpc", prompt: "go", servers: []mcpBinaryServer{docsServer("direct")}, steps: []chatStep{chatText("done")}, args: []string{"--tools", "read", "-e", "builtin:mcp"}})
		requests := result.chat.recorded()
		if len(requests) == 0 {
			t.Fatalf("no model request\n%s", result.output)
		}
		if tools := requests[0].Tools; slices.ContainsFunc(tools, func(name string) bool { return strings.HasPrefix(name, "mcp__docs__") }) {
			t.Errorf("first request tools = %v, want no MCP tool", tools)
		}
	})
	t.Run("--tools with tool_search keeps MCP tools reachable", func(t *testing.T) {
		t.Parallel()
		result := runPigWithMCP(t, mcpBinaryRun{mode: "rpc", prompt: "go", servers: []mcpBinaryServer{docsServer("deferred")},
			steps: []chatStep{chatCall("tool_search", map[string]any{"query": "docs", "limit": 10}), chatText("done")},
			args:  []string{"--tools", "read,tool_search", "-e", "builtin:mcp"}})
		requests := result.chat.recorded()
		if len(requests) != 2 || !resultsMention(requests[1].Results, "mcp__docs__a") || !resultsMention(requests[1].Results, "mcp__docs__b") {
			t.Fatalf("requests = %d, results = %v\n%s", len(requests), requests, result.output)
		}
	})
	t.Run("--tools with an mcp__ entry filters MCP tools", func(t *testing.T) {
		t.Parallel()
		result := runPigWithMCP(t, mcpBinaryRun{mode: "rpc", prompt: "go", servers: []mcpBinaryServer{docsServer("deferred")},
			steps: []chatStep{chatCall("tool_search", map[string]any{"query": "docs", "limit": 10}), chatText("done")},
			args:  []string{"--tools", "read,tool_search,mcp__docs__a", "-e", "builtin:mcp"}})
		requests := result.chat.recorded()
		if len(requests) != 2 || !resultsMention(requests[1].Results, "mcp__docs__a") || resultsMention(requests[1].Results, "mcp__docs__b") {
			t.Fatalf("requests = %d, results = %v\n%s", len(requests), requests, result.output)
		}
	})
}
