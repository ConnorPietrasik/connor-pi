package coding

import (
	"testing"
)

func offeredFor(t *testing.T, svcs *AgentSessionServices, provider, modelID string) bool {
	t.Helper()
	for _, m := range svcs.ModelRuntime().GetModels(provider) {
		if m.ID == modelID {
			return true
		}
	}
	return false
}
