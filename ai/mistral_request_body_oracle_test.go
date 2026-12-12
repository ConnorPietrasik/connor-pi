//go:build !pig_strip_mistral_conversations

package ai

import (
	"encoding/json"
	"reflect"
	"testing"
)

// The typed lowering of a mistralRequest writes the bytes the general one (Pi's toMistralWirePayload on the payload's JSON) writes, for every member set.
func TestMistralTypedWirePayloadMatchesTheGeneralLowering(t *testing.T) {
	text, temperature, maxTokens, prefix := "t", 0.5, 9, false
	request := mistralRequest{Model: "m", Stream: true, Messages: []mistralMessage{
		{Role: "system", Content: "s"},
		{Role: "user", Content: []mistralContentChunk{{Type: "text", Text: &text}, {Type: "image_url", ImageURL: "data:x"}}},
		{Role: "assistant", Prefix: &prefix, Content: []mistralContentChunk{{Type: "thinking", Thinking: []mistralTextChunk{{Type: "text", Text: "hm"}}}},
			ToolCalls: []mistralToolCallMsg{{ID: "abc123456", Type: "function", Function: mistralToolCallFnMsg{Name: "n", Arguments: "{}"}}}},
		{Role: "tool", ToolCallID: "abc123456", Name: "n", Content: []mistralContentChunk{{Type: "text", Text: &text}}},
	}, Tools: []mistralTool{{Type: "function", Function: mistralToolFn{Name: "n", Description: "d", Parameters: map[string]any{"type": "object"}}}},
		Temperature: &temperature, MaxTokens: &maxTokens, ToolChoice: "any", PromptMode: "reasoning", ReasoningEffort: "high", PromptCacheKey: "s1"}
	typed, err := toMistralWirePayload(request)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := marshalRequestBody(request)
	if err != nil {
		t.Fatal(err)
	}
	general, err := toMistralWirePayload(json.RawMessage(raw))
	if err != nil {
		t.Fatal(err)
	}
	if string(typed) != string(general) {
		t.Fatalf("typed lowering\n got: %s\nwant: %s", typed, general)
	}
	// A member added to mistralRequest must be set here, so that a wire() that drops it fails the comparison.
	fields := reflect.ValueOf(request)
	for i := range fields.NumField() {
		if fields.Field(i).IsZero() {
			t.Fatalf("mistralRequest.%s is not set", fields.Type().Field(i).Name)
		}
	}
}
