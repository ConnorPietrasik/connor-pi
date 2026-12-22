package codingagent

// session_share.go holds the pi.share presentation entry: the system prompt
// and active tool schemas appended to an exported transcript (used by /bug's
// local report bundle). There is no upload: /share is cut.

import (
	"encoding/json"

	"github.com/google/uuid"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/rpcclient"
)

// ShareTool is one tool schema recorded in the pi.share entry.
type ShareTool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  any    `json:"parameters,omitempty"`
}

// ShareState is the agent state the pi.share entry records: upstream
// session.state.systemPrompt and session.state.tools.
type ShareState struct {
	SystemPrompt string
	Tools        []ShareTool
}

// NewShareState captures the system prompt and the active agent tools.
func NewShareState(systemPrompt string, tools []agent.AgentTool) ShareState {
	state := ShareState{SystemPrompt: systemPrompt, Tools: make([]ShareTool, 0, len(tools))}
	for _, tool := range tools {
		schema := tool.Schema()
		shareTool := ShareTool{Name: tool.Name(), Description: schema.Description}
		if schema.Parameters != nil {
			shareTool.Parameters = orderedToolParameters(schema)
		}
		state.Tools = append(state.Tools, shareTool)
	}
	return state
}

// orderedToolParameters encodes the parameters in the schema's source key order, without HTML or line-separator escapes, as JSON.stringify writes Pi's tool.parameters. The export viewer lists parameters in that order (template.js Object.entries(properties)).
func orderedToolParameters(schema ai.ToolSchema) any {
	encoded, err := rpcclient.SerializeJsonLine(schema)
	if err != nil {
		return schema.Parameters
	}
	var wire struct {
		Parameters json.RawMessage `json:"parameters"`
	}
	if err := json.Unmarshal(encoded, &wire); err != nil {
		return schema.Parameters
	}
	return wire.Parameters
}

// AgentStateSystemPrompt returns upstream agent.state.systemPrompt: the prompt replayed from the transcript's system messages (agent.ts:89-91). It excludes a request-only forced prompt and base-prompt changes not yet sent to the model, which AgentSession.systemPrompt includes.
func AgentStateSystemPrompt(messages []agent.AgentMessage) string {
	var systems []ai.Message
	for _, message := range messages {
		if message.System != nil {
			systems = append(systems, *message.System)
		}
	}
	return ai.GetCurrentSystemPrompt(systems)
}

type shareEntryData struct {
	SystemPrompt string      `json:"systemPrompt"`
	Tools        []ShareTool `json:"tools"`
}

type shareEntry struct {
	Type       string         `json:"type"`
	CustomType string         `json:"customType"`
	ID         string         `json:"id"`
	ParentID   *string        `json:"parentId"`
	Timestamp  string         `json:"timestamp"`
	Data       shareEntryData `json:"data"`
}

// CreateShareTrailingEntries returns the trailing pi.share entry carrying the
// system prompt and tool schemas for the session viewer. Mirrors upstream
// createShareTrailingEntries.
func CreateShareTrailingEntries(state ShareState, parentID *string, timestamp string) []any {
	return []any{shareEntry{
		Type:       "custom",
		CustomType: "pi.share",
		ID:         uuid.NewString()[:8],
		ParentID:   parentID,
		Timestamp:  timestamp,
		Data:       shareEntryData(state),
	}}
}

// shareTrailingEntries adapts CreateShareTrailingEntries to TrailingEntries.
func shareTrailingEntries(state ShareState) TrailingEntries {
	return func(parentID *string, timestamp string) []any {
		return CreateShareTrailingEntries(state, parentID, timestamp)
	}
}
