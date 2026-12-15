//go:build !pig_strip_mcp

package cli

import (
	"os"
	"path/filepath"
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

func runPigletRegistry(t *testing.T, run pigletRegistryRun) mcpBinaryResult {
	t.Helper()
	root := t.TempDir()
	piglet := filepath.Join(root, "piglet")
	if err := os.MkdirAll(piglet, 0o700); err != nil {
		t.Fatal(err)
	}
	source := run.scopedExtension
	if source == "" {
		source = "export default function () {}\n"
	}
	if err := os.WriteFile(filepath.Join(piglet, "scoped.mjs"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	extensions := "extensions:\n  - name: scoped\n    origins: [local:./scoped.mjs]\n" + run.scopedTools + run.entries
	if run.noExtensionsSection {
		extensions = ""
	}
	yaml := "name: registry-scope\nrelease:\n  version: 0.1.0\n" + extensions + "skills: []\ndiscovery:\n  extensions: []\n  skills: []\n"
	if err := os.WriteFile(filepath.Join(piglet, "piglet.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	launch := []string{"--piglet", filepath.Join(piglet, "piglet.yaml"), "--no-extensions", "-e", "builtin:mcp"}
	if !run.withoutBuiltins {
		launch = append(launch, "-e", "builtin:tool-search")
	}
	return runPigWithMCP(t, mcpBinaryRun{
		mode:          "rpc",
		prompt:        "go",
		trustProject:  run.trustProject,
		projectConfig: run.projectConfig,
		servers:       run.servers,
		steps:         run.steps,
		args:          append(launch, run.args...),
	})
}

// docsServer serves the tools a and b with the given exposure.
func docsServer(exposure string) mcpBinaryServer {
	return mcpBinaryServer{name: "docs", config: map[string]any{"exposure": exposure}, env: map[string]string{"MCP_FIXTURE_TOOLS": "a,b"}}
}

// resultsMention reports whether a tool result of the request mentions text.
func resultsMention(results []string, text string) bool {
	return slices.ContainsFunc(results, func(result string) bool { return strings.Contains(result, text) })
}

// A Piglet that allows only mcp__docs__a leaves mcp__docs__b out of the registry: as under `--tools read,mcp__docs__a`,
// the server never sees a call of it and tool_search cannot find it.
func TestPigletPartialMCPAllowlistRemovesTheOtherToolsFromTheRegistry(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the pig binary and starts Node extensions")
	}
	t.Parallel()
	const entries = "  - name: pig-mcp-adapter\n    tools: [mcp__docs__a]\n"
	result := runPigletRegistry(t, pigletRegistryRun{
		entries: entries,
		servers: []mcpBinaryServer{docsServer("deferred")},
		steps:   []chatStep{chatCall("tool_search", map[string]any{"query": "docs", "limit": 10}), chatText("done")},
	})
	requests := result.chat.recorded()
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2\n%s", len(requests), result.output)
	}
	if !resultsMention(requests[1].Results, "mcp__docs__a") {
		t.Errorf("tool_search results = %q, want the allowed tool", requests[1].Results)
	}
	if resultsMention(requests[1].Results, "mcp__docs__b") || slices.Contains(requests[1].Tools, "mcp__docs__b") {
		t.Errorf("tool_search results = %q, tools = %v, want no hidden tool", requests[1].Results, requests[1].Tools)
	}
}

// A Piglet that hides every MCP tool leaves none for tool_search: the search finds nothing and the server sees nothing.
func TestPigletHidingEveryMCPToolLeavesNoneForToolSearch(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the pig binary and starts Node extensions")
	}
	t.Parallel()
	result := runPigletRegistry(t, pigletRegistryRun{
		servers: []mcpBinaryServer{docsServer("deferred")},
		args:    []string{"--tools", "read,tool_search"},
		steps:   []chatStep{chatCall("tool_search", map[string]any{"query": "docs", "limit": 10}), chatText("done")},
	})
	requests := result.chat.recorded()
	if len(requests) < 2 {
		t.Fatalf("requests = %d, want 2\n%s", len(requests), result.output)
	}
	if resultsMention(requests[1].Results, "mcp__docs__") || slices.ContainsFunc(requests[1].Tools, func(name string) bool { return strings.HasPrefix(name, "mcp__docs__") }) {
		t.Errorf("tool_search results = %q, tools = %v, want no MCP tool", requests[1].Results, requests[1].Tools)
	}
	if len(result.log) != 0 {
		t.Errorf("server calls = %q, want none", result.log)
	}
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

// The scope reaches an extension's tools that only tool_search sees, not only MCP tools.
func TestPigletRemovesHiddenExtensionToolsFromTheRegistry(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the pig binary and starts Node extensions")
	}
	t.Parallel()
	const scopedTools = "    tools: [shown_deferred]\n"
	result := runPigletRegistry(t, pigletRegistryRun{
		scopedExtension: scopedToolsExtension, scopedTools: scopedTools,
		steps: []chatStep{chatCall("tool_search", map[string]any{"query": "deferred", "limit": 10}), chatText("done")},
	})
	requests := result.chat.recorded()
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2\n%s", len(requests), result.output)
	}
	if !resultsMention(requests[1].Results, "shown_deferred") {
		t.Errorf("tool_search results = %q, want the listed tool", requests[1].Results)
	}
	if resultsMention(requests[1].Results, "hidden_") || slices.ContainsFunc(requests[1].Tools, func(name string) bool { return strings.HasPrefix(name, "hidden_") }) {
		t.Errorf("tool_search results = %q, tools = %v, want no hidden tool", requests[1].Results, requests[1].Tools)
	}
}

// `--tools` and a Piglet scope intersect: a tool must pass both to stay in the registry, and the first request declares
// only the tools that pass both.
func TestPigletScopeComposesWithToolsFlag(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the pig binary and starts Node extensions")
	}
	t.Parallel()
	for _, test := range []struct {
		name, entries string
		args          []string
		// hidden is the tool neither or one side removes; kept is the one both admit.
		hidden, kept string
	}{
		{"the Piglet narrows --tools", "  - name: pig-mcp-adapter\n    tools: [mcp__docs__a]\n", []string{"--tools", "read,mcp__docs__a,mcp__docs__b"}, "mcp__docs__b", "mcp__docs__a"},
		{"--tools narrows the Piglet", "  - name: pig-mcp-adapter\n    tools: [mcp__docs__a, mcp__docs__b]\n", []string{"--tools", "read,mcp__docs__a"}, "mcp__docs__b", "mcp__docs__a"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			result := runPigletRegistry(t, pigletRegistryRun{
				entries: test.entries, args: test.args,
				servers: []mcpBinaryServer{docsServer("direct")},
				steps:   []chatStep{chatText("done")},
			})
			requests := result.chat.recorded()
			if len(requests) == 0 {
				t.Fatalf("no model request\n%s", result.output)
			}
			if !slices.Contains(requests[0].Tools, test.kept) {
				t.Errorf("first request tools = %v, want %q", requests[0].Tools, test.kept)
			}
			if slices.Contains(requests[0].Tools, test.hidden) {
				t.Errorf("first request tools = %v, want no %q", requests[0].Tools, test.hidden)
			}
		})
	}
}

