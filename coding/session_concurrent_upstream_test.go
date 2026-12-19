package coding

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	icodingagent "github.com/Pi-in-Go/PiG/internal/codingagent"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/inproc"
)

// concurrentFixtureProvider is the provider identity the concurrency fixtures authenticate as. Upstream used anthropic, which this fork no longer registers; the session refuses a prompt whose provider is unknown to the registry, so the fixture needs one that survives.
const concurrentFixtureProvider = "openai"

// The original MockAssistantStream emits an aborted ErrorEvent whose message still has stopReason=stop. Keep that payload, rather than silently replacing the test's terminal message.
type concurrentProvider struct {
	mode        string
	started     chan struct{}
	once        sync.Once
	jobs        sync.WaitGroup
	sawSteering atomic.Bool
}

func (*concurrentProvider) ID() string     { return concurrentFixtureProvider }
func (p *concurrentProvider) Close() error { p.jobs.Wait(); return nil }
func concurrentMessage(text string) *ai.AssistantMessage {
	return &ai.AssistantMessage{Content: []ai.AssistantContentBlock{ai.TextContent{Text: text}}, API: ai.APIOpenAICompletions, Provider: concurrentFixtureProvider, Model: "mock", StopReason: ai.StopReasonStop, Timestamp: time.Now().UnixMilli()}
}
func (p *concurrentProvider) Stream(ctx context.Context, request ai.TranscriptContext, _ ai.StreamOptions) (*ai.AssistantMessageEventStream, error) {
	raw, err := json.Marshal(request.Messages())
	if err != nil {
		return nil, err
	}
	var messages []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(raw, &messages); err != nil {
		return nil, err
	}
	hasResult, steered := false, false
	for _, m := range messages {
		if m.Role == "toolResult" {
			hasResult = true
		}
		if m.Role != "user" {
			continue
		}
		var text string
		if json.Unmarshal(m.Content, &text) != nil {
			var parts []struct{ Type, Text string }
			if err := json.Unmarshal(m.Content, &parts); err != nil {
				return nil, err
			}
			var texts []string
			for _, part := range parts {
				if part.Type == "text" {
					texts = append(texts, part.Text)
				}
			}
			text = strings.Join(texts, "\n")
		}
		if text == "Steer from extension" {
			steered = true
		}
	}
	if p.mode == "tool" || p.mode == "slow" {
		m := concurrentMessage("done")
		m.Usage.Input = 1
		m.Usage.Output = 1
		m.Usage.TotalTokens = 2
		if !hasResult {
			m.Content = []ai.AssistantContentBlock{}
			if p.mode == "slow" {
				m.Content = append(m.Content, ai.TextContent{Text: "calling tool"})
			}
			m.Content = append(m.Content, ai.ToolCall{ID: "toolu_1", Name: "dummy", Arguments: ai.JsonObject{"q": "x"}})
			if p.mode == "tool" {
				m.Content = append(m.Content, ai.ToolCall{ID: "toolu_2", Name: "dummy", Arguments: ai.JsonObject{"q": "y"}})
			}
			m.StopReason = ai.StopReasonToolUse
		}
		partial := *m
		partial.Content = []ai.AssistantContentBlock{}
		return newSessionTestStream(ai.StartEvent{Partial: &partial}, ai.DoneEvent{Reason: m.StopReason, Message: m}), nil
	}
	if p.mode == "sequential" || steered {
		text := "Done"
		if steered {
			p.sawSteering.Store(true)
			text = "Steered"
		}
		return newSessionTestStream(ai.StartEvent{Partial: concurrentMessage("")}, ai.DoneEvent{Reason: ai.StopReasonStop, Message: concurrentMessage(text)}), nil
	}
	stream := newSessionTestStream(ai.StartEvent{Partial: concurrentMessage("")})
	p.jobs.Go(func() {
		p.once.Do(func() { close(p.started) })
		<-ctx.Done()
		_ = stream.Push(ai.ErrorEvent{Reason: ai.StopReasonAborted, Error: concurrentMessage("Aborted")})
	})
	return stream, nil
}

type concurrentDummyTool struct{}

func (concurrentDummyTool) ExecutionMode() agent.ToolExecutionMode { return agent.ToolModeParallel }

func (concurrentDummyTool) Name() string  { return "dummy" }
func (concurrentDummyTool) Label() string { return "dummy" }
func (concurrentDummyTool) Schema() ai.ToolSchema {
	return ai.ToolSchema{Name: "dummy", Description: "Dummy tool", Parameters: map[string]any{"type": "object", "properties": map[string]any{"q": map[string]any{"type": "string"}}, "required": []string{"q"}}}
}
func (concurrentDummyTool) Execute(_ context.Context, _ string, args json.RawMessage, _ agent.ToolUpdateCallback) (agent.AgentToolResult, error) {
	var params struct {
		Q string `json:"q"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return agent.AgentToolResult{}, err
	}
	return agent.AgentToolResult{Content: []ai.ToolResultMessageContent{ai.TextContent{Text: "result:" + params.Q}}, Details: map[string]any{}}, nil
}

func newConcurrentSession(t *testing.T, p *concurrentProvider, ext extension.Extension, tools ...agent.AgentTool) *Session {
	t.Helper()
	catalog, ok := ai.LookupModelExact(concurrentFixtureProvider + "/gpt-5")
	if !ok {
		t.Fatal("upstream fixture model missing")
	}
	model := catalog.ToModel()
	model.Provider = p
	var runner *inproc.Runner
	if ext.Handlers != nil {
		runner = inproc.NewRunner([]extension.Extension{ext}, t.TempDir())
	}
	options := SessionOptions{Model: model, NoSession: true, SkipBuiltinTools: len(tools) > 0, Tools: tools, Runner: runner}
	if len(tools) == 0 {
		options.InitialActiveToolNames = []string{"read", "bash", "edit", "write"}
	}
	services := newTestServices(t)
	if err := services.Auth().Set(concurrentFixtureProvider, ai.Credential{Type: ai.CredentialAPIKey, Key: "test-key"}); err != nil {
		t.Fatal(err)
	}
	session, err := NewSession(services, options)
	if err != nil {
		t.Fatal(err)
	}
	// The upstream fixture injects Agent.streamFn directly, not the SDK ModelRuntime wrapper. Its mock can answer a request whose signal is already aborted.
	session.Agent().SetStreamFunction(func(ctx context.Context, _ *ai.Model, request ai.TranscriptContext, options ai.StreamOptions) (*ai.AssistantMessageEventStream, error) {
		return p.Stream(ctx, request, options)
	})
	// Upstream injects an Agent whose initial system/tools message is not yet in the SessionManager. SetSystemPrompt would instead create a per-request override in Go.
	initialAgent := mustNewAgent(agent.AgentOptions{Model: model, SystemPrompt: "Test", Tools: tools})
	session.Agent().SetMessages(initialAgent.Messages())
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for range session.Events() {
		}
	}()
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
		if err := p.Close(); err != nil {
			t.Error(err)
		}
		<-drained
	})
	return session
}

func concurrentPersistedRoles(session *Session) []string {
	var roles []string
	for _, entry := range session.inner.Load().GetEntries() {
		if message, ok := entry.(icodingagent.MessageEntry); ok {
			roles = append(roles, message.Message.Role())
		}
	}
	return roles
}
