package coding

// pi: packages/coding-agent/src/core/agent-session.ts
// pi: packages/coding-agent/src/core/usage-totals.ts

import (
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	icodingagent "github.com/Pi-in-Go/PiG/internal/codingagent"
)

func statsUser(text string, timestamp int64) agent.AgentMessage {
	return agent.AgentMessage{User: &agent.UserMessage{Role: agent.RoleUser, Content: ai.UserContentBlocks{ai.TextContent{Text: text}}, Timestamp: timestamp}}
}

func statsAssistant(text string, tokens int, timestamp int64) agent.AgentMessage {
	return agent.AgentMessage{Assistant: &agent.AssistantMessage{Role: agent.RoleAssistant, Content: []ai.AssistantContentBlock{ai.TextContent{Text: text}}, API: "openai-completions", Provider: "openai", ModelID: "chat-latest", Usage: &ai.Usage{Input: tokens, TotalTokens: tokens}, StopReason: ai.StopReasonStop, Timestamp: timestamp}}
}

func appendStatsMessage(t *testing.T, s *Session, message agent.AgentMessage) string {
	t.Helper()
	id, err := s.inner.Load().AppendMessage(message)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func newStatsUpstreamSession(t *testing.T) *Session {
	t.Helper()
	services := newTestServices(t)
	if err := services.Auth().Set("openai", ai.Credential{Type: ai.CredentialAPIKey, Key: "test-key"}); err != nil {
		t.Fatal(err)
	}
	model := services.ModelRuntime().GetModel("openai", "chat-latest")
	if model == nil {
		t.Fatal("upstream fixture model is absent")
	}
	// The upstream fixture constructs AgentSession directly around an empty manager, not through SDK initialization that appends model/thinking metadata.
	session, err := NewSession(services, SessionOptions{existing: icodingagent.NewSession("stats", services.CWD()), Model: model, NoSession: true, SkipBuiltinTools: true, SystemPrompt: "You are a helpful assistant.", ThinkingLevel: ai.ThinkingHigh})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	eventsCh := session.Events()
	go func() {
		defer close(done)
		for event := range eventsCh {
			AcknowledgeEvent(event)
		}
	}()
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
		<-done
	})
	return session
}
