package mcpext_test

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/mcpext"
)

// Implementation-derived (Pi 1.0.0 adds no test for the shorter section): the first line of the `mcp_servers` section
// names the one way of reaching the listed servers' tools
// (.upstream/v1.0.0/packages/coding-agent/src/extensions/mcp/index.ts:158-164 serversSectionIntro, 193-197).
func TestMCPServersSectionIntroNamesTheToolSearchReach(t *testing.T) {
	const intro = "MCP servers whose tools are not declared to you. Load the tools of `tool_search` servers with `tool_search`."
	for _, tc := range []struct {
		name    string
		servers []mcpext.McpServerListing
	}{
		{"tool_search servers", []mcpext.McpServerListing{sectionServer("later", "", extension.McpExposureDeferred)}},
		{"two servers", []mcpext.McpServerListing{sectionServer("docs", "Docs.", ""), sectionServer("later", "", extension.McpExposureDeferred)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			section, ok := mcpext.RenderServersSection(tc.servers)
			if !ok {
				t.Fatal("no section")
			}
			if first, _, _ := strings.Cut(section, "\n"); first != intro {
				t.Fatalf("intro = %q, want %q", first, intro)
			}
		})
	}
}
