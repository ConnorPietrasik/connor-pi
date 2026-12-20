//go:build !pig_strip_llama_cpp && !pig_strip_mcp

// pi: packages/coding-agent/src/extensions/index.ts

package cli

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/inproc"
)

func commandNames(runner *inproc.Runner) []string {
	var names []string
	for _, command := range runner.Commands() {
		names = append(names, command.InvocationName)
	}
	return names
}

// Ports .upstream/v0.99.2/packages/coding-agent/src/extensions/index.ts:7-14 with src/core/package-manager.ts:970-986 and
// src/core/resource-loader.ts:703-735: builtInExtensions is [tool-search, mcp] and the loader runs the enabled `builtin:<name>` paths in that order.
func TestBuiltinExtensionsLoadInIndexOrder(t *testing.T) {
	result := loadProductionExtensionSet(t, nil)
	var want []string
	for _, name := range cliBuiltinExtensionNames() {
		want = append(want, "builtin:"+name)
	}
	if !slices.Contains(want, "builtin:tool-search") || !slices.Contains(want, "builtin:mcp") {
		t.Fatalf("builtInExtensions %q lacks tool-search or mcp", want)
	}
	requirePaths(t, result.paths(), want)
}
func TestNoMcpSkipsTheBuiltinMcpExtensionEvenWhenSettingsOrDashEEnableIt(t *testing.T) {
	root, cwd, agentDir := resourceExtensionFixture(t)
	writeResourceTestFiles(t, root, map[string]string{"project/.pig/settings.json": `{"extensions":["+builtin:mcp"]}`})
	// Without --no-mcp the -e path and the project setting load the built-in mcp (first, as an explicit built-in); with it the path is dropped.
	requirePaths(t, loadProductionExtensionSetIn(t, cwd, agentDir, []string{"--approve", "-e", "builtin:mcp"}).paths(), append([]string{"builtin:mcp"}, builtinPaths("mcp")...))
	// A later built-in of one name wins (resource-loader.ts:378), so this mcp entry counts whether the dropped built-in's factory runs.
	mcpRuns := 0
	result := loadProductionExtensionSetIn(t, cwd, agentDir, []string{"--approve", "--no-mcp", "-e", "builtin:mcp"},
		extension.NamedInlineExtension{Name: "mcp", Builtin: true, Replaceable: true, Factory: func(extension.API) error { mcpRuns++; return nil }})
	if mcpRuns != 0 {
		t.Errorf("the --no-mcp built-in mcp factory ran %d times, want 0", mcpRuns)
	}
	requirePaths(t, result.paths(), builtinPaths("mcp"))
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Type == "error" {
			t.Fatalf("load error: %s", diagnostic.Message)
		}
	}
}
