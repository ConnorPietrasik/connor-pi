package coding

// pi: packages/coding-agent/src/core/agent-session.ts

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	icodingagent "github.com/Pi-in-Go/PiG/internal/codingagent"
)

// slowTokenEndpoint is the transport of a summaryAuthWorld whose OAuth token endpoint, once armed, does not answer until release.
type slowTokenEndpoint struct {
	next    http.RoundTripper
	armed   atomic.Bool
	once    sync.Once
	started chan struct{}
	release chan struct{}
}

func (s *slowTokenEndpoint) RoundTrip(req *http.Request) (*http.Response, error) {
	if s.armed.Load() && req.URL.Host == "auth.kimi.com" {
		s.once.Do(func() { close(s.started) })
		<-s.release
	}
	return s.next.RoundTrip(req)
}

// slowAuthSession is a Session over a registry-built provider (Kimi For Coding's subscription login) whose OAuth credential has expired and whose refresh stays in flight until the test ends. It is not built by CreateAgentSession, so its stream function is not the Model Runtime's and a summary resolves its request auth before it sends anything (agent-session.ts:623-646). refreshing is closed when the refresh has started.
func slowAuthSession(t *testing.T) (session *Session, refreshing <-chan struct{}, completer *fakeCompleter) {
	t.Helper()
	var shape summaryAuthShape
	for _, candidate := range summaryAuthShapes() {
		if candidate.name == "plain-oauth-kimi-coding" {
			shape = candidate
		}
	}
	world := newSummaryAuthWorld(t)
	slow := &slowTokenEndpoint{next: world, started: make(chan struct{}), release: make(chan struct{})}
	http.DefaultTransport = slow
	t.Cleanup(func() { http.DefaultTransport = world })
	agentDir := t.TempDir()
	writeAgentFile(t, agentDir, "settings.json", summaryAuthSettings)
	resolve := shape.setup(t, world, agentDir)
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: t.TempDir(), AgentDir: agentDir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(services.Close)
	session, err = NewSession(services, SessionOptions{Model: resolve(services)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	// The refresh is released, and its credential saved, before the Session and the services close and the agent directory is removed.
	t.Cleanup(func() {
		close(slow.release)
		_ = services.ModelRuntime().SettleCredentialWrites(context.Background())
	})
	services.SettingsManager().ApplyOverrides(icodingagent.Settings{Compaction: &icodingagent.CompactionSettingsJSON{KeepRecentTokens: new(1.)}})
	for _, text := range []string{"q0", "q1", "q2"} {
		for _, message := range []agent.AgentMessage{
			{User: &agent.UserMessage{Role: "user", Content: ai.UserContentBlocks{ai.TextContent{Text: text}}}},
			{Assistant: &agent.AssistantMessage{Role: "assistant", Content: []ai.AssistantContentBlock{ai.TextContent{Text: "answer to " + text}}}},
		} {
			if _, err := session.inner.Load().AppendMessage(message); err != nil {
				t.Fatal(err)
			}
		}
	}
	session.agent.SetMessages(session.inner.Load().BuildContext(nil))
	completer = &fakeCompleter{summary: "must not run"}
	session.completer = completer
	world.advance(services, shape.credentialProvider, 31*time.Minute)
	slow.armed.Store(true)
	return session, slow.started, completer
}
