package ai

import "testing"

// The Codex half of packages/ai/test/openai-codex-stream.test.ts (Pi edfe6b2ef #12273, fcc33744b #12269) is gone with
// the openai-codex-responses API this fork strips. What stays is the shared openai-responses path those probes pinned
// against: the Codex leaves must not change it.

func TestOpenAIResponsesSharedPathUnchangedMatrix(t *testing.T) {
	// Shared-path matrix: non-Codex openai-responses keeps leading developer/system item, no instructions field,
	// and unchanged pure converter + nearest caller behavior.
	t.Run("pure converter ConvertResponsesMessages always includes leading system prompt", func(t *testing.T) {
		model := &Model{
			ID:           "gpt-6.2-sol",
			Input:        []string{"text"},
			ProviderMeta: ProviderMetadata{API: APIOpenAIResponses, ProviderID: "openai", Reasoning: true},
		}
		transcript := NormalizeContext(Context{
			SystemPrompt: "Follow rules.",
			Messages:     []Message{UserMessage{Content: UserText("Hi"), Timestamp: 1}},
		})
		items, err := ConvertResponsesMessages(model, transcript, responsesToolCallProviders, ConvertResponsesMessagesOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 2 || items[0].Role != "developer" || string(items[0].Content) != `"Follow rules."` || items[1].Role != "user" {
			t.Fatalf("items = %#v", items)
		}
	})

	t.Run("nearest caller openai-responses provider sends leading developer item and no instructions", func(t *testing.T) {
		cfg := OpenAIResponsesConfig{
			Model:       "gpt-6.2-sol",
			ProviderID:  "openai",
			BaseURL:     "https://api.openai.com/v1",
			APIKey:      "sk-test",
			IsReasoning: true,
		}
		payload, _, message := captureResponsesCompat(t, cfg, Context{
			SystemPrompt: "Follow rules.",
			Messages:     []Message{UserMessage{Content: UserText("Hi"), Timestamp: 1}},
		}, StreamOptions{}, midConvoEffortReply(false))
		if message.StopReason == StopReasonError {
			t.Fatalf("stream error: %s", message.ErrorMessage)
		}
		if _, ok := payload["instructions"]; ok {
			t.Fatalf("instructions = %v, want omitted", payload["instructions"])
		}
		assertCatalogJSON(t, payload["input"], `[{"role":"developer","content":"Follow rules."},{"role":"user","content":[{"type":"input_text","text":"Hi"}]}]`)
	})
}
