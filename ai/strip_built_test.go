package ai

import (
	"fmt"
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// strippedAPIProviders names the catalog provider each stripped API serves. A
// provider appears here when every catalog model of it sits on one of these
// APIs, so stripping the API leaves the provider without a model.
//
// The five entries are the APIs this fork records as stripped at init
// (removed_apis.go). vercel-ai-gateway and huggingface are absent on purpose:
// they route through openai-completions, which stays offered.
var strippedAPIProviders = map[string]string{
	string(APIAnthropicMessages):    "anthropic",
	string(APIGoogleGenerativeAI):   "google",
	string(APIGoogleInteractions):   "google-ai-ultra",
	string(APIMistralConversations): "mistral",
	string(APIOpenAICodexResponses): "openai-codex",
}

// BuiltStrippedAPIs lists the model APIs this test binary is built without: the
// APIs removed_apis.go records as stripped at init, plus the API of each
// pig_strip_<api> build tag.
func BuiltStrippedAPIs() []string {
	out := make([]string, 0, len(removedAPIs))
	for _, api := range removedAPIs {
		out = append(out, string(api))
	}
	return out
}

// BuiltStrippedProviders lists the catalog providers this test binary is built without: the provider of each of BuiltStrippedAPIs.
func BuiltStrippedProviders() []string {
	var providers []string
	for _, api := range BuiltStrippedAPIs() {
		providers = append(providers, strippedAPIProviders[api])
	}
	return providers
}

// BuiltAPI reports whether this test binary links api: it is not one of BuiltStrippedAPIs.
func BuiltAPI(api API) bool { return !slices.Contains(BuiltStrippedAPIs(), string(api)) }

// strippedAPIMessage is the error a request for provider's api reports in a build that strips the API.
func strippedAPIMessage(provider string, api API) string {
	return fmt.Sprintf("Provider %s: API %s is stripped from this Piglet (strip.apis: %s)", provider, api, api)
}

// BuiltCatalogModel reports whether this test binary links the API of the catalog model named provider/id. An unknown model counts as built, so the test that names it fails on its own lookup.
func BuiltCatalogModel(spec string) bool {
	model, ok := LookupModelExact(spec)
	return !ok || BuiltAPI(model.API)
}

// panics reports whether call panics.
func panics(call func()) (panicked bool) {
	defer func() { panicked = recover() != nil }()
	call()
	return false
}

// The tagged twins agree with the strip state the build recorded: an API is in
// BuiltStrippedAPIs exactly when it is stripped at start, and its provider is
// then stripped. google-interactions has no catalog provider of its own, so it
// is checked for the API only.
func TestBuiltStrippedProvidersMatchTheStripState(t *testing.T) {
	for _, api := range pigstrip.Known(pigstrip.ListAPIs) {
		stripped, listed := pigstrip.Has(pigstrip.ListAPIs, api), slices.Contains(BuiltStrippedAPIs(), api)
		if stripped != listed {
			t.Errorf("API %s stripped = %v, in BuiltStrippedAPIs = %v", api, stripped, listed)
		}
		provider := strippedAPIProviders[api]
		if provider == "" {
			continue
		}
		if got, want := ProviderStripped(provider), pigstrip.Has(pigstrip.ListAPIs, api); got != want {
			t.Errorf("ProviderStripped(%s) = %v, want %v", provider, got, want)
		}
	}
}
