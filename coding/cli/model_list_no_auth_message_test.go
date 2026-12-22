package cli

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// clearAuthEnvForNoAuthTest clears every provider credential env var that
// AuthenticatedProviders inspects, so a developer's shell keys cannot make the
// no-auth assertion non-deterministic. Kept local to this file so the
// no-auth-message change stays independent of the catalog-filter change.
func clearAuthEnvForNoAuthTest(t *testing.T) {
	t.Helper()
	for _, provider := range ai.ListRuntimeProviders() {
		for _, key := range ai.FindEnvKeys(provider, nil) {
			t.Setenv(key, "")
		}
	}
	for _, key := range []string{
		"OLLAMA_HOST",
		"ANTHROPIC_FEDERATION_RULE_ID", "ANTHROPIC_ORGANIZATION_ID", "ANTHROPIC_IDENTITY_TOKEN_FILE",
		"ANTHROPIC_SERVICE_ACCOUNT_ID", "ANTHROPIC_WORKSPACE_ID",
	} {
		t.Setenv(key, "")
	}
}

// TestPrintModelList_NoAuth_PrintsLoginGuidance guards the --list-models
// no-auth message. Upstream list-models.ts prints
// formatNoModelsAvailableMessage() from auth-guidance.ts; pig must print the
// same guidance rather than an ad-hoc string.
func TestPrintModelList_NoAuth_PrintsLoginGuidance(t *testing.T) {
	clearAuthEnvForNoAuthTest(t)
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	reg := codingagent.NewModelRegistry(dir)

	out := captureStdout(func() { printModelTable(reg, "") })

	if !strings.Contains(out, "No models available. Set an API key for the provider in models.json, an environment variable, or auth.json.") {
		t.Fatalf("printModelTable no-auth output = %q, want API-key guidance", out)
	}
}
