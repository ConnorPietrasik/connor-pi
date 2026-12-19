package ai

import (
	"encoding/json"
	"testing"
)

// Tests for Pi b82477b7b (#12134, closes #10741 #12101):
// On openai-completions, reasoning models default to the "system" instruction role
// (for both the initial system prompt and mid-conversation system messages) unless
// provider == "openai" or baseUrl includes "api.openai.com", or compat.supportsDeveloperRole
// explicitly overrides.

func captureInstructionRoles(t *testing.T, model *Model, ctx Context) []string {
	t.Helper()
	payload, _, _ := captureToolChoiceRequest(t, model, ctx, StreamOptions{}, nil)
	var messages []struct {
		Role string `json:"role"`
	}
	if err := json.Unmarshal(payload["messages"], &messages); err != nil {
		t.Fatalf("unmarshal messages=%s: %v", payload["messages"], err)
	}
	roles := make([]string, len(messages))
	for i, m := range messages {
		roles[i] = m.Role
	}
	return roles
}
