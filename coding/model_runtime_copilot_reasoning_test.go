package coding

import (
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
)

func copilotRuntimeModel(t *testing.T, services *AgentSessionServices, api ai.API, id string) *ai.Model {
	t.Helper()
	access := "tid=test;exp=9999999999;proxy-ep=proxy.individual.githubcopilot.com;"
	if err := services.Auth().Set("github-copilot", ai.Credential{Type: ai.CredentialOAuth, Refresh: "github-access-token", Access: access, Expires: time.Now().Add(time.Hour).UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range services.ModelRuntime().GetModels() {
		if candidate.ProviderMeta.ProviderID == "github-copilot" && candidate.ProviderMeta.API == api && (id == "" || candidate.ID == id) {
			return candidate
		}
	}
	t.Fatalf("catalog has no github-copilot %s model %q", api, id)
	return nil
}
