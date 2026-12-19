package ai

import (
	"encoding/json"
	"testing"
)

// mustTools decodes a tool schema list literal.
func mustTools(t *testing.T, raw string) []ToolSchema {
	t.Helper()
	var tools []ToolSchema
	if err := json.Unmarshal([]byte(raw), &tools); err != nil {
		t.Fatal(err)
	}
	return tools
}

// sharedModel is a model of one API for a wire-shape test.
func sharedModel(id, provider string, api API, reasoning bool, input []string, compat *ModelCompat) *Model {
	return &Model{ID: id, Input: input, ProviderMeta: ProviderMetadata{ProviderID: provider, API: api, Reasoning: reasoning, Compat: compat}}
}
