package ai

import (
	"reflect"
	"testing"
)

// loneHigh is the WTF-8 spelling of String.fromCharCode(0xd83d).
const loneHigh = "\xed\xa0\xbd"

func TestOpenAICompletionsSanitizesTextButNotReasoningFields(t *testing.T) {
	// openai-completions.ts:1260-1266 filters user parts by raw length before sanitizing; 1316-1319 sanitizes thinking sent as text, while 1338-1339 copies reasoning fields unchanged.
	messages := []Message{
		UserMessage{Content: UserContentBlocks{TextContent{Text: loneHigh}}},
		AssistantMessage{Content: []AssistantContentBlock{ThinkingContent{Thinking: "r" + loneHigh, ThinkingSignature: "reasoning_content"}, TextContent{Text: "a" + loneHigh}}},
	}
	out, err := convertMessages(messages, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || !reflect.DeepEqual(out[0].Content, []oaiContentPart{{Type: "text", Text: new("")}}) || out[1].Content != "a" || out[1].ReasoningContent == nil || *out[1].ReasoningContent != "r"+loneHigh {
		t.Fatalf("messages=%#v", out)
	}
	asText, err := convertMessagesInternal(messages[1:], false, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []oaiContentPart{{Type: "text", Text: new("r")}, {Type: "text", Text: new("a")}}; len(asText) != 1 || !reflect.DeepEqual(asText[0].Content, want) {
		t.Fatalf("thinking-as-text=%#v, want %#v", asText, want)
	}
}
