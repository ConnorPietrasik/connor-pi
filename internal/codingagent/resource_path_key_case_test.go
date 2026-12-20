package codingagent

import "testing"

// Ports packages/coding-agent/test/source-info.test.ts (Pi 1be312b4, #10488): synthetic identifiers keep their casing.
func TestResourcePathKeyKeepsSyntheticIdentifierCasing(t *testing.T) {
	if got := ResourcePathKey("builtin:MCP"); got != "builtin:MCP" {
		t.Errorf("key of builtin:MCP = %q, want it unchanged", got)
	}
	if ResourcePathKey("builtin:MCP") == ResourcePathKey("builtin:mcp") {
		t.Error("builtin:MCP and builtin:mcp share a key")
	}
	if got := ResourcePathKey("<inline:Name>"); got != "<inline:Name>" {
		t.Errorf("key of <inline:Name> = %q, want it unchanged", got)
	}
}
