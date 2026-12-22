package codingagent

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/tui"

	"github.com/Pi-in-Go/PiG/ai"
)

func credentialTestProvider(id string) *ai.ModelsProvider {
	return &ai.ModelsProvider{ID: id, Name: id, GetModels: func() ([]*ai.Model, error) {
		return []*ai.Model{{ID: "dynamic", DisplayName: "Dynamic", Input: []string{"text"}, ProviderMeta: ai.ProviderMetadata{ProviderID: id, API: ai.APIOpenAICompletions, BaseURL: "https://example.test/v1"}, Capabilities: ai.ModelCapabilities{ContextWindow: 1000, MaxOutputTokens: 100}}}, nil
	}, Auth: ai.ProviderAuth{APIKey: &ai.APIKeyAuth{Name: "API key", Check: func(_ context.Context, input ai.APIKeyAuthInput) (*ai.AuthCheck, error) {
		if input.Credential == nil {
			return nil, nil
		}
		return &ai.AuthCheck{Type: ai.CredentialAPIKey, Source: "stored"}, nil
	}, Resolve: func(_ context.Context, input ai.APIKeyAuthInput) (*ai.AuthResult, error) {
		if input.Credential == nil {
			return nil, nil
		}
		return &ai.AuthResult{Auth: ai.ModelAuth{APIKey: input.Credential.Key}, Source: "stored"}, nil
	}}}}
}
func credentialTestRuntime(t *testing.T, store ai.CredentialStore, providers ...*ai.ModelsProvider) *ModelRegistry {
	t.Helper()
	registry := NewModelRegistry(t.TempDir())
	registry.runtimeCredentials.Store(ai.NewRuntimeCredentials(store))
	for _, provider := range providers {
		if err := registry.RegisterNativeModelsProvider(provider); err != nil {
			t.Fatal(err)
		}
	}
	// Each registration queues Pi's unawaited local refresh (model-runtime.ts:750). Pi's test awaits before arming failures, so run it here.
	registry.YieldToRegistrationRefresh(t.Context())
	ids := make([]string, len(providers))
	for i, provider := range providers {
		ids[i] = provider.ID
	}
	result := registry.RefreshNativeProviders(t.Context(), ai.ModelsRefreshOptions{AllowNetwork: new(false), Providers: ids})
	if result.Aborted || len(result.Errors) != 0 {
		t.Fatalf("initial refresh = %+v", result)
	}
	// A test that holds a registration refresh releases it as it returns, which starts a refresh on the task owner that writes models-store.json. CloseModelTasks joins that work before TempDir removes the directory.
	t.Cleanup(registry.CloseModelTasks)
	return registry
}
func newPostLoginTestMode(t *testing.T) *InteractiveMode {
	t.Helper()
	restoreStartupTheme(t)
	t.Setenv("PI_OFFLINE", "1")
	dir := t.TempDir()
	registry := NewModelRegistry(dir)
	auth, err := ai.NewAuthStorage(filepath.Join(dir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	registry.SetAuthStorage(auth)
	m := NewInteractiveMode(nil, InteractiveModeOptions{
		AgentDir: dir, CWD: t.TempDir(), DefaultModelPerProvider: DefaultModelPerProvider(), ModelRegistry: registry, SettingsManager: NewSettingsManager(t.TempDir(), dir),
		ModelBuilder: func(spec string) (*ai.Model, error) {
			provider, id, _ := strings.Cut(spec, "/")
			return &ai.Model{ID: id, ProviderMeta: ai.ProviderMetadata{ProviderID: provider}, Capabilities: ai.ModelCapabilities{MaxThinking: ai.ThinkingLevelHigh}}, nil
		},
	})
	m.chatContainer = tui.NewContainer()
	m.editorContainer = tui.NewContainer()
	m.editor = tui.NewEditor()
	m.tuiInst = tui.NewWithOutput(io.Discard, 200, 40)
	m.statusLine = NewFooterComponent(nil, "", nil)
	m.agent = mustNewAgent(agent.AgentOptions{})
	m.backgroundCtx, m.backgroundCancel = context.WithCancel(t.Context())
	t.Cleanup(func() { m.backgroundCancel(); m.backgroundTasks.Wait() })
	return m
}

func providerDefault(provider string) string { return DefaultModelPerProvider()[provider] }
