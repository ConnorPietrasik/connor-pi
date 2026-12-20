package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Provider-specific options of upstream (AnthropicOptions.thinkingDisplay, BedrockOptions.thinkingDisplay and .bearerToken,
// GoogleVertexOptions.project and .location, OpenAIResponsesOptions.serviceTier, OpenAICodexResponsesOptions.serviceTier and
// .textVerbosity) are fields of StreamOptions. Each test captures the request the provider builds.

func captureResponsesPayload(t *testing.T, options StreamOptions) map[string]any {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"r\",\"status\":\"completed\"}}\n\n"))
	}))
	defer server.Close()
	provider := NewOpenAIResponsesProvider(OpenAIResponsesConfig{APIKey: "key", Model: "gpt-5.2", ProviderID: "openai", BaseURL: server.URL})
	var payload map[string]any
	options.OnPayload = func(value any, _ *Model) (any, error) {
		encoded, err := json.Marshal(value)
		if err == nil {
			err = json.Unmarshal(encoded, &payload)
		}
		return nil, err
	}
	stream, err := provider.Stream(context.Background(), NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserText("hi")}}}), options)
	if err != nil {
		t.Fatal(err)
	}
	if result := stream.Result(); result.StopReason != StopReasonStop {
		t.Fatalf("stop=%q error=%q", result.StopReason, result.ErrorMessage)
	}
	return payload
}

// upstream: packages/ai/src/api/openai-responses.ts:348 copies options.serviceTier to service_tier.
func TestResponsesServiceTierOption(t *testing.T) {
	if got := captureResponsesPayload(t, StreamOptions{ServiceTier: "priority"})["service_tier"]; got != "priority" {
		t.Fatalf("service_tier = %#v, want priority", got)
	}
	if got, present := captureResponsesPayload(t, StreamOptions{})["service_tier"]; present {
		t.Fatalf("service_tier = %#v, want omitted without the option", got)
	}
	// openai-responses.ts:383-385 sampling parameters override the named request fields.
	if got := captureResponsesPayload(t, StreamOptions{ServiceTier: "priority", SamplingParams: map[string]any{"service_tier": "flex"}})["service_tier"]; got != "flex" {
		t.Fatalf("service_tier = %#v, want flex", got)
	}
}
