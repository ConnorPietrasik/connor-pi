package ai

import (
	"slices"
	"testing"
)

func TestEnvAPIKeyVarDerivation(t *testing.T) {
	for provider, want := range map[string]string{
		"openai":               "OPENAI_API_KEY",
		"radius":               "RADIUS_API_KEY",
		"my-local":             "MY_LOCAL_API_KEY",
		"zai-coding-cn":        "ZAI_CODING_CN_API_KEY",
		"qwen-token-plan-cn":   "QWEN_TOKEN_PLAN_CN_API_KEY",
		"huggingface":          "HUGGINGFACE_API_KEY",
		"my  local--server":    "MY_LOCAL_SERVER_API_KEY",
		"already_upper":        "ALREADY_UPPER_API_KEY",
	} {
		if got := apiKeyEnvVar(provider); got != want {
			t.Errorf("apiKeyEnvVar(%q) = %q, want %q", provider, got, want)
		}
	}
	if got := getAPIKeyEnvVars(""); got != nil {
		t.Errorf("getAPIKeyEnvVars(\"\") = %v, want nil", got)
	}
}

func TestEnvAPIKeysResolveDerivedVariable(t *testing.T) {
	for _, provider := range []string{"zai-coding-cn", "my-local", "openai"} {
		varName := apiKeyEnvVar(provider)
		if got := FindEnvKeys(provider, map[string]string{varName: "tok"}); !slices.Equal(got, []string{varName}) {
			t.Fatalf("FindEnvKeys(%q) = %v, want [%s]", provider, got, varName)
		}
		if got := GetEnvAPIKey(provider, map[string]string{varName: "tok"}); got != "tok" {
			t.Fatalf("GetEnvAPIKey(%q) = %q, want tok", provider, got)
		}
		if got := FindEnvKeys(provider, map[string]string{}); got != nil {
			t.Fatalf("FindEnvKeys(%q, empty) = %v, want nil", provider, got)
		}
		if got := GetEnvAPIKey(provider, map[string]string{}); got != "" {
			t.Fatalf("GetEnvAPIKey(%q, empty) = %q, want \"\"", provider, got)
		}
	}
}

func TestBuiltinProviderAuthIsGeneric(t *testing.T) {
	for _, provider := range []string{"openai", "my-local", "some-new-provider"} {
		auth, err := BuiltinProviderAuth(provider)
		if err != nil {
			t.Fatalf("BuiltinProviderAuth(%q): %v", provider, err)
		}
		if auth.APIKey == nil || auth.APIKey.Name != provider+" API key" {
			t.Fatalf("BuiltinProviderAuth(%q) APIKey = %+v", provider, auth.APIKey)
		}
		if auth.APIKey.Login == nil {
			t.Fatalf("BuiltinProviderAuth(%q) has no login", provider)
		}
	}
	if _, err := BuiltinProviderAuth(""); err == nil {
		t.Fatal("BuiltinProviderAuth(\"\") should fail")
	}
}

func BenchmarkGetEnvAPIKey(b *testing.B) {
	env := map[string]string{"META_API_KEY": "benchmark-key"}
	b.ReportAllocs()
	for b.Loop() {
		if GetEnvAPIKey("meta", env) != "benchmark-key" {
			b.Fatal("missing key")
		}
	}
}