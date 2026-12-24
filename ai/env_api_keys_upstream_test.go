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
		// The derived-variable rule: example takes EXAMPLE_API_KEY only.
		{name: "resolves example from EXAMPLE_API_KEY", provider: "example", env: map[string]string{"EXAMPLE_API_KEY": "api-key"}, keys: []string{"EXAMPLE_API_KEY"}, apiKey: "api-key"},
		{name: "ignores EXAMPLE_AUTH_TOKEN and EXAMPLE_OAUTH_TOKEN", provider: "example", env: map[string]string{"EXAMPLE_AUTH_TOKEN": "auth-token", "EXAMPLE_OAUTH_TOKEN": "oauth-token"}, keys: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, key := range []string{"ZAI_CODING_CN_API_KEY", "EXAMPLE_AUTH_TOKEN", "EXAMPLE_OAUTH_TOKEN", "EXAMPLE_API_KEY"} {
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
