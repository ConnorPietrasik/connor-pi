package ai

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func localToolChoiceModel(id, name string) *Model {
	return &Model{ID: id, DisplayName: name, ProviderMeta: ProviderMetadata{API: APIOpenAICompletions, ProviderID: "local-vllm", BaseURL: "http://localhost:8000/v1", Reasoning: true}, Input: []string{"text"}, Capabilities: ModelCapabilities{MaxThinking: ThinkingLevelHigh, ContextWindow: 128000, MaxOutputTokens: 8192}}
}

func captureToolChoiceRequest(t *testing.T, model *Model, request Context, options StreamOptions, chunks []string) (map[string]json.RawMessage, *AssistantMessage, []AssistantMessageEvent) {
	t.Helper()
	provider := NewOpenAIProvider(OpenAIConfig{APIKey: "test", Model: model.ID, ModelMetadata: model, ProviderID: model.ProviderMeta.ProviderID, BaseURL: model.ProviderMeta.BaseURL, Compat: model.ProviderMeta.Compat}).(*openAIProvider)
	var payload map[string]json.RawMessage
	if chunks == nil {
		chunks = []string{`{"choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"prompt_tokens_details":{"cached_tokens":0},"completion_tokens_details":{"reasoning_tokens":0}}}`}
	}
	var sse strings.Builder
	for _, chunk := range chunks {
		fmt.Fprintf(&sse, "data: %s\n\n", chunk)
	}
	provider.client = &http.Client{Transport: openAITestRoundTripperFunc(func(r *http.Request) (*http.Response, error) {
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse.String()))}, nil
	})}
	options.IsReasoning = model.ProviderMeta.Reasoning
	if options.MaxTokens == 0 {
		options.MaxTokens = model.Capabilities.MaxOutputTokens
	}
	stream, err := provider.Stream(t.Context(), NormalizeContext(request), options)
	if err != nil {
		t.Fatal(err)
	}
	var events []AssistantMessageEvent
	for event := range stream.Events(t.Context()) {
		events = append(events, event)
	}
	return payload, stream.Result(), events
}

func toolChoiceHi() Context {
	return Context{Messages: []Message{UserMessage{Content: UserText("Hi")}}}
}