// The five rules of the tool scope table, observed as the first model request of the real binary in RPC mode: the declared
// tools, the one line the agent gets about the Piglet, and the notice of the hidden tools.
func TestPigletToolScopeRulesInTheFirstRequest(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the pig binary and starts Node extensions")
	}
	t.Parallel()
	for _, test := range []struct {
		name string
		run  pigletRegistryRun
		// declared and absent are tools of the first request; scopeLine is in its system prompt; notice is in the output, or empty when nothing is hidden.
		declared, absent []string
		scopeLine        string
		notice           string
	}{
		{"no extensions section", pigletRegistryRun{noExtensionsSection: true}, []string{"mcp__docs__a", "mcp__docs__b"}, nil, "all MCP tools", ""},
		{"extensions without the adapter", pigletRegistryRun{withoutBuiltins: true}, nil, []string{"mcp__docs__a", "mcp__docs__b"}, "MCP tools hidden", "the Piglet lists `extensions:` but not `pig-mcp-adapter`"},
		{"the adapter without tools", pigletRegistryRun{entries: "  - name: pig-mcp-adapter\n"}, []string{"mcp__docs__a", "mcp__docs__b"}, nil, "all MCP tools", ""},
		{"the adapter with a tools list", pigletRegistryRun{entries: "  - name: pig-mcp-adapter\n    tools: [mcp__docs__a]\n"}, []string{"mcp__docs__a"}, []string{"mcp__docs__b"}, "MCP tools only mcp__docs__a", "mcp__docs__b"},
		{"builtin:tool-search selected", pigletRegistryRun{}, nil, []string{"mcp__docs__a", "mcp__docs__b"}, "MCP tools hidden", "the Piglet lists `extensions:` but not `pig-mcp-adapter`"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := test.run
			run.servers = []mcpBinaryServer{docsServer("direct")}
			run.steps = []chatStep{chatText("done")}
			result := runPigletRegistry(t, run)
			requests := result.chat.recorded()
			if len(requests) == 0 {
				t.Fatalf("no model request\n%s", result.output)
			}
			first := requests[0]
			for _, name := range test.declared {
				if !slices.Contains(first.Tools, name) {
					t.Errorf("first request tools = %v, want %q", first.Tools, name)
				}
			}
			for _, name := range test.absent {
				if slices.Contains(first.Tools, name) {
					t.Errorf("first request tools = %v, want no %q", first.Tools, name)
				}
			}
			if line := "Active Piglet: registry-scope. Tool scope, at most: all built-in tools; " + test.scopeLine; !strings.Contains(first.System, line) {
				t.Errorf("system prompt lacks %q", line)
			}
			if test.notice == "" {
				if strings.Contains(result.output, "hid ") && strings.Contains(result.output, "from the registry") {
					t.Errorf("output has a hidden-tools notice, want none\n%s", result.output)
				}
			} else if !strings.Contains(result.output, "Piglet registry-scope hid") || !strings.Contains(result.output, test.notice) {
				t.Errorf("output lacks the hidden-tools notice with %q\n%s", test.notice, result.output)
			}
		})
	}
}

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

// The agent line says when the project is untrusted, and only then.
func TestPigletAgentLineTrust(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the pig binary and starts Node extensions")
	}
	t.Parallel()
	for _, trusted := range []bool{false, true} {
		t.Run(map[bool]string{false: "untrusted", true: "trusted"}[trusted], func(t *testing.T) {
			t.Parallel()
			result := runPigletRegistry(t, pigletRegistryRun{trustProject: trusted, projectConfig: true, noExtensionsSection: true, steps: []chatStep{chatText("done")}})
			requests := result.chat.recorded()
			if len(requests) == 0 {
				t.Fatalf("no model request\n%s", result.output)
			}
			if got := strings.Contains(requests[0].System, "Trust: untrusted project (project resources not loaded)."); got == trusted {
				t.Errorf("system prompt has the untrusted-project clause = %t, want %t", got, !trusted)
			}
		})
	}
}
