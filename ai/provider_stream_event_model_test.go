package ai

import "testing"

// google-generative-ai.ts:107 and google-vertex.ts:116 hand the observer the model the caller selected; the direct path keeps it. This fork reaches the same hand-off through openai-completions, which the google APIs it strips used to carry.
func TestStreamSimpleHandsObserversTheSelectedModel(t *testing.T) {
	chunk := `{"id":"c1","object":"chat.completion.chunk","created":1,"model":"fixture","choices":[{"index":0,"delta":{"content":"hello"},"finish_reason":"stop"}]}`
	server := serveSSE(t, sseFrames(chunk, "[DONE]"))
	model := &Model{ID: "fixture", DisplayName: "fixture", Input: []string{"text"}, ProviderMeta: ProviderMetadata{ProviderID: "fixture", API: APIOpenAICompletions, BaseURL: server.URL}}
	recorder := &providerEventRecorder{}
	stream, err := StreamSimple(t.Context(), model, helloTranscript(), StreamOptions{APIKey: "test-api-key", OnProviderStreamEvent: recorder.observe})
	if err != nil {
		t.Fatal(err)
	}
	if result := stream.Result(); result.StopReason != StopReasonStop {
		t.Fatalf("result = %#v", result)
	}
	_, models := recorder.snapshot()
	if len(models) != 1 || models[0] != model {
		t.Fatalf("observed models = %#v, want the selected model", models)
	}
}
