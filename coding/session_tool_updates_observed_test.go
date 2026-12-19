package coding

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
)

// updateProbeTool records agent.ToolUpdatesObserved for the callback the loop gave it and sends two updates either way.
type updateProbeTool struct{ observed *atomic.Bool }

func (updateProbeTool) ExecutionMode() agent.ToolExecutionMode { return agent.ToolModeParallel }
func (updateProbeTool) Name() string                           { return "probe" }
func (updateProbeTool) Label() string                          { return "probe" }
func (updateProbeTool) Schema() ai.ToolSchema {
	return ai.ToolSchema{Name: "probe", Description: "Probe", Parameters: map[string]any{"type": "object", "properties": map[string]any{}}}
}
func (p updateProbeTool) Execute(ctx context.Context, _ string, _ json.RawMessage, onUpdate agent.ToolUpdateCallback) (agent.AgentToolResult, error) {
	p.observed.Store(agent.ToolUpdatesObserved(ctx, onUpdate))
	for _, text := range []string{"one", "two"} {
		onUpdate(agent.AgentToolResult{Content: []ai.ToolResultMessageContent{ai.TextContent{Text: text}}, Details: map[string]any{}})
	}
	return agent.AgentToolResult{Content: []ai.ToolResultMessageContent{ai.TextContent{Text: "done"}}, Details: map[string]any{}}, nil
}

func updateProbeStream(_ context.Context, _ *ai.Model, request ai.TranscriptContext, _ ai.StreamOptions) (*ai.AssistantMessageEventStream, error) {
	message := &ai.AssistantMessage{Content: []ai.AssistantContentBlock{ai.TextContent{Text: "done"}}, API: ai.APIAnthropicMessages, Provider: "anthropic", Model: "mock", StopReason: ai.StopReasonStop, Timestamp: time.Now().UnixMilli()}
	raw, err := json.Marshal(request.Messages())
	if err != nil {
		return nil, err
	}
	answered := strings.Contains(string(raw), `"role":"toolResult"`)
	if !answered {
		message.Content = []ai.AssistantContentBlock{ai.ToolCall{ID: "call", Name: "probe", Arguments: ai.JsonObject{}}}
		message.StopReason = ai.StopReasonToolUse
	}
	partial := *message
	partial.Content = []ai.AssistantContentBlock{}
	return newSessionTestStream(ai.StartEvent{Partial: &partial}, ai.DoneEvent{Reason: message.StopReason, Message: message}), nil
}
