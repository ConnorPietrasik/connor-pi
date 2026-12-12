package cli

import (
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/builtin"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// llamaBuiltinName is the name of the built-in llama.cpp extension, the first entry of builtInExtensions.
// Ports .upstream/v0.99.2/packages/coding-agent/src/extensions/index.ts:8.
const llamaBuiltinName = "llama.cpp"

// nativeBuiltInExtensions are the built-in extensions of the CLI, in extensions/index.ts order: llama.cpp (whose provider the llama
// host supplies), tool-search and mcp. settings supplies the agent directory of `mcp.json` on every use; nil means the defaults.
// Ports .upstream/v0.99.2/packages/coding-agent/src/extensions/index.ts:7-14.
func nativeBuiltInExtensions(settings *codingagent.SettingsManager) []extension.InlineExtension {
	var options builtin.Options
	var agentDir string
	if settings != nil {
		agentDir = settings.AgentDir()
	} else if dir, err := codingagent.ResolveAgentDir(); err == nil {
		// The package-initialization list (builtInExtensions) is built before main can report an unresolvable home directory; it is the name list, and the session's list is built from the session's settings.
		agentDir = dir
	}
	options.ConfigureMcp(agentDir, codingagent.ConfigDirName(), codingagent.OpenBrowser, codingagent.CopyToClipboard)
	// pig additive (D202): a closed Piglet Binary starts no server from the user or project mcp.json.
	options.RefuseMcpConfigFiles(pigletBinaryMcpConfigRefusal(currentPigletBinary()))
	// pig additive (D92): a Binary without llama.cpp has no llama.cpp entry.
	inline := llamaInlineExtensions()
	for _, entry := range builtin.All(options) {
		inline = append(inline, extension.NamedInlineExtension{Name: entry.Name, Factory: entry.Factory, Replaceable: entry.Replaceable, Builtin: true})
	}
	return inline
}
