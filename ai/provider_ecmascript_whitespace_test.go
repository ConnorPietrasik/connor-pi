//go:build !pig_strip_mistral_conversations

package ai

import (
	"reflect"
	"testing"
)

// ecmaScriptBlankCases separate String.prototype.trim from Go's Unicode White_Space: BOM is ECMAScript whitespace but not Unicode White_Space, and NEL is the reverse.
var ecmaScriptBlankCases = []struct {
	name, text string
	blank      bool
}{
	{"ASCII", " \t\r\n", true},
	{"NBSP", "\u00a0", true},
	{"BOM", "\ufeff", true},
	{"BOM with spaces", " \ufeff\t", true},
	{"NEL", "\u0085", false},
	{"NEL with spaces", " \u0085 ", false},
}

func ecmaScriptBlankBlocks(text string) map[string]AssistantContentBlock {
	return map[string]AssistantContentBlock{
		"text":     TextContent{Text: text},
		"thinking": ThinkingContent{Thinking: text, ThinkingSignature: "reasoning_content"},
	}
}

func TestOpenAICompletionsAssistantBlankUsesECMAScriptTrim(t *testing.T) {
	// Pi openai-completions.ts:1290-1292 and 1313 filter text and thinking blocks by block.trim().length. The tool call keeps the message itself, which 1385-1395 would otherwise skip without content, so the trim alone decides each field.
	for _, tc := range ecmaScriptBlankCases {
		for kind, block := range ecmaScriptBlankBlocks(tc.text) {
			t.Run(tc.name+"/"+kind, func(t *testing.T) {
				call := ToolCall{ID: "call", Name: "tool", Arguments: JsonObject{}}
				out, err := convertMessages([]Message{AssistantMessage{Content: []AssistantContentBlock{block, call}}}, false, nil)
				if err != nil {
					t.Fatal(err)
				}
				var got []string
				for _, message := range out {
					if content, ok := message.Content.(string); ok && content != "" {
						got = append(got, content)
					}
					if message.ReasoningContent != nil {
						got = append(got, *message.ReasoningContent)
					}
				}
				assertECMAScriptBlank(t, got, tc.text, tc.blank)
			})
		}
	}
}

func TestOpenAICompletionsSkipsReasoningOnlyAssistantMessages(t *testing.T) {
	// Pi openai-completions.ts:1385-1395 skips an assistant message with no content and no tool_calls, whatever reasoning fields it carries.
	for _, signature := range []string{"reasoning_content", "reasoning", "reasoning_text"} {
		out, err := convertMessages([]Message{AssistantMessage{Content: []AssistantContentBlock{ThinkingContent{Thinking: "reason", ThinkingSignature: signature}}}}, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(out) != 0 {
			t.Errorf("signature %s: sent %#v, want no assistant message", signature, out)
		}
	}
}

func assertECMAScriptBlank(t *testing.T, got []string, text string, blank bool) {
	t.Helper()
	var want []string
	if !blank {
		want = []string{text}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sent %q, want %q", got, want)
	}
}
