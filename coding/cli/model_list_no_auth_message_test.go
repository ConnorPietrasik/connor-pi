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
		ai.AnthropicFederationRuleIDEnv, ai.AnthropicOrganizationIDEnv, ai.AnthropicIdentityTokenFileEnv,
		ai.AnthropicServiceAccountIDEnv, ai.AnthropicWorkspaceIDEnv,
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

	if !strings.Contains(out, "No models available. Use /login to log into a provider via OAuth or API key.") {
		t.Fatalf("printModelTable no-auth output = %q, want upstream login guidance", out)
	}
}
