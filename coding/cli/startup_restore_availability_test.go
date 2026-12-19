package cli

import (
	"context"
	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"slices"
	"testing"
)

// The same selection for a provider that narrows its models per credential by its own filter (Provider.filterModels, models.ts:749), whatever its
// name: the hidden model comes first in the catalog and has auth, yet is not available, so the fallback selects the listed one.
func TestStartupRestoreFallbackAppliesANativeProvidersFilter(t *testing.T) {
	services := testServices(t, isolateProviderAuthEnv(t))
	t.Cleanup(services.Close)
	const id = "native-filter"
	model := func(name string) *ai.Model {
		return &ai.Model{ID: name, DisplayName: name, Input: []string{"text"}, ProviderMeta: ai.ProviderMetadata{ProviderID: id, API: ai.APIOpenAICompletions, BaseURL: "https://custom.invalid/v1"}}
	}
	models := []*ai.Model{model("hidden"), model("visible")}
	if err := services.Auth().Set(id, ai.Credential{Type: ai.CredentialAPIKey, Key: "configured"}); err != nil {
		t.Fatal(err)
	}
	provider := &ai.ModelsProvider{ID: id, GetModels: func() ([]*ai.Model, error) { return models, nil },
		Auth: ai.ProviderAuth{APIKey: &ai.APIKeyAuth{Check: func(_ context.Context, input ai.APIKeyAuthInput) (*ai.AuthCheck, error) {
			if input.Credential == nil {
				return nil, nil
			}
			return &ai.AuthCheck{Type: ai.CredentialAPIKey, Source: "stored key"}, nil
		}}},
		FilterModels: func(models []*ai.Model, _ *ai.Credential) []*ai.Model {
			return slices.DeleteFunc(slices.Clone(models), func(m *ai.Model) bool { return m.ID == "hidden" })
		}}
	if err := services.ModelRuntime().RegisterNativeProvider(provider); err != nil {
		t.Fatal(err)
	}
	if _, err := services.ModelRuntime().GetAvailable(t.Context()); err != nil {
		t.Fatal(err)
	}
	manager, err := coding.NewInMemorySessionManager(services.CWD())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AppendModelChange(id, "zz-saved-model-gone"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AppendMessage(agent.AgentMessage{User: &agent.UserMessage{Role: agent.RoleUser, Content: ai.UserContentBlocks{ai.TextContent{Text: "saved message"}}}}); err != nil {
		t.Fatal(err)
	}
	got, err := selectStartupModel(context.Background(), startupModelOptions{Continuing: true, SessionManager: manager}, codingagent.Settings{}, services)
	if err != nil {
		t.Fatal(err)
	}
	if got.Model == nil || got.Model.ProviderMeta.ProviderID != id || got.Model.ID != "visible" {
		t.Fatalf("selected %+v, want %s/visible: hidden is filtered from the availability", got.Model, id)
	}
}
