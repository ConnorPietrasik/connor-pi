package coding

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// loginTestRuntime builds a ModelRuntime on an in-memory credential store and an optional models.json inside a temp agent dir. It never reads ~/.pig or a real auth.json.
func loginTestRuntime(t *testing.T, modelsJSON string) (*ModelRuntime, ai.CredentialStore) {
	t.Helper()
	// The ambient environment must not configure the providers under test.
	clearProviderEnvKeys(t)
	credentials := ai.NewInMemoryCredentialStore()
	modelsPath := new((*string)(nil))
	if modelsJSON != "" {
		path := filepath.Join(t.TempDir(), "models.json")
		if err := os.WriteFile(path, []byte(modelsJSON), 0o600); err != nil {
			t.Fatal(err)
		}
		modelsPath = new(&path)
	}
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("ANTHROPIC_OAUTH_TOKEN", "")
	t.Setenv("LOGIN_TEST_API_KEY", "")
	t.Setenv("PIG_CODING_AGENT_DIR", t.TempDir())
	runtime, err := CreateModelRuntime(t.Context(), CreateModelRuntimeOptions{Credentials: credentials, ModelsPath: modelsPath})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.Close)
	return runtime, credentials
}