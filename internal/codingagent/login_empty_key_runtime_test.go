package codingagent

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// The shared Model Runtime auth preflight reads the credential store the same way the provider's resolver does: a stored empty
// key is no key, so the preflight falls back to the provider's environment variable and reports the provider ready.
func TestLoginEmptyKeyRuntimeAuthPreflight(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OPENAI_API_KEY", "ambient-fixture-key")
	store, err := ai.NewAuthStorage(filepath.Join(dir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	var credential ai.Credential
	if err := json.Unmarshal([]byte(`{"type":"api_key","key":""}`), &credential); err != nil {
		t.Fatal(err)
	}
	if err := store.Set("openai", credential); err != nil {
		t.Fatal(err)
	}
	registry := NewModelRegistry(dir)
	registry.SetAuthStorage(store)
	check, err := registry.CheckRegistryAuth(t.Context(), "openai")
	if err != nil {
		t.Fatal(err)
	}
	if check == nil {
		t.Fatal("auth check = nil, want the provider ready through its environment key")
	}
}
