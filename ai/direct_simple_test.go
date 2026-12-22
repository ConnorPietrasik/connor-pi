package ai

import (
	"errors"
	"testing"
)

// Pi streamSimple dispatches every built-in api.
func TestDirectSimpleAuthenticationReachesRealConverters(t *testing.T) {
	for _, api := range []API{APIGoogleGenerativeAI, APIOpenAICompletions, APIOpenAIResponses} {
		t.Run(string(api), func(t *testing.T) {
			model := &Model{ID: "test-model", ProviderMeta: ProviderMetadata{API: api, ProviderID: "test-provider", BaseURL: "https://example.invalid"}, Capabilities: ModelCapabilities{ContextWindow: 10000, MaxOutputTokens: 1000}}
			sentinel := errors.New("captured")
			called := false
			apiKey := "request-key"
			stream, err := StreamSimple(t.Context(), model, NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserText("Hi")}}}), StreamOptions{APIKey: apiKey, OnPayload: func(any, *Model) (any, error) { called = true; return nil, sentinel }})
			if !BuiltAPI(api) {
				// A build with this API's pig_strip tag fails the call with the strip before it builds a payload.
				if called || stream != nil || err == nil || err.Error() != strippedAPIMessage("test-provider", api) {
					t.Fatalf("called=%v stream=%v error=%v, want the strip error", called, stream != nil, err)
				}
				return
			}
			if !called || !errors.Is(err, sentinel) || stream != nil {
				t.Fatalf("called=%v stream=%v error=%v", called, stream != nil, err)
			}
		})
	}
}

func TestDirectSimpleAuthHeadersMatchAPIRequirements(t *testing.T) {
	for _, api := range []API{APIOpenAICompletions, APIOpenAIResponses, APIGoogleGenerativeAI} {
		for _, name := range []string{"Authorization", "X-Api-Key", "Other"} {
			for _, value := range []*string{nil, new(""), new(" \t"), new("credential")} {
				want := value != nil && *value == "credential" && ((api == APIOpenAICompletions || api == APIOpenAIResponses) && (name == "Authorization" || name == "Cf-Aig-Authorization"))
				_, err := directSimpleAPIKey(ProviderMetadata{API: api, ProviderID: "test-provider"}, StreamOptions{Headers: ProviderHeaders{name: value}})
				if (err == nil) != want {
					t.Fatalf("api=%s header=%s value=%v error=%v", api, name, value, err)
				}
			}
		}
	}
	// Model headers and ambient credentials are not options.apiKey/options.headers at the direct boundary.
	t.Setenv("OPENAI_API_KEY", "ambient")
	_, err := directSimpleAPIKey(ProviderMetadata{API: APIOpenAICompletions, ProviderID: "test-provider", Headers: map[string]string{"Authorization": "model-only"}}, StreamOptions{})
	if err == nil {
		t.Fatal("ambient/model auth crossed the direct request boundary")
	}
}
