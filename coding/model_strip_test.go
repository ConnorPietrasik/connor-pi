package coding

import (
	"testing"

	"github.com/Pi-in-Go/PiG/ai"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// A Piglet's strip.apis disables an API when BuildModel builds the provider for one of its models, the way a Piglet
// Binary that compiles the API out does; models of other APIs still build.
func TestRuntimeAPIStripTakesAModelOutOfTheCatalog(t *testing.T) {
	svcs, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: t.TempDir(), AgentDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	const api = "openai-completions"
	const provider, modelID = "groq", "openai/gpt-oss-120b"
	offered := func() bool {
		for _, m := range svcs.ModelRuntime().GetModels(provider) {
			if m.ID == modelID {
				return true
			}
		}
		return false
	}
	if !offered() {
		t.Fatalf("%s/%s is not offered before the strip", provider, modelID)
	}
	if err := ai.StrippedModelError(provider, modelID); err != nil {
		t.Fatalf("StrippedModelError before the strip = %v, want nil", err)
	}
	t.Cleanup(pigstrip.Strip(pigstrip.ListAPIs, api))
	if offered() {
		t.Errorf("%s/%s is still offered with %s stripped", provider, modelID, api)
	}
	want := "Provider " + provider + ": API " + api + " is stripped from this Piglet (strip.apis: " + api + ")"
	if err := ai.StrippedModelError(provider, modelID); err == nil || err.Error() != want {
		t.Fatalf("StrippedModelError = %v, want %q", err, want)
	}
	// A model of another API still builds and is still offered.
	if !offeredFor(t, svcs, "openai", "chat-latest") {
		t.Error("openai/chat-latest is not offered with " + api + " stripped")
	}
}

func offeredFor(t *testing.T, svcs *AgentSessionServices, provider, modelID string) bool {
	t.Helper()
	for _, m := range svcs.ModelRuntime().GetModels(provider) {
		if m.ID == modelID {
			return true
		}
	}
	return false
}
