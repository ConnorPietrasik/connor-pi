package codingagent

import (
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
)

func TestModelRegistrySetProviderReplacesInsteadOfMerging(t *testing.T) {
	registry := NewModelRegistry(t.TempDir())
	if err := registry.RegisterExtensionProvider("dyn", extension.ProviderConfig{APIKey: "key", BaseURL: "http://a/v1", API: "openai-completions", Models: []extension.ProviderModelConfig{{ID: "m"}}}); err != nil {
		t.Error(err)
	}
	if !registry.HasConfiguredAuth("dyn") {
		t.Fatal("registered provider with a key is not configured")
	}
	registry.SetProvider("dyn", extension.ProviderConfig{BaseURL: "http://b/v1", API: "openai-completions", Models: []extension.ProviderModelConfig{}})
	if registry.HasConfiguredAuth("dyn") {
		t.Fatal("SetProvider kept the previous API key")
	}
	if entry, ok := registry.Resolve("dyn", "m"); !ok || entry.BaseURL != "http://b/v1" || entry.APIKey != "" {
		t.Fatalf("Resolve after SetProvider = %+v, %v", entry, ok)
	}
}

// The built-in llama.cpp provider publishes its catalog and resolved auth into
// the registry: models appear once a credential resolves and disappear again
// when it is removed, as upstream availability follows provider auth.
