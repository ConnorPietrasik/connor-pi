package cli

import (
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// filterAllProviderEnv clears every provider credential env var that
// AuthenticatedProviders inspects, so a developer's shell keys cannot make
// list-model assertions non-deterministic.
func filterAllProviderEnv(t *testing.T) {
	t.Helper()
	for _, provider := range ai.ListRuntimeProviders() {
		for _, key := range ai.FindEnvKeys(provider, nil) {
			t.Setenv(key, "")
		}
	}
	for _, key := range []string{
		"OLLAMA_HOST",
		"EXAMPLE_FEDERATION_RULE_ID", "EXAMPLE_ORGANIZATION_ID", "EXAMPLE_IDENTITY_TOKEN_FILE",
		"EXAMPLE_SERVICE_ACCOUNT_ID", "EXAMPLE_WORKSPACE_ID",
	} {
		t.Setenv(key, "")
	}
}
