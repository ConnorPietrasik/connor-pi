//go:build !pig_strip_mistral_conversations

package ai

import (
	"testing"
)

func TestGeneratedModelToModelPreservesCapabilities(t *testing.T) {
	generated := &GeneratedModel{ID: "vision", Provider: "example", Capabilities: []string{"text", "image"}, ContextWindow: 128000, MaxOutputTokens: 8192, InputCostPerMTokens: 1, OutputCostPerMTokens: 2, CacheReadCost: 0.1, CacheWriteCost: 0.2}
	model := generated.ToModel()
	caps := model.Capabilities
	if !caps.SupportsImages || !caps.SupportsToolUse || caps.ContextWindow != 128000 || caps.MaxOutputTokens != 8192 || caps.InputCostPer1M != 1 || caps.OutputCostPer1M != 2 || caps.CacheReadCostPer1M != 0.1 || caps.CacheWriteCostPer1M != 0.2 {
		t.Fatalf("capabilities=%+v", caps)
	}
}
