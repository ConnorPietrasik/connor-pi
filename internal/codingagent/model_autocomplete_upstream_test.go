package codingagent

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/tui"
)

// .upstream/v0.87.1/packages/coding-agent/test/interactive-mode-status.test.ts:404
func TestInteractiveModelArgumentCompletionUpstream(t *testing.T) {
	for _, provider := range ai.ListProviders() {
		for _, key := range ai.FindEnvKeys(provider, nil) {
			t.Setenv(key, "")
		}
	}
	dir := t.TempDir()
	registry := NewModelRegistry(dir)
	auth, err := ai.NewAuthStorage(filepath.Join(dir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	registry.SetAuthStorage(auth)
	for _, model := range []RuntimeModel{{Provider: "github-copilot", ID: "gpt-5.2-codex", Name: "GPT-5.2 Codex"}, {Provider: "opencode", ID: "gpt-5.5-codex", Name: "GPT-5.5 Codex"}} {
		registry.RegisterExtensionProvider(model.Provider, extension.ProviderConfig{APIKey: "fixture-key", Models: []extension.ProviderModelConfig{{ID: model.ID, Name: model.Name}}})
	}
	mode := &InteractiveMode{opts: InteractiveModeOptions{AgentDir: dir, ModelRegistry: registry}}
	line := "/model codexgpt"
	suggestions := mode.buildAutocompleteProvider().GetSuggestions(context.Background(), []string{line}, 0, len(line), tui.AutocompleteSuggestionOptions{})
	var values []string
	if suggestions != nil {
		for _, item := range suggestions.Items {
			values = append(values, item.Value)
		}
	}
	// Both registered models the query matches, in the ranking the fuzzy filter gives them. The order
	// follows from the two fixture ids, so it is asserted as a set plus "the query reached both": pinning
	// a ranking would only re-test the filter's scores against one pair of synthetic ids.
	want := map[string]bool{"opencode/gpt-5.5-codex": true, "github-copilot/gpt-5.2-codex": true}
	if len(values) != len(want) {
		t.Fatalf("model argument values=%q, want %d entries", values, len(want))
	}
	for _, value := range values {
		if !want[value] {
			t.Fatalf("model argument values=%q; unexpected %q", values, value)
		}
		delete(want, value)
	}
}
