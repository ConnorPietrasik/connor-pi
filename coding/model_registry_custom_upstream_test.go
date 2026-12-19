package coding

// pi: packages/coding-agent/src/core/provider-composer.ts

import (
	"encoding/json"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

func registryFromJSON(t *testing.T, raw string) *AgentSessionServices {
	t.Helper()
	var providers map[string]any
	if err := json.Unmarshal([]byte(raw), &providers); err != nil {
		t.Fatal(err)
	}
	return registryTestServices(t, "", providers)
}
func mustRegistryModel(t *testing.T, s *AgentSessionServices, provider, id string) *ai.Model {
	t.Helper()
	m := s.Registry().Find(provider, id)
	if m == nil {
		t.Fatalf("missing model %s/%s (error %s)", provider, id, s.Registry().GetError())
	}
	return m
}
func assertRegistryNoError(t *testing.T, s *AgentSessionServices) {
	t.Helper()
	if err := s.Registry().GetError(); err != "" {
		t.Fatal(err)
	}
}

// pi: model-registry.test.ts "custom models inherit and override prompt cache key mode independently of long retention" (Pi main 0f4d5e96, #9442).
func TestModelRegistryCustomModelsInheritAndOverridePromptCacheKeyModeIndependentlyOfLongRetention(t *testing.T) {
	s := registryFromJSON(t, `{"demo":{"baseUrl":"https://proxy.example.com/v1","apiKey":"DEMO_KEY","api":"openai-completions","compat":{"promptCacheKeyMode":"enabled","supportsLongCacheRetention":false},"models":[{"id":"inherited"},{"id":"disabled","compat":{"promptCacheKeyMode":"disabled"}}]}}`)
	assertRegistryNoError(t, s)
	for id, want := range map[string]ai.PromptCacheKeyMode{"inherited": ai.PromptCacheKeyEnabled, "disabled": ai.PromptCacheKeyDisabled} {
		compat := mustRegistryModel(t, s, "demo", id).ProviderMeta.Compat
		if compat == nil || compat.PromptCacheKeyMode != want || compat.SupportsLongCacheRetention == nil || *compat.SupportsLongCacheRetention {
			t.Fatalf("%s compat = %+v, want promptCacheKeyMode %q and supportsLongCacheRetention false", id, compat, want)
		}
	}
}
