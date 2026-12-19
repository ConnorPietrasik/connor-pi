package coding

import (
	"github.com/Pi-in-Go/PiG/ai"
	"os"
	"path/filepath"
	"testing"
)

func captureRegistryWarnings(t *testing.T, run func()) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "warnings")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = file
	defer func() { os.Stderr = previous; _ = file.Close() }()
	run()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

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
func registryProviderIDs(s *AgentSessionServices, id string) []string {
	var ids []string
	for _, m := range registryModelsForProvider(s.Registry(), id) {
		ids = append(ids, m.ModelID)
	}
	return ids
}
func registryRefresh(t *testing.T, s *AgentSessionServices) {
	t.Helper()
	result := s.ModelRuntime().Refresh(t.Context(), ai.ModelsRefreshOptions{AllowNetwork: new(false)})
	if result.Aborted || len(result.Errors) > 0 {
		t.Fatal(result)
	}
}
