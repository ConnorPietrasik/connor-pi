package ai

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// The selected model must outrank a same-named catalog entry and the legacy map-only constructor input, without mutating that selected descriptor.
func TestBatch2SelectedModelDataSurvivesCustomFetchConstruction(t *testing.T) {
	for _, api := range []API{APIOpenAICompletions, APIOpenAIResponses} {
		t.Run(string(api), func(t *testing.T) {
			selected := &Model{ID: "gpt-4o-mini", Input: []string{"text"}, ProviderMeta: ProviderMetadata{ProviderID: "openai", API: api, Reasoning: true}, ThinkingLevelMap: ThinkingLevelMap{ThinkingHigh: new("selected-high")}, Capabilities: ModelCapabilities{SupportsImages: true}}
			original := *selected
			legacy := ThinkingLevelMap{ThinkingHigh: new("ignored-legacy")}
			var provider Provider
			if api == APIOpenAICompletions {
				provider = NewOpenAIProvider(OpenAIConfig{BaseURL: "https://example.test/v1", APIKey: "key", Model: selected.ID, ProviderID: "openai", ModelMetadata: selected, ThinkingLevelMap: legacy})
			} else {
				provider = NewOpenAIResponsesProvider(OpenAIResponsesConfig{BaseURL: "https://example.test/v1", APIKey: "key", Model: selected.ID, ProviderID: "openai", ModelMetadata: selected, ThinkingLevelMap: legacy, IsReasoning: true})
			}
			payload := captureSamplingPayload(t, provider, NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserContentBlocks{TextContent{Text: "describe"}, ImageContent{Data: "ZmFrZQ==", MimeType: "image/png"}}}}}), StreamOptions{Thinking: ThinkingLevelHigh, IsReasoning: true})
			if api == APIOpenAICompletions {
				if payload["reasoning_effort"] != "selected-high" {
					t.Fatalf("selected effort lost: %#v", payload)
				}
			} else {
				reasoning, ok := payload["reasoning"].(map[string]any)
				if !ok || reasoning["effort"] != "selected-high" {
					t.Fatalf("selected effort lost: %#v", payload)
				}
			}
			raw, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), `"image_url"`) || strings.Contains(string(raw), `"input_image"`) {
				t.Fatalf("selected text-only model received an image: %s", raw)
			}
			if !reflect.DeepEqual(*selected, original) {
				t.Fatal("selected model was mutated")
			}
		})
	}
}
