package coding

import (
	"encoding/json"
	"github.com/Pi-in-Go/PiG/ai"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

// keylessAuthFixture is a Session over a scratch agent directory whose models.json providers all point at one local listener, which counts the
// requests that reach it.
type keylessAuthFixture struct {
	services *AgentSessionServices
	runtime  *ModelRuntime
	url      string
	requests *atomic.Int64
}

// newKeylessAuthFixture writes providers (models.json provider bodies without a baseUrl) and creates the services. OLLAMA_HOST names the
// listener when ollamaHost is set and is empty otherwise.
func newKeylessAuthFixture(t *testing.T, providers map[string]map[string]any, ollamaHost bool) keylessAuthFixture {
	t.Helper()
	clearProviderEnvKeys(t)
	requests := new(atomic.Int64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, `{"error":{"message":"fixture request captured"}}`, http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("PIG_HOME", t.TempDir())
	t.Setenv("OLLAMA_HOST", "")
	if ollamaHost {
		t.Setenv("OLLAMA_HOST", server.URL)
	}
	if len(providers) > 0 {
		for _, provider := range providers {
			provider["baseUrl"] = server.URL
		}
		config, err := json.Marshal(map[string]any{"providers": providers})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "models.json"), config, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: dir, AgentDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(services.Close)
	return keylessAuthFixture{services: services, runtime: services.ModelRuntime(), url: server.URL, requests: requests}
}

func (f keylessAuthFixture) session(t *testing.T, model *ai.Model) *Session {
	t.Helper()
	if refreshed := f.runtime.Refresh(t.Context(), ai.ModelsRefreshOptions{AllowNetwork: new(false)}); refreshed.Aborted {
		t.Fatalf("refresh=%v", refreshed)
	}
	session, err := NewSession(f.services, SessionOptions{Model: model, NoSession: true, SkipBuiltinTools: true})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	events := session.Events()
	go func() {
		defer close(done)
		for event := range events {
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

// The other gates read the same configured set, and the name "ollama" opens none of them. A model object an extension builds by hand for a
// provider nothing registers is refused at setModel (agent-session.ts:2646 `No API key for ${model.provider}/${model.id}`), at the extension's
// setModel action (agent-session.ts:3584 answers false) and at the request (agent-session.ts:574-603: no auth, no request).
func TestKeylessProviderNameOpensNoModelGate(t *testing.T) {
	for _, provider := range []string{"ollama", "nonesuch"} {
		t.Run(provider, func(t *testing.T) {
			f := newKeylessAuthFixture(t, map[string]map[string]any{"start": {"api": "openai-completions", "apiKey": "start-key", "models": []map[string]any{{"id": "m"}}}}, true)
			session := f.session(t, f.runtime.GetModel("start", "m"))
			object := handBuiltModelObject(t, provider, "handmade-9", ai.APIOpenAICompletions, f.url)
			if err := session.CheckModelAuth(object); err == nil || err.Error() != "No API key for "+provider+"/handmade-9" {
				t.Errorf("setModel's auth check = %v, want Pi's `No API key for %s/handmade-9`", err, provider)
			}
			bound := f.runtime.BindModelObject(object)
			if switched, err := session.ExtensionSetModel(t.Context(), bound); err != nil || switched {
				t.Errorf("an extension's setModel = %t, %v, want false", switched, err)
			}
			message := f.runtime.CompleteSimple(t.Context(), bound, ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText("hello")}}}, ai.StreamOptions{})
			if message.StopReason != ai.StopReasonError {
				t.Errorf("a request for the object ended with %s, want an error: %+v", message.StopReason, message)
			}
			if sent := f.requests.Load(); sent != 0 {
				t.Errorf("%d request(s) reached the listener for a provider without credentials", sent)
			}
		})
	}
}
