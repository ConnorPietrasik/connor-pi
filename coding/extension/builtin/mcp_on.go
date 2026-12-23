//go:build !pig_strip_mcp

package builtin

import (
	"github.com/Pi-in-Go/PiG/coding/mcpext"
	"github.com/Pi-in-Go/PiG/coding/mcpext/mcptui"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// McpOptions configures the MCP extension.
type McpOptions = mcpext.Options

// mcpEntries is the mcp registry row, absent while MCP is stripped at runtime as in a build without it.
// pig additive (D92): a runtime stripped mcp registers nothing, like the pig_strip_mcp build.
func mcpEntries(options Options) []Extension {
	if pigstrip.Has(pigstrip.ListExtensions, "mcp") {
		return nil
	}
	mcp := options.Mcp
	if mcp.Terminal == nil {
		mcp.Terminal = mcptui.Terminal() // The pig binary shows MCP in the terminal; embedders that want it headless use mcpext directly.
	}
	return []Extension{{Name: "mcp", Replaceable: true, Factory: mcpext.CreateMcpExtension(mcp)}}
}

// RefuseMcpConfigFiles makes the MCP extension start no server from `mcp.json` and report message instead. An empty message accepts them.
func (o *Options) RefuseMcpConfigFiles(message string) { o.Mcp.RefuseConfigFiles = message }

// ConfigureMcp sets where the MCP extension reads `mcp.json` and writes its log
// (the agent directory and the per-project configuration directory name).
func (o *Options) ConfigureMcp(agentDir, configDirName string) {
	o.Mcp.AgentDir, o.Mcp.ConfigDirName = agentDir, configDirName
}
