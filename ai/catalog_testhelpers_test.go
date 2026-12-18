package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// Test helpers over a catalog record. They lived beside the built-in provider tests; the catalog is empty in this
// fork, but they take a provider and a model id as arguments, so they still describe the records a models.json or
// extension provider declares.
func generatedModelIDs(provider string) []string {
	var ids []string
	for _, model := range GeneratedModels {
		if model.Provider == provider {
			ids = append(ids, model.ID)
		}
	}
	return ids
}

func mustGeneratedModel(t *testing.T, provider, modelID string) *GeneratedModel {
	t.Helper()
	model, ok := LookupModelExact(provider + "/" + modelID)
	if !ok {
		t.Fatalf("missing model %s/%s", provider, modelID)
	}
	return model
}

// captureCatalogCompletionsPayload streams one request for a catalog model
// through the OpenAI Completions provider, configured from the catalog entry
// as the model runtime does, and returns the serialized request body.
func captureCatalogCompletionsPayload(t *testing.T, provider, modelID string, level ModelThinkingLevel) map[string]any {
	t.Helper()
	model := mustGeneratedModel(t, provider, modelID)
	var payload map[string]any
	p := &openAIProvider{cfg: OpenAIConfig{BaseURL: model.BaseURL, APIKey: "test", Model: model.ID, ProviderID: model.Provider, Compat: cloneCompat(model.Compat)}}
	p.client = &http.Client{Transport: openAITestRoundTripperFunc(func(request *http.Request) (*http.Response, error) {
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			return nil, err
		}
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader("data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":1}}\n\n")),
		}, nil
	})}
	stream, err := p.Stream(context.Background(), NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserText("Hi")}}}), StreamOptions{IsReasoning: true, Thinking: level.ReasoningOption()})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if result := stream.Result(); result.StopReason != StopReasonStop {
		t.Fatalf("result = %#v", result)
	}
	return payload
}

func assertThinkingLevelMap(t *testing.T, model *GeneratedModel, want map[ModelThinkingLevel]string) {
	t.Helper()
	for level, value := range want {
		mapped, ok := model.ThinkingLevelMap[level]
		if !ok {
			t.Errorf("%s/%s thinkingLevelMap lacks %s", model.Provider, model.ID, level)
			continue
		}
		got := ""
		if mapped != nil {
			got = *mapped
		}
		if got != value {
			t.Errorf("%s/%s thinkingLevelMap[%s] = %q, want %q (empty means null)", model.Provider, model.ID, level, got, value)
		}
	}
}

// assertCatalogJSON compares a marshalled value against want as JSON, so member order does not matter.
func assertCatalogJSON(t *testing.T, got any, want string) {
	t.Helper()
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var actual, expected any
	if err := json.Unmarshal(data, &actual); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("got %s, want %s", data, want)
	}
}
