package coding

import (
	"encoding/json"
	"github.com/Pi-in-Go/PiG/ai"
	"os"
	"path/filepath"
	"testing"
)

// remoteCatalogRecords are models the remote catalog (models-store.json) carries: a dotted id the bundled catalog lacks, an id with a slash and a colon,
// and a window and prices that replace a bundled model's.
var remoteCatalogRecords = map[string][]string{
	"github-copilot": {
		`{"id":"zz-fixture-remote-1","name":"Remote Fixture","api":"openai-completions","provider":"github-copilot","baseUrl":"https://api.individual.githubcopilot.com","reasoning":true,"input":["text","image"],"cost":{"input":10,"output":50,"cacheRead":1,"cacheWrite":12.5},"contextWindow":1000000,"maxTokens":128000}`,
		`{"id":"claude-haiku-4.5","name":"Claude Haiku 4.5","api":"openai-completions","provider":"github-copilot","baseUrl":"https://api.individual.githubcopilot.com","reasoning":false,"input":["text"],"cost":{"input":3,"output":4,"cacheRead":0.3,"cacheWrite":0},"contextWindow":123456,"maxTokens":8000}`,
	},
	"openai": {
		`{"id":"acme/spark:beta","name":"Spark","api":"openai-responses","provider":"openai","baseUrl":"https://api.openai.com/v1","reasoning":false,"input":["text"],"cost":{"input":1,"output":2,"cacheRead":0.1,"cacheWrite":0},"contextWindow":400000,"maxTokens":64000}`,
	},
}

// remoteCatalogServices is Services over an agent directory whose models-store.json holds remoteCatalogRecords and whose models.json defines two custom models, one with a contextWindow and one without.
func remoteCatalogServices(t *testing.T) *AgentSessionServices {
	t.Helper()
	t.Setenv("PIG_HOME", t.TempDir())
	t.Setenv("PI_OFFLINE", "")
	t.Setenv("OPENAI_API_KEY", "")
	dir := t.TempDir()
	generatedAt := ai.GetBuiltinModelDataGeneratedAt()
	if generatedAt == nil {
		t.Fatal("the generated catalogs record no generation time")
	}
	store := ai.NewFileModelsStore(filepath.Join(dir, "models-store.json"))
	for provider, records := range remoteCatalogRecords {
		raw := make([]json.RawMessage, 0, len(records))
		for _, record := range records {
			raw = append(raw, json.RawMessage(record))
		}
		entry := ai.ModelsStoreEntry{Models: mustStoredModels(raw), CheckedAt: new(float64(1)), LastModified: new(*generatedAt + 1)}
		if err := store.Write(t.Context(), provider, entry); err != nil {
			t.Fatal(err)
		}
	}
	custom := map[string]any{"providers": map[string]any{"custom-proxy": map[string]any{
		"baseUrl": "http://127.0.0.1:9/v1", "api": "openai-completions", "apiKey": "key",
		"models": []map[string]any{{"id": "with-window", "contextWindow": 64000}, {"id": "no-window"}},
	}}}
	data, err := json.Marshal(custom)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "models.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: dir, AgentDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(services.Close)
	return services
}
