package ai

import (
	"encoding/json"
	"context"
	"slices"
	"strings"
	"testing"
)

func testAuthContext(env map[string]string, files ...string) AuthContext {
	return AuthContext{
		Env: func(name string) (string, bool) {
			value := env[name]
			return value, strings.TrimSpace(value) != ""
		},
		FileExists: func(path string) bool {
			return slices.Contains(files, path)
		},
	}
}

func TestResolveProviderAuthStoredCredentialOwnsProvider(t *testing.T) {
	ctx := context.Background()
	env := testAuthContext(map[string]string{"OPENAI_API_KEY": "env-key"})
	auth := ProviderAuth{APIKey: EnvAPIKeyAuth("OpenAI API key", "OPENAI_API_KEY")}

	// A stored entry of another type resolves nothing; the
	// environment key is not a silent fallback.
	stored := NewInMemoryAuthStorage(map[string]Credential{"openai": {Type: CredentialType("oauth"), Extra: map[string]json.RawMessage{"access": json.RawMessage(`"a"`), "refresh": json.RawMessage(`"r"`), "expires": json.RawMessage("1")}}})
	result, err := ResolveProviderAuth(ctx, "openai", auth, stored, env, AuthResolutionOverrides{})
	if err != nil || result != nil {
		t.Fatalf("stored oauth entry = %+v, %v; want nil", result, err)
	}

	empty := NewInMemoryAuthStorage(nil)
	result, err = ResolveProviderAuth(ctx, "openai", auth, empty, env, AuthResolutionOverrides{})
	if err != nil || result.Auth.APIKey != "env-key" || result.Source != "OPENAI_API_KEY" {
		t.Fatalf("ambient = %+v, %v", result, err)
	}

	override := "override-key"
	result, err = ResolveProviderAuth(ctx, "openai", auth, stored, env, AuthResolutionOverrides{APIKey: &override})
	if err != nil || result.Auth.APIKey != "override-key" || result.Source != "stored credential" {
		t.Fatalf("override = %+v, %v", result, err)
	}

	withKey := NewInMemoryAuthStorage(map[string]Credential{"openai": {Type: CredentialAPIKey, Key: "stored-key"}})
	result, err = ResolveProviderAuth(ctx, "openai", auth, withKey, env, AuthResolutionOverrides{})
	if err != nil || result.Auth.APIKey != "stored-key" || result.Source != "stored credential" {
		t.Fatalf("stored = %+v, %v", result, err)
	}
}

func TestBuiltinAPIKeyAuthResolution(t *testing.T) {
	ctx := context.Background()
	resolve := func(providerID string, credential *Credential, env map[string]string, files ...string) *AuthResult {
		t.Helper()
		auth, err := BuiltinProviderAuth(providerID)
		if err != nil {
			t.Fatal(err)
		}
		result, err := auth.APIKey.Resolve(ctx, APIKeyAuthInput{Ctx: testAuthContext(env, files...), Credential: credential})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	qwen := resolve("qwen-token-plan", nil, map[string]string{"QWEN_TOKEN_PLAN_API_KEY": "key"})
	if qwen.Auth.APIKey != "key" || qwen.Source != "QWEN_TOKEN_PLAN_API_KEY" {
		t.Fatalf("qwen key = %+v", qwen)
	}
	qwen = resolve("qwen-token-plan", nil, map[string]string{"QWEN_TOKEN_PLAN_API_KEY": "key"})
	if qwen.Auth.APIKey != "key" || qwen.Source != "QWEN_TOKEN_PLAN_API_KEY" {
		t.Fatalf("qwen blank team key = %+v", qwen)
	}
	if blank := resolve("openai", nil, map[string]string{"OPENAI_API_KEY": "   "}); blank != nil {
		t.Fatalf("blank env = %+v; want unconfigured", blank)
	}

}

func TestMergeProviderHeadersReplacesCaseInsensitively(t *testing.T) {
	merged := MergeProviderHeaders(ProviderHeaders{"authorization": new("a"), "X-Keep": new("k")}, ProviderHeaders{"Authorization": new("b")})
	if len(merged) != 2 || *merged["Authorization"] != "b" || *merged["X-Keep"] != "k" {
		t.Fatalf("merged = %v", merged)
	}
	if MergeProviderHeaders(nil, nil) != nil {
		t.Fatal("merging nothing should stay nil")
	}
}

