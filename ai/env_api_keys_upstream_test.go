package ai

import (
	"reflect"
	"testing"
)

func TestEnvAPIKeysUpstream(t *testing.T) {
	for _, tc := range []struct {
		name, provider string
		env            map[string]string
		keys           []string
		apiKey         string
	}{
		// .upstream/v0.87.1/packages/ai/test/env-api-keys.test.ts:75
		{name: "resolves ZAI China Coding Plan credentials from ZAI_CODING_CN_API_KEY", provider: "zai-coding-cn", env: map[string]string{"ZAI_CODING_CN_API_KEY": "zai-coding-cn-token"}, keys: []string{"ZAI_CODING_CN_API_KEY"}, apiKey: "zai-coding-cn-token"},
		// The derived-variable rule: anthropic takes ANTHROPIC_API_KEY only.
		{name: "resolves anthropic from ANTHROPIC_API_KEY", provider: "anthropic", env: map[string]string{"ANTHROPIC_API_KEY": "api-key"}, keys: []string{"ANTHROPIC_API_KEY"}, apiKey: "api-key"},
		{name: "ignores ANTHROPIC_AUTH_TOKEN and ANTHROPIC_OAUTH_TOKEN", provider: "anthropic", env: map[string]string{"ANTHROPIC_AUTH_TOKEN": "auth-token", "ANTHROPIC_OAUTH_TOKEN": "oauth-token"}, keys: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, key := range []string{"ZAI_CODING_CN_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_OAUTH_TOKEN", "ANTHROPIC_API_KEY"} {
				t.Setenv(key, tc.env[key])
			}
			if got := FindEnvKeys(tc.provider, nil); !reflect.DeepEqual(got, tc.keys) {
				t.Errorf("FindEnvKeys = %#v, want %#v", got, tc.keys)
			}
			if got := GetEnvAPIKey(tc.provider, nil); got != tc.apiKey {
				t.Errorf("GetEnvAPIKey = %q, want %q", got, tc.apiKey)
			}
		})
	}
}
