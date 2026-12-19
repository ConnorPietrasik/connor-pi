package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func captureCompletionsCacheRequest(t *testing.T, cfg OpenAIConfig, options StreamOptions) (map[string]json.RawMessage, http.Header) {
	t.Helper()
	provider := NewOpenAIProvider(cfg).(*openAIProvider)
	var payload map[string]json.RawMessage
	var headers http.Header
	provider.client = &http.Client{Transport: openAITestRoundTripperFunc(func(r *http.Request) (*http.Response, error) {
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			return nil, err
		}
		headers = r.Header.Clone()
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":1,\"prompt_tokens_details\":{\"cached_tokens\":0},\"completion_tokens_details\":{\"reasoning_tokens\":0}}}\n\n"))}, nil
	})}
	stream, err := provider.Stream(t.Context(), NormalizeContext(Context{SystemPrompt: "sys", Messages: []Message{UserMessage{Content: UserText("hi")}}}), options)
	if err != nil {
		t.Fatal(err)
	}
	if result := stream.Result(); result.StopReason != StopReasonStop {
		t.Fatal(result)
	}
	return payload, headers
}

func BenchmarkOpenAICompletionsAffinityRequest(b *testing.B) {
	provider := NewOpenAIProvider(OpenAIConfig{Model: "gpt-4o-mini", ProviderID: "openai", APIKey: "test", BaseURL: "https://proxy.example.com/v1", Compat: &OpenAICompat{SendSessionAffinityHeaders: new(true)}}).(*openAIProvider)
	provider.client = &http.Client{Transport: openAITestRoundTripperFunc(func(request *http.Request) (*http.Response, error) {
		if request.Header.Get("x-session-affinity") != "session-benchmark" {
			b.Fatal("missing affinity header")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n"))}, nil
	})}
	transcript := NormalizeContext(Context{SystemPrompt: "You are helpful.", Messages: []Message{UserMessage{Content: UserText("Explain the next step.")}}})
	options := StreamOptions{SessionID: "session-benchmark", CacheRetention: CacheRetentionLong}
	b.ReportAllocs()
	for b.Loop() {
		stream, err := provider.Stream(b.Context(), transcript, options)
		if err != nil {
			b.Fatal(err)
		}
		if result := stream.Result(); result.StopReason != StopReasonStop {
			b.Fatal(result)
		}
	}
}
