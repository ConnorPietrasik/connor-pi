package codingagent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// modelsJSONTestRegistry builds a registry over a temp agent directory with
// the given models.json and auth.json credentials and an in-memory models store.
func modelsJSONTestRegistry(t *testing.T, modelsJSON string, credentials map[string]ai.Credential) (*ModelRegistry, *ai.AuthStorage, *ai.InMemoryModelsStore) {
	t.Helper()
	agentDir := t.TempDir()
	if modelsJSON != "" {
		if err := os.WriteFile(filepath.Join(agentDir, "models.json"), []byte(modelsJSON), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	auth, err := ai.NewAuthStorage(filepath.Join(agentDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	for providerID, credential := range credentials {
		if err := auth.Set(providerID, credential); err != nil {
			t.Fatal(err)
		}
	}
	registry := NewModelRegistry(agentDir)
	registry.SetAuthStorage(auth)
	store := ai.NewInMemoryModelsStore()
	registry.SetModelsStore(store)
	return registry, auth, store
}
