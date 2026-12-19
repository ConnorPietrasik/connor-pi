package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// .upstream/v0.87.1/packages/ai/test/xai-responses.test.ts:116
func TestXAIResponsesExcludesRetiredAndRedundantModels(t *testing.T) {
	for _, id := range []string{"grok-3", "grok-3-fast", "grok-4.20-0309-non-reasoning", "grok-4.20-0309-reasoning", "grok-build-0.1", "grok-code-fast-1"} {
		if _, ok := LookupModelExact("xai/" + id); ok {
			t.Errorf("retired model %s in catalog", id)
		}
	}
}

func captureXAIResponses(t *testing.T, m *Model, system string, opts StreamOptions) (map[string]any, http.Header, string) {
	t.Helper()
	var body map[string]any
	var headers http.Header
	var url string
	p, ok := NewOpenAIResponsesProvider(OpenAIResponsesConfig{BaseURL: m.ProviderMeta.BaseURL, APIKey: "xai-test-token", Model: m.ID, ProviderID: m.ProviderMeta.ProviderID, Compat: m.ProviderMeta.Compat, IsReasoning: m.ProviderMeta.Reasoning}).(*openAIResponsesProvider)
	if !ok {
		t.Fatal("unexpected provider type")
	}
	p.client = &http.Client{Transport: userAgentTestRoundTripperFunc(func(r *http.Request) (*http.Response, error) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return nil, err
		}
		headers = r.Header.Clone()
		url = r.URL.String()
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.completed\",\"sequence_number\":0,\"response\":{\"id\":\"resp_xai_test\",\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":1,\"output_tokens\":1,\"total_tokens\":2,\"input_tokens_details\":{\"cached_tokens\":0}}}}\n\ndata: [DONE]\n\n"))}, nil
	})}
	t.Cleanup(func() {
		if err := p.Close(); err != nil {
			t.Error(err)
		}
	})
	s, err := p.Stream(t.Context(), NormalizeContext(Context{SystemPrompt: system, Messages: []Message{UserMessage{Content: UserText("hello"), Timestamp: 1}}}), opts)
	if err != nil {
		t.Fatal(err)
	}
	if result := s.Result(); result.StopReason != StopReasonStop {
		t.Fatalf("result = %+v", result)
	}
	if body == nil {
		t.Fatal("request was not captured")
	}
	return body, headers, url
}
