package ai

// The provider-construction helpers the wire tests share. They came out of the
// provider matrix test, whose Anthropic cases went away with that provider; the
// remaining APIs keep their rows.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
)

func newMatrixProviderWithKey(t *testing.T, m *GeneratedModel, url string, oauth bool, key string) Provider {
	t.Helper()
	switch m.API {
	case APIOpenAICompletions:
		return NewOpenAIProvider(OpenAIConfig{APIKey: key, Model: m.ID, ProviderID: m.Provider, BaseURL: url, Compat: m.Compat})
	case APIOpenAIResponses:
		return NewOpenAIResponsesProvider(OpenAIResponsesConfig{APIKey: key, Model: m.ID, ProviderID: m.Provider, BaseURL: url, Compat: m.Compat, IsReasoning: m.Reasoning})
	case APIOpenAICodexResponses:
		if key == "matrix-key" {
			key = codexTestToken(t, "matrix-account")
		}
		return NewOpenAICodexResponsesProvider(OpenAICodexResponsesConfig{APIKey: key, Model: m.ID, ProviderID: m.Provider, BaseURL: url, Compat: m.Compat})
	default:
		t.Fatalf("unsupported matrix API %s for %s/%s", m.API, m.Provider, m.ID)
		return nil
	}
}

func writeMatrixUsageResponse(t *testing.T, w http.ResponseWriter, api API, text string, cached bool, thoughts ...string) {
	t.Helper()
	thinking := ""
	if len(thoughts) > 0 {
		thinking = thoughts[0]
	}
	write := func(format string, args ...any) {
		if _, err := fmt.Fprintf(w, format, args...); err != nil {
			t.Error(err)
		}
	}
	sse := func(value any) {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Error(err)
			return
		}
		write("data: %s\n\n", raw)
	}
	w.Header().Set("Content-Type", "text/event-stream")
	switch api {
	case APIOpenAICompletions, APIMistralConversations:
		if thinking != "" {
			delta := map[string]any{"reasoning_content": thinking}
			if api == APIMistralConversations {
				delta = map[string]any{"content": []any{map[string]any{"type": "thinking", "thinking": []any{map[string]any{"type": "text", "text": thinking}}}}}
			}
			sse(map[string]any{"id": "chatcmpl_matrix", "choices": []any{map[string]any{"index": 0, "delta": delta}}})
		}
		nativeCached := 0
		if cached {
			nativeCached = 40
		}
		sse(map[string]any{"id": "chatcmpl_matrix", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": text}, "finish_reason": nil}}})
		sse(map[string]any{"id": "chatcmpl_matrix", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": 100, "completion_tokens": 6, "total_tokens": 106, "prompt_tokens_details": map[string]any{"cached_tokens": nativeCached}}})
		write("data: [DONE]\n\n")
	case APIOpenAIResponses, APIOpenAICodexResponses:
		if thinking != "" {
			sse(map[string]any{"type": "response.output_item.added", "output_index": 1, "item": map[string]any{"type": "reasoning", "id": "rs_matrix", "summary": []any{}}})
			sse(map[string]any{"type": "response.reasoning_summary_text.delta", "output_index": 1, "delta": thinking})
			sse(map[string]any{"type": "response.output_item.done", "output_index": 1, "item": map[string]any{"type": "reasoning", "id": "rs_matrix", "summary": []any{map[string]any{"text": thinking}}}})
		}
		nativeCached := 0
		if cached {
			nativeCached = 40
		}
		sse(map[string]any{"type": "response.output_item.added", "output_index": 0, "item": map[string]any{"type": "message", "id": "msg_matrix", "content": []any{}}})
		sse(map[string]any{"type": "response.output_text.delta", "output_index": 0, "delta": text})
		item := map[string]any{"type": "message", "id": "msg_matrix", "role": "assistant", "status": "completed", "content": []any{map[string]any{"type": "output_text", "text": text}}}
		sse(map[string]any{"type": "response.output_item.done", "output_index": 0, "item": item})
		sse(map[string]any{"type": "response.completed", "response": map[string]any{"id": "resp_matrix", "status": "completed", "output": []any{item}, "usage": map[string]any{"input_tokens": 100, "output_tokens": 6, "total_tokens": 106, "input_tokens_details": map[string]any{"cached_tokens": nativeCached}}}})
	case APIGoogleGenerativeAI:
		nativeCached := 0
		if cached {
			nativeCached = 40
		}
		parts := []any{map[string]any{"text": text}}
		if thinking != "" {
			parts = append([]any{map[string]any{"text": thinking, "thought": true}}, parts...)
		}
		sse(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"role": "model", "parts": parts}, "finishReason": "STOP"}}, "usageMetadata": map[string]any{"promptTokenCount": 100, "candidatesTokenCount": 6, "cachedContentTokenCount": nativeCached, "totalTokenCount": 106}})
	default:
		if _, err := io.WriteString(w, "unsupported API"); err != nil {
			t.Error(err)
		}
	}
}

// newMatrixProvider builds the production provider of a catalog model against a test endpoint.
func newMatrixProvider(t *testing.T, m *GeneratedModel, url string, oauth bool) Provider {
	t.Helper()
	return newMatrixProviderWithKey(t, m, url, oauth, "matrix-key")
}

func decodeMatrixRequest(r *http.Request) (any, error) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	if r.Header.Get("Content-Encoding") == "zstd" {
		data, err = decodeZstdFrameForTest(data)
		if err != nil {
			return nil, err
		}
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, err
	}
	return value, nil
}
