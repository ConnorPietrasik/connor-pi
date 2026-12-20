package codingagent

import (
	"encoding/json"
	"github.com/Pi-in-Go/PiG/ai"
	"os"
	"path/filepath"
	"testing"
)

// writeAuthJSON writes a minimal auth.json fixture under dir.
func writeAuthJSON(t *testing.T, dir string, contents map[string]any) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(contents)
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// clearAllAuthEnv unsets the env vars AuthenticatedProviders inspects so
// the test environment doesn't leak the developer's keys into the
// "no auth" assertion.
func clearAllAuthEnv(t *testing.T) {
	t.Helper()
	for _, v := range []string{
		"OPENAI_API_KEY", "OPENROUTER_API_KEY", "GROQ_API_KEY", "OLLAMA_HOST",
		"ANTHROPIC_API_KEY", "ANTHROPIC_OAUTH_TOKEN", "ANTHROPIC_AUTH_TOKEN",
		"GEMINI_API_KEY", "GOOGLE_API_KEY", "MISTRAL_API_KEY",
		"DEEPSEEK_API_KEY", "CEREBRAS_API_KEY", "XAI_API_KEY", "AI_GATEWAY_API_KEY",
		"ZAI_API_KEY", "MINIMAX_API_KEY", "MINIMAX_CN_API_KEY", "MOONSHOTAI_API_KEY", "MOONSHOTAI_CN_API_KEY",
		"HF_TOKEN", "FIREWORKS_API_KEY", "OPENCODE_API_KEY", "KIMI_API_KEY",
		"COPILOT_GITHUB_TOKEN", "GH_TOKEN", "GITHUB_TOKEN",
		"ANTHROPIC_FEDERATION_RULE_ID", "ANTHROPIC_ORGANIZATION_ID", "ANTHROPIC_IDENTITY_TOKEN_FILE",
		"ANTHROPIC_SERVICE_ACCOUNT_ID", "ANTHROPIC_WORKSPACE_ID",
	} {
		t.Setenv(v, "")
	}
}

func TestAuthenticatedProviders_NoAuth_EmptySet(t *testing.T) {
	clearAllAuthEnv(t)
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	got := AuthenticatedProviders(dir)
	if len(got) != 0 {
		t.Fatalf("expected empty set with no creds, got %v", got)
	}
}

func TestAuthenticatedProviders_AdditionalEnvProviders_AreDetected(t *testing.T) {
	clearAllAuthEnv(t)
	t.Setenv("DEEPSEEK_API_KEY", "sk-deepseek")
	t.Setenv("MOONSHOTAI_API_KEY", "sk-moonshot")
	t.Setenv("MOONSHOTAI_CN_API_KEY", "sk-moonshot")
	dir := t.TempDir()
	registry := NewModelRegistry(dir)

	cases := []struct {
		provider string
		want     string
	}{
		{provider: "deepseek", want: "sk-deepseek"},
		{provider: "moonshotai", want: "sk-moonshot"},
		{provider: "moonshotai-cn", want: "sk-moonshot"},
	}
	for _, tc := range cases {
		if got := resolveAPIKeyFromEnv(tc.provider); got != tc.want {
			t.Fatalf("resolveAPIKeyFromEnv(%q) = %q, want %q", tc.provider, got, tc.want)
		}
		if !registry.HasAnyKey(tc.provider) {
			t.Fatalf("expected HasAnyKey(%q)=true", tc.provider)
		}
	}
}

// ReachableProviders must cover the whole built-in catalog: buildProviderForEntry
// switches on each provider's API kind, so every composed catalog provider is
// wireable.
func TestReachableProviders_IncludesEveryCatalogProvider(t *testing.T) {
	got := ReachableProviders()
	for _, provider := range ai.ListRuntimeProviders() {
		if !got[provider] {
			t.Errorf("ReachableProviders missing catalog provider %q", provider)
		}
	}
}
