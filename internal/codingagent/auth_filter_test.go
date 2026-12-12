package codingagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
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
		"ZAI_API_KEY", "MINIMAX_API_KEY", "MINIMAX_CN_API_KEY", "MOONSHOT_API_KEY",
		"HF_TOKEN", "FIREWORKS_API_KEY", "OPENCODE_API_KEY", "KIMI_API_KEY",
		"COPILOT_GITHUB_TOKEN", "GH_TOKEN", "GITHUB_TOKEN",
		ai.AnthropicFederationRuleIDEnv, ai.AnthropicOrganizationIDEnv, ai.AnthropicIdentityTokenFileEnv,
		ai.AnthropicServiceAccountIDEnv, ai.AnthropicWorkspaceIDEnv,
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

func TestAuthenticatedProviders_CopilotOAuth_IncludesCopilot(t *testing.T) {
	clearAllAuthEnv(t)
	dir := t.TempDir()
	// Future-dated OAuth credential.
	writeAuthJSON(t, dir, map[string]any{
		"github-copilot": map[string]any{
			"type":    "oauth",
			"refresh": "rtok",
			"access":  "atok",
			"expires": time.Now().Add(24 * time.Hour).UnixMilli(),
		},
	})
	got := AuthenticatedProviders(dir)
	if !got["github-copilot"] {
		t.Errorf("expected github-copilot ∈ AuthenticatedProviders, got %v", got)
	}
}

// Pi's checkProviderAuth counts any stored OAuth credential of a provider with an OAuth method (models.ts:656-658); the
// refresh token matters only when the request refreshes it. Pi 1.1.0 --list-models lists github-copilot for this auth.json.
func TestAuthenticatedProviders_CopilotNoRefreshToken_IncludedLikePi(t *testing.T) {
	clearAllAuthEnv(t)
	dir := t.TempDir()
	// OAuth credential with no refresh token (e.g. half-completed login).
	writeAuthJSON(t, dir, map[string]any{
		"github-copilot": map[string]any{
			"type":    "oauth",
			"access":  "atok",
			"expires": time.Now().Add(24 * time.Hour).UnixMilli(),
		},
	})
	got := AuthenticatedProviders(dir)
	if !got["github-copilot"] {
		t.Errorf("expected copilot OAuth without refresh token included, got %v", got)
	}
}

func TestAuthenticatedProviders_OpenAIEnvVar_Includes(t *testing.T) {
	clearAllAuthEnv(t)
	t.Setenv("OPENAI_API_KEY", "sk-test")
	dir := t.TempDir()
	got := AuthenticatedProviders(dir)
	if !got["openai"] {
		t.Errorf("expected openai ∈ AuthenticatedProviders via env, got %v", got)
	}
	if got["openai-codex"] {
		t.Errorf("openai-codex must stay OAuth-only in list-models auth detection, got %v", got)
	}
}

func TestAuthenticatedProviders_AnthropicEnvVar_Includes(t *testing.T) {
	clearAllAuthEnv(t)
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant")
	dir := t.TempDir()
	got := AuthenticatedProviders(dir)
	if !got["anthropic"] {
		t.Errorf("expected anthropic ∈ AuthenticatedProviders via env, got %v", got)
	}
}

func TestAuthenticatedProviders_GoogleEnvVar_Includes(t *testing.T) {
	clearAllAuthEnv(t)
	t.Setenv("GEMINI_API_KEY", "sk-google")
	dir := t.TempDir()
	got := AuthenticatedProviders(dir)
	if !got["google"] {
		t.Errorf("expected google ∈ AuthenticatedProviders via env, got %v", got)
	}
}

func TestAuthenticatedProviders_GoogleAPIKeyOnly_Excluded(t *testing.T) {
	// Upstream envMap maps google → GEMINI_API_KEY only.
	// GOOGLE_API_KEY must NOT authenticate the google provider.
	clearAllAuthEnv(t)
	t.Setenv("GOOGLE_API_KEY", "sk-google-old")
	dir := t.TempDir()
	got := AuthenticatedProviders(dir)
	if got["google"] {
		t.Errorf("GOOGLE_API_KEY must not authenticate google provider (upstream uses GEMINI_API_KEY only), got %v", got)
	}
}

func TestAuthenticatedProviders_MistralEnvVar_Includes(t *testing.T) {
	clearAllAuthEnv(t)
	t.Setenv("MISTRAL_API_KEY", "sk-mistral")
	dir := t.TempDir()
	got := AuthenticatedProviders(dir)
	if !got["mistral"] {
		t.Errorf("expected mistral ∈ AuthenticatedProviders via env, got %v", got)
	}
}

func TestAuthenticatedProviders_AdditionalEnvProviders_AreDetected(t *testing.T) {
	clearAllAuthEnv(t)
	t.Setenv("DEEPSEEK_API_KEY", "sk-deepseek")
	t.Setenv("MOONSHOT_API_KEY", "sk-moonshot")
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

// Every catalog provider whose env key is set must be reported authenticated,
// not only the historically hand-listed providers. Upstream derives the
// available set from checkAuth() over the whole provider catalog
// (model-runtime.ts:runAvailabilityRefresh), so an env-key provider such as
// opencode-go appears in --list-models and the picker.
func TestAuthenticatedProviders_CatalogEnvProviders_AreDetected(t *testing.T) {
	clearAllAuthEnv(t)
	t.Setenv("HOME", t.TempDir())
	for envVar, value := range map[string]string{
		"OPENCODE_API_KEY": "sk",
		"DEEPSEEK_API_KEY": "sk",
		"XAI_API_KEY":      "sk",
		"CEREBRAS_API_KEY": "sk",
		"TOGETHER_API_KEY": "sk",
		"NVIDIA_API_KEY":   "sk",
		"BASETEN_API_KEY":  "sk",
	} {
		t.Setenv(envVar, value)
	}
	dir := t.TempDir()
	got := AuthenticatedProviders(dir)
	for _, provider := range []string{
		"opencode", "opencode-go", "deepseek", "xai", "cerebras", "together", "nvidia", "baseten",
	} {
		if !got[provider] {
			t.Errorf("expected %s in AuthenticatedProviders via its env key, got %v", provider, got)
		}
	}
}

func TestAuthenticatedProviders_OpenAICodexOAuth_IncludesProvider(t *testing.T) {
	clearAllAuthEnv(t)
	dir := t.TempDir()
	writeAuthJSON(t, dir, map[string]any{
		"openai-codex": map[string]any{
			"type":    "oauth",
			"refresh": "rtok",
			"access":  "atok",
			"expires": time.Now().Add(24 * time.Hour).UnixMilli(),
		},
	})
	got := AuthenticatedProviders(dir)
	if !got["openai-codex"] {
		t.Errorf("expected openai-codex ∈ AuthenticatedProviders, got %v", got)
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
