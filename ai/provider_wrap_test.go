package ai

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// A per-model provider wrapped with its built-in stream wrapper must send every request through the provider's own HTTP client.
// Pi's wrappers only swap the model or a header they dispatch with (providers/opencode.ts: withOpenCodeSessionHeader); the API module keeps
// the fetch it was given. A request-scoped provider with a fresh client drops the configured transport and opens a new connection pool for
// each request. A provider without a registered wrapper, and one whose wrapper only adds a header, both keep the endpoint they were
// configured with, whatever the request env holds.
func TestWrapBuiltinProviderSendsThroughTheProvidersClient(t *testing.T) {
	const baseURL = "https://provider.test/v1"
	// No API resolves a base URL from the env, so the endpoint stays the configured one even when the env names another.
	env := ProviderEnv{"OPENAI_BASE_URL": "https://elsewhere.test", "ANTHROPIC_BASE_URL": "https://elsewhere.test"}
	for _, api := range []API{APIOpenAICompletions, APIOpenAIResponses, APIAnthropicMessages} {
		t.Run(string(api), func(t *testing.T) {
			var urls []string
			client := &http.Client{Transport: openAITestRoundTripperFunc(func(request *http.Request) (*http.Response, error) {
				urls = append(urls, request.URL.Scheme+"://"+request.URL.Host+request.URL.Path)
				reply := "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"
				switch api {
				case APIOpenAIResponses:
					reply = "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n"
				case APIAnthropicMessages:
					reply = "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"fixture\",\"usage\":{\"input_tokens\":1}}}\n\nevent: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
				}
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(reply))}, nil
			})}
			var provider Provider
			suffix := "/chat/completions"
			switch api {
			case APIOpenAICompletions:
				p := NewOpenAIProvider(OpenAIConfig{BaseURL: baseURL, APIKey: "fixture", Model: "test", ProviderID: "custom"}).(*openAIProvider)
				p.client = client
				provider = p
			case APIOpenAIResponses:
				p := NewOpenAIResponsesProvider(OpenAIResponsesConfig{BaseURL: baseURL, APIKey: "fixture", Model: "test", ProviderID: "custom"}).(*openAIResponsesProvider)
				p.client = client
				provider = p
				suffix = "/responses"
			case APIAnthropicMessages:
				p := NewAnthropicProvider(AnthropicConfig{BaseURL: baseURL, APIKey: "fixture", Model: "test", ProviderID: "custom"}).(*anthropicProvider)
				p.client = client
				provider = p
				suffix = "/v1/messages"
			}
			input := NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserText("hello")}}})
			// "opencode" carries a registered wrapper, "custom" carries none; both go through the provider's client at its own endpoint.
			for _, providerID := range []string{"opencode", "custom"} {
				stream, err := WrapBuiltinProvider(providerID, provider).Stream(t.Context(), input, StreamOptions{Env: env})
				if err != nil {
					t.Fatal(err)
				}
				if result := stream.Result(); result == nil || result.StopReason != StopReasonStop {
					t.Fatalf("result=%#v", result)
				}
			}
			want := []string{baseURL + suffix, baseURL + suffix}
			if strings.Join(urls, "\n") != strings.Join(want, "\n") {
				t.Fatalf("requests through the provider's client = %q, want %q", urls, want)
			}
		})
	}
}
