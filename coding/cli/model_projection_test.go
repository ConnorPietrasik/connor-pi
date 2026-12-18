package cli

import (
	"encoding/json"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
)

// modelObjectMembers decodes a model object's members.
func modelObjectMembers(t *testing.T, object json.RawMessage) map[string]any {
	t.Helper()
	var members map[string]any
	if err := json.Unmarshal(object, &members); err != nil {
		t.Fatalf("model object %s: %v", object, err)
	}
	return members
}

func TestModelObjectPreservesPiModelShape(t *testing.T) {
	strict := false
	model := &ai.Model{
		ID:          "org/model/name",
		DisplayName: "Configured slash model",
		Capabilities: ai.ModelCapabilities{
			SupportsImages:      true,
			ContextWindow:       321000,
			MaxOutputTokens:     1234,
			InputCostPer1M:      0,
			OutputCostPer1M:     7,
			CacheReadCostPer1M:  0.5,
			CacheWriteCostPer1M: 1.5,
			CostTiers:           []ai.CostTier{{InputTokensAbove: 1000, InputCostPer1M: 1, OutputCostPer1M: 2}},
		},
		ThinkingLevelMap: ai.ThinkingLevelMap{ai.ThinkingHigh: new("configured-high")},
		SamplingParams:   map[string]any{"temperature": float64(0)},
		PromptCache:      ai.ModelPromptCache{"short": 120, "long": 3600},
		ProviderMeta: ai.ProviderMetadata{
			ProviderID: "openrouter",
			API:        ai.APIOpenAIResponses,
			BaseURL:    "https://proxy.invalid/v1",
			Headers:    map[string]string{"X-Test": "value"},
			Compat:     &ai.OpenAICompat{SupportsStrictMode: &strict},
		},
	}
	object, err := extension.ModelObject(model)
	if err != nil {
		t.Fatal(err)
	}
	got := modelObjectMembers(t, object)
	if got["id"] != model.ID {
		t.Errorf("serialized id = %v, want %q", got["id"], model.ID)
	}
	for _, field := range []string{"baseUrl", "input", "cost", "thinkingLevelMap", "samplingParams", "promptCache", "headers", "compat"} {
		if _, ok := got[field]; !ok {
			t.Errorf("serialized model is missing %q: %s", field, object)
		}
	}
	// Pi's model object has none of PiG's former aliases.
	for _, field := range []string{"modelId", "displayName", "maxOutputTokens", "inputCostPer1M", "outputCostPer1M", "cacheReadCostPer1M", "cacheWriteCostPer1M"} {
		if _, ok := got[field]; ok {
			t.Errorf("serialized model carries %q: %s", field, object)
		}
	}
	if cost, ok := got["cost"].(map[string]any); !ok || len(cost["tiers"].([]any)) != 1 {
		t.Errorf("serialized cost = %#v", got["cost"])
	}
}
