package ai

import (
	"encoding/json"
	"testing"
)

func replayToolChoiceContext(provider, id, thinking, signature string, followup bool) Context {
	blocks := []AssistantContentBlock{}
	if thinking != "" {
		blocks = append(blocks, ThinkingContent{Thinking: thinking, ThinkingSignature: signature})
	}
	blocks = append(blocks, ToolCall{ID: "call_1", Name: "read", Arguments: JsonObject{"path": "README.md"}})
	ctx := Context{Messages: []Message{UserMessage{Content: UserText("Read README.md")}, AssistantMessage{API: APIOpenAICompletions, Provider: provider, Model: id, Content: blocks, StopReason: StopReasonToolUse}, ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Content: []ToolResultMessageContent{TextContent{Text: "contents"}}}}}
	if followup {
		ctx.Messages = append(ctx.Messages, UserMessage{Content: UserText("Continue")})
	}
	return ctx
}

func firstToolChoiceAssistant(t *testing.T, payload map[string]json.RawMessage) map[string]json.RawMessage {
	t.Helper()
	var messages []map[string]json.RawMessage
	if err := json.Unmarshal(payload["messages"], &messages); err != nil {
		t.Fatal(err)
	}
	for _, message := range messages {
		if string(message["role"]) == `"assistant"` {
			return message
		}
	}
	t.Fatal("no assistant message")
	return nil
}
