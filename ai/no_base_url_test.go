package ai

import (
	"strings"
	"testing"
)

// Neither OpenAI-family provider applies a default host: a request whose
// resolved base URL is empty is refused, naming the missing baseUrl.
func TestOpenAIProvidersRefuseANoBaseURLRequest(t *testing.T) {
	transcript := NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserText("ping")}}})
	for _, tc := range []struct {
		name     string
		provider Provider
	}{
		{name: "openai-completions", provider: NewOpenAIProvider(OpenAIConfig{Model: "m", APIKey: "test"})},
		{name: "openai-responses", provider: NewOpenAIResponsesProvider(OpenAIResponsesConfig{Model: "m", APIKey: "test"})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream, err := tc.provider.Stream(t.Context(), transcript, StreamOptions{})
			if err == nil {
				_ = stream.Result()
				t.Fatal("Stream succeeded with no base URL, want a refusal")
			}
			if !strings.Contains(err.Error(), "no base URL") {
				t.Fatalf("Stream error = %v, want a no-base-URL refusal", err)
			}
		})
	}
}
