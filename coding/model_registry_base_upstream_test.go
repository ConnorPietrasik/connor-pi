package coding

import (
	"encoding/json"
	icodingagent "github.com/Pi-in-Go/PiG/internal/codingagent"
	"os"
	"path/filepath"
	"testing"
)

func registryModelsForProvider(registry *ModelRegistry, id string) []icodingagent.ModelEntry {
	var models []icodingagent.ModelEntry
	for _, model := range registry.GetAllModelData() {
		if entry := icodingagent.NativeModelEntry(model); entry.ProviderID == id {
			models = append(models, entry)
		}
	}
	return models
}
func writeRegistryModels(t *testing.T, services *AgentSessionServices, providers map[string]any) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"providers": providers})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(services.AgentDir(), "models.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}
func registryProviderConfig(baseURL, api string, ids ...string) map[string]any {
	var models []any
	for _, id := range ids {
		models = append(models, map[string]any{"id": id, "name": id, "reasoning": false, "input": []string{"text"}, "cost": map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0}, "contextWindow": 100000, "maxTokens": 8000})
	}
	return map[string]any{"baseUrl": baseURL, "apiKey": "test-key", "api": api, "models": models}
}
