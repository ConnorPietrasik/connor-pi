package coding

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// A model the registry does not list is no model (Pi: modelRuntime.getModel and getAvailableSnapshot return nothing for it): BuildModel answers Pi's 'Model not found' for it,
// for every provider shape, instead of an object with no api, endpoint or limits that a request would send to a host the user never configured.
type unlistedShape struct{ name, provider, listedID, storeOnlyID, storeRow, auth, models string }

// The store-only id of the oauth shape is a fixture id (zz-fixture-...) that models.dev can never list, so a catalog refresh cannot make the model a built-in one.
// The expectation is Pi's: modelRuntime.getModel returns the store row's model and nothing for an unlisted id.
func unlistedShapes() []unlistedShape {
	return []unlistedShape{
		{"oauth-provider", "github-copilot", "gpt-6.1-sol", "zz-fixture-remote-1",
			`{"api":"openai-responses","baseUrl":"https://api.individual.githubcopilot.com","contextWindow":1000000,"cost":{"input":8,"output":40,"cacheRead":0.2,"cacheWrite":10},"id":"zz-fixture-remote-1","input":["text","image"],"maxTokens":128000,"name":"Remote Fixture","provider":"github-copilot","reasoning":true,"thinkingLevelMap":{"off":null,"xhigh":"xhigh","max":"max"},"type":"chat"}`,
			`{"github-copilot":{"type":"oauth","refresh":"refresh-fake","access":"tid=0;exp=9999999999;proxy-ep=proxy.individual.githubcopilot.com;sku=seed","expires":9999999999000}}`, ""},
		{"api-key-provider", "groq", "openai/gpt-oss-120b", "zz-store-only-1",
			`{"api":"openai-completions","baseUrl":"https://pi.dev/openai/v1","contextWindow":400000,"cost":{"input":1,"output":2,"cacheRead":0,"cacheWrite":0},"id":"zz-store-only-1","input":["text"],"maxTokens":64000,"name":"ZZ Store Only 1","provider":"groq","reasoning":true,"thinkingLevelMap":{"off":null},"type":"chat"}`,
			`{"groq":{"type":"api_key","key":"gsk_FAKE123456"}}`, ""},
		{"custom-base-url-provider", "acme", "known", "",
			"", `{"acme":{"type":"api_key","key":"acme-FAKE"}}`,
			`{"providers":{"acme":{"baseUrl":"https://acme.example/v1","api":"openai-completions","apiKey":"acme-FAKE","models":[{"id":"known"}]}}}`},
	}
}

// unlistedServices makes services over a scratch agent directory holding the shape's credential, its models.json and, when storeRow is not empty, a models-store.json that carries the row.
func unlistedServices(t *testing.T, sh unlistedShape, storeRow string) *AgentSessionServices {
	t.Helper()
	dir := t.TempDir()
	for key, value := range map[string]string{"HOME": dir, "PIG_HOME": dir, "PI_HOME": dir, "PIG_CODING_AGENT_DIR": dir, "PI_CODING_AGENT_DIR": dir, "PI_OFFLINE": "", "PIG_OFFLINE": ""} {
		t.Setenv(key, value)
	}
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte(sh.auth), 0o600); err != nil {
		t.Fatal(err)
	}
	if sh.models != "" {
		if err := os.WriteFile(filepath.Join(dir, "models.json"), []byte(sh.models), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if storeRow != "" {
		generatedAt := ai.GetBuiltinModelDataGeneratedAt()
		entry := ai.ModelsStoreEntry{Models: mustStoredModels([]json.RawMessage{json.RawMessage(storeRow)}), CheckedAt: new(1.0), LastModified: new(*generatedAt + 1)}
		if err := ai.NewFileModelsStore(filepath.Join(dir, "models-store.json")).Write(t.Context(), sh.provider, entry); err != nil {
			t.Fatal(err)
		}
	}
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: dir, AgentDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(services.Close)
	return services
}
