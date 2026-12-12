package ai

import (
	"context"
	"errors"
	"testing"
)

// A base URL resolver that throws rejects the stream with that error itself; Pi shows its message unchanged, with no provider or "resolve base URL" prefix.
func TestBaseURLResolverErrorIsTheMessageLikePi(t *testing.T) {
	const message = "The provider endpoint is required. Set the base URL, or pass model.baseUrl."
	resolve := func(context.Context) (string, error) { return "", errors.New(message) }
	for name, provider := range map[string]Provider{
		"openai-completions": NewOpenAIProvider(OpenAIConfig{APIKey: "k", Model: "m", ProviderID: "gateway", GetBaseURL: resolve}),
		"openai-responses":   NewOpenAIResponsesProvider(OpenAIResponsesConfig{APIKey: "k", Model: "m", ProviderID: "gateway", GetBaseURL: resolve}),
	} {
		t.Run(name, func(t *testing.T) {
			if result := transportErrorTestResult(t, provider); result.ErrorMessage != message {
				t.Fatalf("error = %q, want %q", result.ErrorMessage, message)
			}
		})
	}
}
