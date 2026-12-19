// SPDX-License-Identifier: MIT

package coding

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
)

// copilotFableRecord is the github-copilot zz-fixture-copilot-1 row of a refreshed models-store.json. The generated catalog and Pi's pin carry no such row, so
// the model reaches the session through the remote catalog alone. baseUrl is the faux Copilot endpoint.
const copilotFableRecord = `{"api":"openai-responses","baseUrl":"%s","contextWindow":1000000,"cost":{"input":8,"output":40,"cacheRead":0.2,"cacheWrite":10},"headers":{"User-Agent":"GitHubCopilotChat/0.35.0","Editor-Version":"vscode/1.107.0","Editor-Plugin-Version":"copilot-chat/0.35.0","Copilot-Integration-Id":"vscode-chat"},"id":"zz-fixture-copilot-1","input":["text","image"],"maxTokens":128000,"name":"Copilot Fixture","provider":"github-copilot","reasoning":true,"thinkingLevelMap":{"off":null,"xhigh":"xhigh","max":"max"},"type":"chat"}`

const copilotFableSummaryStream = `data: {"id":"resp_1","object":"response","created":1,"model":"zz-fixture-copilot-1","status":"incomplete","output":[{"type":"message","id":"msg_1","role":"assistant","status":"completed","content":[{"type":"output_text","text":"fable summary","annotations":[]}]}],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}

event: response.completed
data: {"type":"response.completed","response":{"id":"resp_1","object":"response","created":1,"model":"zz-fixture-copilot-1","status":"completed","output":[{"type":"message","id":"msg_1","role":"assistant","status":"completed","content":[{"type":"output_text","text":"fable summary","annotations":[]}]}],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}}

`

type copilotFableRequest struct {
	path, authorization string
	body                map[string]any
}

// copilotFableSession builds the session of a github-copilot zz-fixture-copilot-1 model that only the remote catalog lists, against a Copilot-shaped faux
// endpoint. Pi: packages/coding-agent/src/core/agent-session.ts (compact). Pi 1.5.2 sent the same request and showed the same text for each fault below
// when probed through the parity harness against the same faux server (the faults and the request shape are the contract of this file).
func copilotFableSession(t *testing.T, handler func(n int, w http.ResponseWriter)) (*Session, func() []copilotFableRequest) {
	t.Helper()
	var mu sync.Mutex
	var requests []copilotFableRequest
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		request := copilotFableRequest{path: r.URL.Path, authorization: r.Header.Get("Authorization")}
		if err := json.Unmarshal(raw, &request.body); err != nil {
			t.Errorf("request body: %v", err)
		}
		mu.Lock()
		requests = append(requests, request)
		n := len(requests)
		mu.Unlock()
		handler(n, w)
	}))
	t.Cleanup(endpoint.Close)
	t.Setenv("PIG_HOME", t.TempDir())
	t.Setenv("PI_OFFLINE", "1")
	dir := t.TempDir()
	generatedAt := ai.GetBuiltinModelDataGeneratedAt()
	if generatedAt == nil {
		t.Fatal("the generated catalogs record no generation time")
	}
	entry := ai.ModelsStoreEntry{Models: mustStoredModels([]json.RawMessage{json.RawMessage(fmt.Sprintf(copilotFableRecord, endpoint.URL))}), CheckedAt: new(1.0), LastModified: new(*generatedAt + 1)}
	if err := ai.NewFileModelsStore(filepath.Join(dir, "models-store.json")).Write(t.Context(), "github-copilot", entry); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"compaction":{"keepRecentTokens":1},"retry":{"enabled":true,"maxRetries":2,"baseDelayMs":5}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: dir, AgentDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(services.Close)
	services.Registry().SetRuntimeAPIKey("github-copilot", "copilot-token")
	model, err := BuildModel("github-copilot/zz-fixture-copilot-1", services)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSession(services, SessionOptions{Model: model, ThinkingLevel: ai.ThinkingOff})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	now := time.Now().UnixMilli()
	persistQueueMessage(t, s, queueUser("message to compact", now-1000))
	persistQueueMessage(t, s, agent.AgentMessage{Assistant: queueAssistant(s, "assistant response to compact", 100, 0, ai.StopReasonStop, now-500)})
	s.RefreshContext()
	return s, func() []copilotFableRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]copilotFableRequest(nil), requests...)
	}
}

func copilotFableStream(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = io.WriteString(w, copilotFableSummaryStream)
}
