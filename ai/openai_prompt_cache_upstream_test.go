package ai

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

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
