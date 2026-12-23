package mcpext_test

// pi: packages/coding-agent/src/extensions/mcp/cli.ts

import (
	"strings"
	"testing"

)

// Ports the three tests Pi be15fe3c added to mcp-command.test.ts (Pi carries no issue number for it).


func TestMcpCommandReportsOptionsAsTyped(t *testing.T) {
	// mcp-command.test.ts "reports options as typed"
	if result := runMcp(t, []string{"list", "-l"}, nil, ""); !strings.Contains(result.output, "Unknown option -l.") {
		t.Errorf("output = %q", result.output)
	}
}
