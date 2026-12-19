package ai

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/requestvalidity"
)

func validityToolCall(id string) ToolCall {
	return ToolCall{ID: id, Name: "read", Arguments: JsonObject{"path": id}}
}

func validityToolResult(id string) ToolResultMessage {
	return ToolResultMessage{ToolCallID: id, ToolName: "read", Content: []ToolResultMessageContent{TextContent{Text: "result " + id}}}
}

// orphanAfterSummary is the history that sent HTTP 400 to the owner: /tree navigation landed between the results of parallel calls, so a branch summary sat between result a and the synthetic results of b and c that were placed after it.
func orphanAfterSummary() []Message {
	return []Message{
		UserMessage{Content: UserText("start")},
		AssistantMessage{Content: []AssistantContentBlock{validityToolCall("a"), validityToolCall("b"), validityToolCall("c")}, StopReason: StopReasonToolUse},
		validityToolResult("a"),
		UserMessage{Content: UserContentBlocks{TextContent{Text: "branch summary"}}},
		validityToolResult("b"),
		validityToolResult("c"),
		UserMessage{Content: UserText("next prompt")},
	}
}

func validToolFlow() []Message {
	return []Message{
		UserMessage{Content: UserText("start")},
		AssistantMessage{Content: []AssistantContentBlock{validityToolCall("a"), validityToolCall("b")}, StopReason: StopReasonToolUse},
		validityToolResult("a"),
		validityToolResult("b"),
		AssistantMessage{Content: []AssistantContentBlock{TextContent{Text: "done"}}, StopReason: StopReasonStop},
		UserMessage{Content: UserText("next prompt")},
	}
}

// textAfterCall is a valid tool flow whose assistant message carries text after its tool call, as a model may stream it. Pi's Responses converter emits the blocks in order (openai-responses-shared.ts convertResponsesMessages: a function_call item, then a message item), and OpenAI documents only a missing output or a missing call as errors.
func textAfterCall() []Message {
	return []Message{
		UserMessage{Content: UserText("start")},
		AssistantMessage{Content: []AssistantContentBlock{validityToolCall("a"), TextContent{Text: "reading it now"}}, StopReason: StopReasonToolUse},
		validityToolResult("a"),
		AssistantMessage{Content: []AssistantContentBlock{TextContent{Text: "done"}}, StopReason: StopReasonStop},
		UserMessage{Content: UserText("next prompt")},
	}
}

// The faux providers serialize no provider body, so the transcript check is the only one they get.
func TestFauxProviderTranscriptIsChecked(t *testing.T) {
	provider := NewFauxProvider(FauxConfig{})
	provider.SetResponses([]FauxResponseStep{fauxUpstreamText("one"), fauxUpstreamText("two")})
	ctx, collector := requestvalidity.Collect(t.Context())
	if stream, err := provider.Stream(ctx, NormalizeContext(Context{Messages: validToolFlow()}), StreamOptions{}); err != nil {
		t.Fatal(err)
	} else {
		_ = stream.Result()
	}
	if got := collector.Violations(); len(got) != 0 {
		t.Fatalf("a valid tool flow was reported: %v", got)
	}
	if stream, err := provider.Stream(ctx, NormalizeContext(Context{Messages: orphanAfterSummary()}), StreamOptions{}); err != nil {
		t.Fatal(err)
	} else {
		_ = stream.Result()
	}
	if got := collector.Violations(); len(got) == 0 || !strings.Contains(got[0], "transcript result-has-call") {
		t.Fatalf("violations = %v, want a transcript result-has-call", got)
	}
}
