package ai

import (
	"encoding/json"
	"testing"
)

// convertResponsesMessages starts from `const messages: ResponseInput = []` (openai-responses-shared.ts), so a context
// with no messages sends `"input": []`. A nil Go slice marshals to null, which the Responses API rejects.
func TestConvertAnchoredMessagesEncodesAnEmptyInputAsAnArray(t *testing.T) {
	provider := &openAIResponsesProvider{cfg: OpenAIResponsesConfig{ProviderID: "openai", Model: "gpt-test"}}
	for name, messages := range map[string][]Message{"nil": nil, "empty": {}} {
		t.Run(name, func(t *testing.T) {
			items, err := provider.convertMessages(messages, nil)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(items)
			if err != nil {
				t.Fatal(err)
			}
			if string(encoded) != "[]" {
				t.Fatalf("input = %s, want []", encoded)
			}
		})
	}
}
