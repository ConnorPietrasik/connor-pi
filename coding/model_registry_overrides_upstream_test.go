package coding

import (
	"testing"
)

func registryWithOverride(t *testing.T, provider, id string, override map[string]any) *AgentSessionServices {
	return registryTestServices(t, "", map[string]any{provider: map[string]any{"modelOverrides": map[string]any{id: override}}})
}
