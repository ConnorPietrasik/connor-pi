package ai

// Ports packages/ai/test/openai-completions-reasoning.test.ts.

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestOpenAICompletionsThinkingSignature(t *testing.T) {
	encryptedDetail := json.RawMessage(`{"type":"reasoning.encrypted","id":"call_1","data":"encrypted"}`)

	t.Run("round-trips", func(t *testing.T) {
		cases := []struct {
			name string
			sig  completionsThinkingSignature
		}{
			{"field", completionsThinkingSignature{kind: completionsThinkingSignatureField, field: "reasoning_content"}},
			{"details", completionsThinkingSignature{kind: completionsThinkingSignatureDetails, details: []json.RawMessage{encryptedDetail}}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got := decodeCompletionsThinkingSignature(encodeCompletionsThinkingSignature(tc.sig))
				if got == nil || !reflect.DeepEqual(*got, tc.sig) {
					t.Fatalf("round-trip %s: got %#v, want %#v", tc.name, got, tc.sig)
				}
			})
		}
	})

	t.Run("reads the stored formats", func(t *testing.T) {
		if got := decodeCompletionsThinkingSignature("reasoning"); got == nil || got.kind != completionsThinkingSignatureField || got.field != "reasoning" {
			t.Fatalf("field: got %#v", got)
		}
		if got := decodeCompletionsThinkingSignature(`[` + string(encryptedDetail) + `]`); got == nil || got.kind != completionsThinkingSignatureDetails || len(got.details) != 1 {
			t.Fatalf("details: got %#v", got)
		}
	})

	t.Run("decodes invalid signatures as nil", func(t *testing.T) {
		invalids := []string{
			"",
			"example-signature",
			"[]",
			"[not json",
			`[{"type":"unknown"}]`,
			"{not json",
		}
		for _, sig := range invalids {
			if got := decodeCompletionsThinkingSignature(sig); got != nil {
				t.Errorf("decodeCompletionsThinkingSignature(%q) = %#v, want nil", sig, got)
			}
		}
	})

	t.Run("reads encrypted details stored on tool calls by older sessions", func(t *testing.T) {
		if got := decodeLegacyToolCallReasoningDetail(string(encryptedDetail)); string(got) != string(encryptedDetail) {
			t.Fatalf("legacy detail = %q, want %q", got, encryptedDetail)
		}
		if got := decodeLegacyToolCallReasoningDetail(`{"type":"reasoning.encrypted","id":"","data":"encrypted"}`); got != nil {
			t.Fatalf("empty id legacy detail = %q, want nil", got)
		}
		if got := decodeLegacyToolCallReasoningDetail("google-thought-signature"); got != nil {
			t.Fatalf("non-json legacy detail = %q, want nil", got)
		}
	})
}
