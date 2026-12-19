package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// customModelFields are the members a custom model id takes from the provider's model it is a copy of: every member but id and name
// (model-resolver.ts:308-312 `{ ...baseModel, id: modelId, name: modelId }`).
func customModelFields(t *testing.T, model *ai.Model) map[string]string {
	t.Helper()
	compat, err := json.Marshal(model.ProviderMeta.Compat)
	if err != nil {
		t.Fatal(err)
	}
	cost := model.CostRates()
	return map[string]string{
		"contextWindow":    fmt.Sprint(model.Capabilities.ContextWindow),
		"maxTokens":        fmt.Sprint(model.Capabilities.MaxOutputTokens),
		"cost":             fmt.Sprintf("input %v output %v cacheRead %v cacheWrite %v tiers %v", cost.Input, cost.Output, cost.CacheRead, cost.CacheWrite, cost.Tiers),
		"input":            strings.Join(model.Input, ","),
		"images":           fmt.Sprint(model.Capabilities.SupportsImages),
		"api":              string(model.ProviderMeta.API),
		"baseUrl":          model.ProviderMeta.BaseURL,
		"compat":           string(compat),
		"reasoning":        fmt.Sprint(model.ProviderMeta.Reasoning),
		"maxThinking":      string(model.Capabilities.MaxThinking),
		"thinkingLevelMap": fmt.Sprint(len(model.ThinkingLevelMap)),
		"type":             string(model.Type),
	}
}
