package ai

// The provider-construction helpers the wire tests share. They came out of the
// provider matrix test, whose Anthropic cases went away with that provider; the
// remaining APIs keep their rows.

import (
	"testing"
)

func newMatrixProviderWithKey(t *testing.T, m *GeneratedModel, url string, oauth bool, key string) Provider {
	t.Helper()
	switch m.API {
	case APIOpenAICompletions:
		return NewOpenAIProvider(OpenAIConfig{APIKey: key, Model: m.ID, ProviderID: m.Provider, BaseURL: url, Compat: m.Compat})
	case APIOpenAIResponses:
		return NewOpenAIResponsesProvider(OpenAIResponsesConfig{APIKey: key, Model: m.ID, ProviderID: m.Provider, BaseURL: url, Compat: m.Compat, IsReasoning: m.Reasoning})
	case APIOpenAICodexResponses:
		if key == "matrix-key" {
			key = codexTestToken(t, "matrix-account")
		}
		return NewOpenAICodexResponsesProvider(OpenAICodexResponsesConfig{APIKey: key, Model: m.ID, ProviderID: m.Provider, BaseURL: url, Compat: m.Compat})
	default:
		t.Fatalf("unsupported matrix API %s for %s/%s", m.API, m.Provider, m.ID)
		return nil
	}
}

// newMatrixProvider builds the production provider of a catalog model against a test endpoint.
func newMatrixProvider(t *testing.T, m *GeneratedModel, url string, oauth bool) Provider {
	t.Helper()
	return newMatrixProviderWithKey(t, m, url, oauth, "matrix-key")
}
