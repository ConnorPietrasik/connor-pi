package ai

// pi: packages/ai/src/providers/meta.ts

// Covers .upstream/current/packages/ai/src/providers/meta.ts and meta.models.ts:
// the generated catalog shard and the openai-responses request a Meta model
// sends. Upstream has no dedicated provider test file.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// captureMetaResponsesRequest streams one request for a Meta catalog model as
// the model runtime configures it and returns the request URL, headers, and body.
func captureMetaResponsesRequest(t *testing.T, modelID string, level ModelThinkingLevel) (string, http.Header, map[string]any) {
	t.Helper()
	model := mustGeneratedModel(t, "meta", modelID)
	var requestURL string
	var headers http.Header
	var payload map[string]any
	provider := NewOpenAIResponsesProvider(OpenAIResponsesConfig{
		BaseURL: model.BaseURL, APIKey: "LLM|minted-key", Model: model.ID, ProviderID: model.Provider,
		IsReasoning: model.Reasoning, Compat: cloneCompat(model.Compat),
	}).(*openAIResponsesProvider)
	provider.client = &http.Client{Transport: responsesTestRoundTripperFunc(func(request *http.Request) (*http.Response, error) {
		requestURL = request.URL.String()
		headers = request.Header.Clone()
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n"))}, nil
	})}
	stream, err := provider.Stream(context.Background(), NormalizeContext(Context{SystemPrompt: "be brief", Messages: []Message{UserMessage{Content: UserText("hi")}}}), StreamOptions{Thinking: level.ReasoningOption()})
	if err != nil {
		t.Fatal(err)
	}
	if result := stream.Result(); result.StopReason != StopReasonStop {
		t.Fatalf("result = %#v", result)
	}
	return requestURL, headers, payload
}
