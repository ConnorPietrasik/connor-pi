package coding

import (
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

func registryInput(baseURL, api string, ids ...string) ProviderConfigInput {
	input := ProviderConfigInput{BaseURL: baseURL, API: ai.API(api), APIKey: "test-key"}
	for _, id := range ids {
		input.Models = append(input.Models, &ai.Model{ID: id, DisplayName: id, Input: []string{"text"}, Capabilities: ai.ModelCapabilities{ContextWindow: 100000, MaxOutputTokens: 8000}})
	}
	return input
}
func registerRegistryInput(t *testing.T, s *AgentSessionServices, id string, input ProviderConfigInput) {
	t.Helper()
	if err := s.Registry().RegisterProvider(id, input); err != nil {
		t.Fatal(err)
	}
}
func registryRefresh(t *testing.T, s *AgentSessionServices) {
	t.Helper()
	result := s.ModelRuntime().Refresh(t.Context(), ai.ModelsRefreshOptions{AllowNetwork: new(false)})
	if result.Aborted || len(result.Errors) > 0 {
		t.Fatal(result)
	}
}
