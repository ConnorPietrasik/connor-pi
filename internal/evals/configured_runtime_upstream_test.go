package evals

// Ports packages/evals/test/configured-runtime.test.ts.

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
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

func requireOutput[T any](t *testing.T, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		t.Fatalf("output:\n got %s\nwant %s", gotJSON, wantJSON)
	}
}
