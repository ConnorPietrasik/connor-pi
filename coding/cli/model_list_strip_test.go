package cli

import (
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// strippedAPIAuthCases are strippable APIs, each the only API of its catalog provider, with the environment that
// authenticates the provider.
var strippedAPIAuthCases = []struct {
	api             ai.API
	provider, model string
	env             map[string]string
}{
	{ai.APIMistralConversations, "mistral", "codestral-latest", map[string]string{"MISTRAL_API_KEY": "x"}},
}

func setStripTestEnv(t *testing.T, env map[string]string) {
	t.Helper()
	filterAllProviderEnv(t)
	t.Setenv("HOME", t.TempDir())
	for name, value := range env {
		t.Setenv(name, value)
	}
}
