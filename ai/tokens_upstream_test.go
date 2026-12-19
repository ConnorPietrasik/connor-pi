package ai

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type tokensUpstreamCase struct {
	name, provider, model string
	api                   API
	oauth                 bool
	effort                string
	googleThinking        bool
}

func abortUsageClass(m *GeneratedModel) int {
	if m.API == APIOpenAICompletions || m.API == APIMistralConversations || m.API == APIOpenAIResponses || m.API == APIOpenAICodexResponses || m.Provider == "zai" || m.Provider == "amazon-bedrock" || m.Provider == "vercel-ai-gateway" || m.Provider == "minimax" {
		return 0
	}
	if m.Provider == "kimi-coding" {
		return 1
	}
	return 2
}

func writeAbortPrefix(t *testing.T, w http.ResponseWriter, m *GeneratedModel) {
	t.Helper()
	text := strings.Repeat("nature 🙈\n", 125)
	input, output := 0, 0
	if abortUsageClass(m) > 0 {
		input = 100
	}
	if abortUsageClass(m) > 1 {
		output = 1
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
	switch m.API {
	case APIAnthropicMessages:
		for _, event := range []map[string]any{
			{"type": "message_start", "message": map[string]any{"id": "msg_abort", "usage": map[string]any{"input_tokens": input, "output_tokens": output}}},
			{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text", "text": ""}},
			{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": text}},
		} {
			write("event: %s\n", event["type"])
			sse(event)
		}
	case APIOpenAICompletions, APIMistralConversations:
		sse(map[string]any{"id": "chatcmpl_abort", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": text}, "finish_reason": nil}}})
	case APIOpenAIResponses, APIOpenAICodexResponses:
		sse(map[string]any{"type": "response.output_item.added", "output_index": 0, "item": map[string]any{"type": "message", "id": "msg_abort", "content": []any{}}})
		sse(map[string]any{"type": "response.output_text.delta", "output_index": 0, "delta": text})
	case APIGoogleGenerativeAI:
		sse(map[string]any{"usageMetadata": map[string]any{"promptTokenCount": input, "candidatesTokenCount": output, "totalTokenCount": input + output}})
		sse(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"role": "model", "parts": []any{map[string]any{"text": text}}}}}})
	default:
		t.Fatalf("unsupported abort API %s", m.API)
	}
}
