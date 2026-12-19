package codingagent

// D199 (docs/parity/divergences/D199.md): "A variant is a copy of its base entry in everything but its id, name and JSON record: API, base URL, prices, limits, input types, reasoning and thinking levels are the base model's."
// Pi lists no routing variant, so the record is the oracle. Where the base is a record of the
// user's personalized catalog, the variant's startup entry is built from that record, not from the bundled catalog (a stale window and price, or no model).

import (
	"github.com/Pi-in-Go/PiG/ai"
)

// personalizedModel is a model of the saved list of provider with its own window and prices.
func personalizedModel(provider, api, baseURL, id string, window int, input float64) *ai.Model {
	return &ai.Model{
		ID: id, DisplayName: "Saved " + id, Input: []string{"text"},
		ProviderMeta: ai.ProviderMetadata{ProviderID: provider, API: ai.API(api), BaseURL: baseURL},
		Capabilities: ai.ModelCapabilities{ContextWindow: window, MaxOutputTokens: 100, InputCostPer1M: input, OutputCostPer1M: input * 2},
	}
}
