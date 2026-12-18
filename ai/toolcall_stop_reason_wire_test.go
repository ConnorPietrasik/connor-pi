//go:build !pig_strip_mistral_conversations

package ai

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func assertWireStopReason(t *testing.T, stream *AssistantMessageEventStream, want StopReason) {
	t.Helper()
	result := stream.Result()
	if result.StopReason != want {
		t.Fatalf("message stop reason = %q, want %q", result.StopReason, want)
	}
	if len(result.Content) != 1 {
		t.Fatalf("message content = %#v, want one tool call", result.Content)
	}
	if _, ok := result.Content[0].(ToolCall); !ok {
		t.Fatalf("message content[0] = %T, want ToolCall", result.Content[0])
	}
	var terminal StopReason
	for event := range stream.Events(context.Background()) {
		if done, ok := event.(DoneEvent); ok {
			terminal = done.Reason
		}
	}
	if terminal != want {
		t.Fatalf("terminal stop reason = %q, want %q", terminal, want)
	}
}

// Upstream OpenAI Completions maps the provider finish reason directly even
// when the streamed content contains tool calls. The agent loop independently
// derives continuation from that content.
func TestOpenAICompletionsWireToolCallsPreserveStop(t *testing.T) {
	for _, providerID := range []string{"openai", "github-copilot"} {
		for _, finishReason := range []string{"stop", "end"} {
			t.Run(providerID+"/"+finishReason, func(t *testing.T) {
				wire := fmt.Sprintf(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call-1","type":"function","function":{"name":"read","arguments":"{}"}}]},"finish_reason":%q}]}

`, finishReason) +
					"data: [DONE]\n\n"
				provider := &openAIProvider{}
				builder := newAssistantStreamBuilder(context.Background(), APIOpenAICompletions, providerID, "model")
				provider.parseSSE(context.Background(), strings.NewReader(wire), builder, nil)
				assertWireStopReason(t, builder.stream, StopReasonStop)
			})
		}
	}
}

// OpenAI Responses is shared by stock OpenAI, Copilot Responses, Azure, and
// Codex. Each route must preserve the function-call-over-completed rule.
func TestOpenAIResponsesWireToolCallsOverrideCompleted(t *testing.T) {
	tests := []struct {
		name       string
		api        API
		providerID string
	}{
		{name: "openai", api: APIOpenAIResponses, providerID: "openai"},
		{name: "github-copilot", api: APIOpenAIResponses, providerID: "github-copilot"},
		{name: "codex", api: APIOpenAICodexResponses, providerID: "openai-codex"},
	}
	for _, test := range tests {
		for _, status := range []string{"", "completed", "in_progress", "queued"} {
			name := status
			if name == "" {
				name = "missing-status"
			}
			t.Run(test.name+"/"+name, func(t *testing.T) {
				wire := fmt.Sprintf(`data: {"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"item-1","call_id":"call-1","name":"read","arguments":"{}"}}

data: {"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","id":"item-1","call_id":"call-1","name":"read","arguments":"{}"}}

data: {"type":"response.completed","response":{"id":"response-1","status":%q}}

`, status)
				provider := &openAIResponsesProvider{cfg: OpenAIResponsesConfig{ProviderID: test.providerID, Model: "model"}}
				builder := newAssistantStreamBuilder(context.Background(), test.api, test.providerID, "model")
				provider.parseResponsesSSE(context.Background(), strings.NewReader(wire), builder, nil)
				assertWireStopReason(t, builder.stream, StopReasonToolUse)
			})
		}
	}
}

func TestPiMessagesWireToolCallPreservesStop(t *testing.T) {
	baseURL, _ := startPiMessagesServer(t, piMessagesResponder{events: []any{
		map[string]any{"type": "toolcall_start", "contentIndex": 0, "id": "call-1", "toolName": "read"},
		map[string]any{"type": "toolcall_end", "contentIndex": 0, "toolCall": map[string]any{"type": "toolCall", "id": "call-1", "name": "read", "arguments": map[string]any{}}},
		map[string]any{"type": "done", "reason": "stop", "usage": piMessagesTestUsage},
	}})
	provider := newTestPiMessagesProvider(baseURL, nil)
	stream, err := provider.Stream(context.Background(), piMessagesTestContext(), StreamOptions{})
	if err != nil {
		t.Fatal(err)
	}
	assertWireStopReason(t, stream, StopReasonStop)
}

func TestToolCallDonePreservesProviderTerminalReasons(t *testing.T) {
	for _, reason := range []StopReason{StopReasonStop, StopReasonToolUse, StopReasonLength, StopReasonDeferred} {
		t.Run(fmt.Sprintf("done_%s", reason), func(t *testing.T) {
			message := testAssistant(reason)
			message.Content = []AssistantContentBlock{ToolCall{ID: "call-1", Name: "read", Arguments: JsonObject{}}}
			stream := NewAssistantMessageEventStream()
			if err := stream.Push(StartEvent{Partial: testAssistant(StopReasonPending)}); err != nil {
				t.Fatal(err)
			}
			if err := stream.Push(DoneEvent{Reason: reason, Message: message}); err != nil {
				t.Fatal(err)
			}
			if stream.Result().StopReason != reason {
				t.Fatalf("stop reason = %q, want %q", stream.Result().StopReason, reason)
			}
		})
	}
	for _, reason := range []StopReason{StopReasonError, StopReasonAborted} {
		t.Run(fmt.Sprintf("error_%s", reason), func(t *testing.T) {
			message := testAssistant(reason)
			message.Content = []AssistantContentBlock{ToolCall{ID: "call-1", Name: "read", Arguments: JsonObject{}}}
			stream := NewAssistantMessageEventStream()
			if err := stream.Push(ErrorEvent{Reason: reason, Error: message}); err != nil {
				t.Fatal(err)
			}
			if stream.Result().StopReason != reason {
				t.Fatalf("stop reason = %q, want %q", stream.Result().StopReason, reason)
			}
		})
	}
}
