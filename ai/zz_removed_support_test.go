package ai

import (
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
)

// mustTools decodes a tool schema list literal.
func mustTools(t *testing.T, raw string) []ToolSchema {
	t.Helper()
	var tools []ToolSchema
	if err := json.Unmarshal([]byte(raw), &tools); err != nil {
		t.Fatal(err)
	}
	return tools
}

// sharedModel is a model of one API for a wire-shape test.
func sharedModel(id, provider string, api API, reasoning bool, input []string, compat *ModelCompat) *Model {
	return &Model{ID: id, Input: input, ProviderMeta: ProviderMetadata{ProviderID: provider, API: api, Reasoning: reasoning, Compat: compat}}
}

func mistralStreamBodies() [][][]byte {
	random := rand.New(rand.NewSource(20261108))
	pick := func(options ...string) string { return options[random.Intn(len(options))] }
	var bodies [][][]byte
	for range 3000 {
		var body strings.Builder
		emit := func(data any) {
			encoded, _ := json.Marshal(data)
			body.WriteString("data: " + string(encoded) + pick("\n\n", "\n\n", "\r\n\r\n"))
		}
		usage := func() map[string]any {
			u := map[string]any{"prompt_tokens": random.Intn(50), "completion_tokens": random.Intn(50), "total_tokens": random.Intn(100)}
			if random.Intn(3) == 0 {
				u["completion_tokens_details"] = map[string]any{"reasoning_tokens": random.Intn(20)}
			}
			return u
		}
		emit(map[string]any{"id": "chatcmpl-1", "model": "mistral-small-latest", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"role": "assistant", "content": "hi"}, "finish_reason": nil}}})
		emit(map[string]any{"id": "chatcmpl-1", "model": "mistral-small-latest", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": "!"}, "finish_reason": "stop"}}, "usage": usage()})
		body.WriteString("data: [DONE]")
		bodies = append(bodies, [][]byte{[]byte(body.String())})
	}
	return bodies
}
