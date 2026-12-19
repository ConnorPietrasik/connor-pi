package evals

// Ports packages/evals/test/configured-runtime.test.ts.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
)

var acmeModel = ModelFields{
	ID:            OpenAIModelID,
	Name:          "Acme Chat",
	Provider:      OpenAIProviderID,
	Reasoning:     false,
	Input:         []string{"text"},
	Cost:          ModelCostFields{},
	ContextWindow: 32768,
	MaxTokens:     4096,
}

// isolateAgentDir points the default agent directory, which a runtime without explicit paths reads, at an empty
// temporary directory.
func isolateAgentDir(t *testing.T) {
	t.Helper()
	t.Setenv(agentDirEnvironment(), t.TempDir())
}

func agentDirWith(t *testing.T, modelsJSON any) string {
	t.Helper()
	directory := t.TempDir()
	encoded, err := json.Marshal(modelsJSON)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "models.json"), append(encoded, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return directory
}

func loadRuntime(t *testing.T, agentDir string) *coding.ModelRuntime {
	t.Helper()
	runtime, err := LoadConfiguredModelRuntime(t.Context(), agentDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.Close)
	return runtime
}

func acmeModelsJSON(server *AcmeServer) map[string]any {
	return map[string]any{"providers": map[string]any{OpenAIProviderID: map[string]any{
		"baseUrl": server.BaseURL(),
		"api":     "openai-completions",
		"apiKey":  "$ACME_API_KEY",
		"models": []any{map[string]any{
			"id": acmeModel.ID, "name": acmeModel.Name, "reasoning": acmeModel.Reasoning, "input": acmeModel.Input,
			"cost":          map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0},
			"contextWindow": acmeModel.ContextWindow, "maxTokens": acmeModel.MaxTokens,
		}},
	}}}
}

func probe(server *AcmeServer, content, apiKey string) ProviderScenario {
	return ProviderScenario{
		ProviderID: OpenAIProviderID,
		ModelID:    OpenAIModelID,
		CreateContext: func() ai.Context {
			return ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText(content)}}}
		},
		Options:              ai.StreamOptions{Env: ai.ProviderEnv{"ACME_API_KEY": apiKey}, MaxTokens: 32},
		ValidRequestReceived: server.ValidRequestReceived,
	}
}

func probeOutput(valid bool, text, stopReason string, inputTokens, outputTokens int) ProviderRuntimeOutput {
	return ProviderRuntimeOutput{Result: ProviderRuntimeResult{ProviderProbe: &ProviderProbe{
		ValidRequestReceived: valid,
		Model:                acmeModel,
		Response:             ProviderProbeResponse{Text: text, StopReason: stopReason, InputTokens: inputTokens, OutputTokens: outputTokens},
	}}}
}

func requireOutput[T any](t *testing.T, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		t.Fatalf("output:\n got %s\nwant %s", gotJSON, wantJSON)
	}
}
