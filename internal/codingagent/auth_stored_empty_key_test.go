package codingagent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// A stored OAuth credential for a provider without OAuth hides a models.json apiKey (models.ts:656-658).
func TestEnvAndModelsJSONAuthFollowPisCheckProviderAuth(t *testing.T) {
	agentDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(agentDir, "auth.json"), []byte(`{"myp":{"type":"oauth","access":"x","refresh":"y","expires":9999999999999}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "models.json"), []byte(`{"providers":{"myp":{"baseUrl":"http://127.0.0.1:9/v1","api":"openai-completions","apiKey":"sk","models":[{"id":"m1"}]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	registry := NewModelRegistry(agentDir)
	storage, err := ai.NewAuthStorage(filepath.Join(agentDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	registry.SetAuthStorage(storage)
	if registry.HasConfiguredAuth("myp") {
		t.Error("a stored OAuth credential for a models.json provider without OAuth counts as configured")
	}
	for _, entry := range registry.GetAvailable() {
		if entry.ProviderID == "myp" {
			t.Errorf("GetAvailable lists %s/%s", entry.ProviderID, entry.ModelID)
		}
	}
}

func fmtEnv(env map[string]string) string {
	out := ""
	for name, value := range env {
		out += " " + name + "=" + value
	}
	return out
}
