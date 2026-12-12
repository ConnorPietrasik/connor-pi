package coding

import (
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
)

// A model id another provider catalogs must not lend that provider's API to an extension provider's model.
func TestBuildModelIgnoresOtherProvidersCatalog(t *testing.T) {
	if _, ok := ai.LookupModelExact("ant-ling/Ling-3.0-flash"); !ok {
		t.Fatal("the generated catalog no longer has ant-ling/Ling-3.0-flash: pick another model id that one provider catalogs and the test's extension provider does not")
	}
	services := newTestServices(t)
	if err := services.Registry().RegisterExtensionProvider("proxy", extension.ProviderConfig{BaseURL: "http://127.0.0.1:1/v1", API: ai.APIOpenAIResponses, APIKey: "test-key", Models: []extension.ProviderModelConfig{{ID: "Ling-3.0-flash", Name: "Ling 3.0 Flash", Input: []string{"text"}}}}); err != nil {
		t.Fatal(err)
	}
	model, err := BuildModel("proxy/Ling-3.0-flash", services)
	if err != nil {
		t.Fatal(err)
	}
	if model.ProviderMeta.API != ai.APIOpenAIResponses || model.ProviderMeta.BaseURL != "http://127.0.0.1:1/v1" {
		t.Fatalf("api = %q, baseURL = %q", model.ProviderMeta.API, model.ProviderMeta.BaseURL)
	}
}
