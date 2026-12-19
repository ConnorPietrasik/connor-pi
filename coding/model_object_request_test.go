package coding

// pi: packages/coding-agent/src/core/model-runtime.ts

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// decodeModelObject is the model a setModel call's object decodes to (subprocess.handleSetModel): no backend, every member the object carries.
func decodeModelObject(t *testing.T, raw []byte) *ai.Model {
	t.Helper()
	decoded, known, err := ai.DecodeStoredModel(raw)
	model, _ := decoded.(*ai.Model)
	if err != nil || !known || model == nil {
		t.Fatalf("decode model object %s: known=%t err=%v", raw, known, err)
	}
	return model
}

// editedModelObject is the object of model after edit, as an extension that took the model from the registry and changed members passes it to setModel.
func editedModelObject(t *testing.T, model *ai.Model, edit func(object map[string]any)) *ai.Model {
	t.Helper()
	raw, err := extension.ModelObject(model)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(object)
	}
	if raw, err = json.Marshal(object); err != nil {
		t.Fatal(err)
	}
	return decodeModelObject(t, raw)
}

// handBuiltModelObject is a model object an extension wrote out by hand for a provider the host knows.
func handBuiltModelObject(t *testing.T, provider, id string, api ai.API, baseURL string) *ai.Model {
	t.Helper()
	compat := ""
	if api == ai.APIOpenAICompletions {
		compat = `,"compat":{"maxTokensField":"max_tokens"}`
	}
	return decodeModelObject(t, fmt.Appendf(nil, `{"id":%q,"name":"Hand built","api":%q,"provider":%q,"baseUrl":%q,"reasoning":false,"input":["text"],"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0},"contextWindow":54321,"maxTokens":321%s}`, id, api, provider, baseURL, compat))
}

type modelRequest struct {
	path          string
	authorization string
	apiKey        string
	body          map[string]any
}

// modelRequestServer records each request and answers 400, which ends the model request after the provider sent it.
func modelRequestServer(t *testing.T) (*httptest.Server, func() []modelRequest) {
	t.Helper()
	var mu sync.Mutex
	var seen []modelRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := modelRequest{path: r.URL.Path, authorization: r.Header.Get("Authorization"), apiKey: r.Header.Get("X-Api-Key")}
		_ = json.NewDecoder(r.Body).Decode(&request.body)
		mu.Lock()
		seen = append(seen, request)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"fixture request captured"}}`))
	}))
	t.Cleanup(server.Close)
	return server, func() []modelRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]modelRequest(nil), seen...)
	}
}

// requestShapeOf names what a request of api must look like for a model whose maxTokens is 321 (and, for openai-completions, whose compat names max_tokens).
func requestShapeOf(api ai.API) (pathSuffix, maxTokensMember string) {
	switch api {
	case ai.APIOpenAICompletions:
		return "/chat/completions", "max_tokens"
	case ai.APIOpenAIResponses:
		return "/responses", "max_output_tokens"
	default:
		return "/messages", "max_tokens"
	}
}

// A provider object's stream function receives the model object the Session holds: the edited registry model and the one built by hand for an id the
// provider does not list.
func TestProviderObjectStreamReceivesTheModelObjectOfTheSession(t *testing.T) {
	for _, object := range []string{"registry-model-edited", "hand-built"} {
		t.Run(object, func(t *testing.T) {
			services := newRegistrationServices(t)
			var received []*ai.Model
			stream := func(_ context.Context, model *ai.Model, _ ai.TranscriptContext, _ ai.StreamOptions) (*ai.AssistantMessageEventStream, error) {
				received = append(received, model)
				events := ai.NewAssistantMessageEventStream()
				events.End(&ai.AssistantMessage{StopReason: ai.StopReasonStop})
				return events, nil
			}
			listed := &ai.Model{ID: "m1", DisplayName: "M1", Input: []string{"text"}, ProviderMeta: ai.ProviderMetadata{ProviderID: "native", API: ai.APIOpenAICompletions, BaseURL: "https://registry.invalid/v1"}, Capabilities: ai.ModelCapabilities{ContextWindow: 128, MaxOutputTokens: 16}}
			if err := services.ModelRuntime().RegisterNativeProvider(&ai.ModelsProvider{ID: "native", Name: "native", GetModels: func() ([]*ai.Model, error) { return []*ai.Model{listed}, nil },
				Auth: ai.ProviderAuth{APIKey: &ai.APIKeyAuth{Resolve: func(context.Context, ai.APIKeyAuthInput) (*ai.AuthResult, error) {
					return &ai.AuthResult{Auth: ai.ModelAuth{APIKey: "test"}}, nil
				}}},
				Stream: stream, StreamSimple: stream,
			}); err != nil {
				t.Fatal(err)
			}
			runtime := services.ModelRuntime()
			if refreshed := runtime.Refresh(t.Context(), ai.ModelsRefreshOptions{AllowNetwork: new(false)}); refreshed.Aborted {
				t.Fatalf("refresh=%v", refreshed)
			}
			session, err := NewSession(services, SessionOptions{Model: runtime.GetModel("native", "m1"), NoSession: true, SkipBuiltinTools: true})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = session.Close() })
			wantID := "m1"
			var model *ai.Model
			if object == "hand-built" {
				wantID = "m2"
				model = handBuiltModelObject(t, "native", wantID, ai.APIOpenAIResponses, "https://object.invalid/v1")
			} else {
				model = editedModelObject(t, runtime.GetModel("native", "m1"), func(object map[string]any) {
					object["baseUrl"], object["contextWindow"], object["maxTokens"] = "https://object.invalid/v1", 54321, 321
				})
			}
			if switched, err := session.ExtensionSetModel(t.Context(), runtime.BindModelObject(model)); err != nil || !switched {
				t.Fatalf("setModel = %t, %v", switched, err)
			}
			if message := session.ModelRuntime().CompleteSimple(t.Context(), session.Model(), ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText("hello")}}}, ai.StreamOptions{}); message.StopReason != ai.StopReasonStop {
				t.Fatalf("request failed: %+v", message)
			}
			if len(received) != 1 {
				t.Fatalf("the provider's stream function ran %d times, want 1", len(received))
			}
			got := received[0]
			if got.ID != wantID || got.ProviderMeta.BaseURL != "https://object.invalid/v1" || got.Capabilities.ContextWindow != 54321 || got.Capabilities.MaxOutputTokens != 321 {
				t.Errorf("the stream function received %s base=%s window=%d max=%d, want the object %s base=https://object.invalid/v1 window=54321 max=321", got.ID, got.ProviderMeta.BaseURL, got.Capabilities.ContextWindow, got.Capabilities.MaxOutputTokens, wantID)
			}
		})
	}
}
