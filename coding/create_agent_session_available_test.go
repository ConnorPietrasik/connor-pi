package coding

import (
	"context"
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
)

// The same selection for a provider that narrows its models per credential by its own filter (Provider.filterModels, models.ts:749), whatever its
// name: the hidden model comes first in the catalog and has auth, yet is not available, so the fallback selects the listed one.
func TestCreateAgentSessionFromServicesRestoreFallbackAppliesANativeProvidersFilter(t *testing.T) {
	clearProviderEnvKeys(t)
	services := servicesWithDefaultTools(t, nil)
	runtime := services.ModelRuntime()
	const id = "native-filter"
	models := []*ai.Model{nativeCompatModel("hidden", id, "https://custom.invalid/v1"), nativeCompatModel("visible", id, "https://custom.invalid/v1")}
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
			return slices.DeleteFunc(slices.Clone(models), func(model *ai.Model) bool { return model.ID == "hidden" })
		}}
	if err := runtime.RegisterNativeProvider(provider); err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.GetAvailable(t.Context()); err != nil {
		t.Fatal(err)
	}
	manager, err := NewInMemorySessionManager(services.CWD())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AppendModelChange(id, "zz-saved-model-gone"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AppendMessage(agent.AgentMessage{User: &agent.UserMessage{Role: agent.RoleUser, Content: ai.UserContentBlocks{ai.TextContent{Text: "saved message"}}}}); err != nil {
		t.Fatal(err)
	}
	result, err := CreateAgentSessionFromServices(CreateAgentSessionFromServicesOptions{Services: services, SessionManager: manager})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = result.Session.Close() })
	if model := result.Session.Model(); model == nil || model.ProviderMeta.ProviderID != id || model.ID != "visible" {
		t.Fatalf("selected %+v, want %s/visible: hidden is filtered from the availability", model, id)
	}
}
