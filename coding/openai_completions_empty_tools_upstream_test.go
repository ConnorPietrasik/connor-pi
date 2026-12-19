package coding

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

type completionsRuntimeCapture struct {
	Payload map[string]json.RawMessage
	Headers http.Header
	Path    string
}

func captureCompletionsRuntime(t *testing.T, providerID, modelID string, request ai.Context, options ai.StreamOptions, window, capTokens int) completionsRuntimeCapture {
	t.Helper()
	override := map[string]any{}
	if window != 0 {
		override["contextWindow"] = window
	}
	if capTokens != 0 {
		override["maxTokens"] = capTokens
	}
	return captureCompletionsRuntimeWithOverride(t, providerID, modelID, request, options, override)
}

// captureCompletionsRuntimeWithOverride runs one request through the model runtime with the model's models.json modelOverrides entry and returns what the server received.
func captureCompletionsRuntimeWithOverride(t *testing.T, providerID, modelID string, request ai.Context, options ai.StreamOptions, override map[string]any) completionsRuntimeCapture {
	t.Helper()
	received := make(chan completionsRuntimeCapture, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			http.Error(w, err.Error(), 400)
			return
		}
		received <- completionsRuntimeCapture{payload, r.Header.Clone(), r.URL.Path}
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.HasSuffix(r.URL.Path, "/responses") {
			_, _ = fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n")
		} else {
			_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":1,\"prompt_tokens_details\":{\"cached_tokens\":0},\"completion_tokens_details\":{\"reasoning_tokens\":0}}}\n\n")
		}
	}))
	t.Cleanup(server.Close)
	model, ok := ai.LookupModelExact(providerID + "/" + modelID)
	if !ok {
		t.Fatalf("missing catalog model %s/%s", providerID, modelID)
	}
	base, err := url.Parse(model.BaseURL)
	if err != nil {
		t.Fatal(err)
	}
	providerConfig := map[string]any{"baseUrl": server.URL + base.Path, "modelOverrides": map[string]any{modelID: override}}
	if providerID == "openai" {
		providerConfig["models"] = []any{map[string]any{"id": modelID, "name": model.DisplayName, "api": "openai-completions", "reasoning": model.Reasoning, "input": model.Capabilities, "contextWindow": model.ContextWindow, "maxTokens": model.MaxOutputTokens}}
	}
	config := map[string]any{"providers": map[string]any{providerID: providerConfig}}
	data, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	agentDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(agentDir, "models.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: t.TempDir(), AgentDir: agentDir})
	if err != nil {
		t.Fatal(err)
	}
	runtimeModel, err := BuildModel(providerID+"/"+modelID, services)
	if err != nil {
		t.Fatal(err)
	}
	result := services.ModelRuntime().StreamSimple(t.Context(), runtimeModel, request, options).Result()
	if result.StopReason != ai.StopReasonStop {
		t.Fatalf("result=%#v", result)
	}
	return <-received
}

func BenchmarkModelRuntimeSimpleReplyBudget(b *testing.B) {
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: b.TempDir(), AgentDir: b.TempDir()})
	if err != nil {
		b.Fatal(err)
	}
	provider := &runtimeTestProvider{id: "benchmark", stream: func(_ context.Context, _ ai.TranscriptContext, options ai.StreamOptions) (*ai.AssistantMessageEventStream, error) {
		if options.MaxTokens != 3618 {
			return nil, fmt.Errorf("max tokens %d, want 3618", options.MaxTokens)
		}
		stream, _ := runtimeTestTextStream("benchmark", "model", "ok")
		return stream, nil
	}}
	// Measure the stock-leaf branch through its production attribution wrapper; a bare caller-owned callback must not lower options.
	stock := newRequestOptionsProvider(provider, "benchmark", nil)
	model := &ai.Model{ID: "model", Provider: stock, Capabilities: ai.ModelCapabilities{ContextWindow: 10000, MaxOutputTokens: 8000}}
	request := ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText(strings.Repeat("x", 8000))}}}
	b.ReportAllocs()
	for b.Loop() {
		if result := services.ModelRuntime().StreamSimple(b.Context(), model, request, ai.StreamOptions{}).Result(); result.StopReason != ai.StopReasonStop {
			b.Fatal(result)
		}
	}
}
