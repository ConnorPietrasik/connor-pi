package ai

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// A Piglet's strip.apis disables an API the way a pig_strip_<api> Binary compiles it out: building a provider for one of its models reports the strip, and the built-in registry omits it. This fork records its cloud APIs as stripped at init, so every one of them reports the strip; the OpenAI-family APIs a local server needs still build.
func TestStrippedAPIProviderBuildReportsStrip(t *testing.T) {
	for _, tc := range strippedAPICatalogCases {
		t.Run(string(tc.api), func(t *testing.T) {
			if !slices.Contains(StrippableAPIs(), tc.api) {
				t.Fatalf("%s is not a strippable API", tc.api)
			}
			t.Cleanup(pigstrip.Strip(pigstrip.ListAPIs, string(tc.api)))
			provider, err := directAPIProvider(mustGeneratedModel(t, tc.provider, tc.model).ToModel(), "key", nil)
			want := "Provider " + tc.provider + ": API " + string(tc.api) + " is stripped from this Piglet (strip.apis: " + string(tc.api) + ")"
			if provider != nil || err == nil || err.Error() != want {
				t.Fatalf("stripped build = %v, %v; want %q", provider, err, want)
			}
			if _, ok := LookupBuiltInProvider(tc.api); ok {
				t.Fatalf("LookupBuiltInProvider(%s) found a stripped API", tc.api)
			}
			if slices.Contains(RegisteredAPIs(), tc.api) {
				t.Fatalf("RegisteredAPIs() lists stripped %s", tc.api)
			}
		})
	}
	provider, err := directAPIProvider(&Model{ID: "local", ProviderMeta: ProviderMetadata{ProviderID: "local", API: APIOpenAICompletions}}, "key", nil)
	if err != nil || provider == nil {
		t.Fatalf("openai-completions build = %v, %v; want a provider", provider, err)
	}
	if _, ok := LookupBuiltInProvider(APIOpenAICompletions); !ok {
		t.Fatal("LookupBuiltInProvider(openai-completions) not found")
	}
}
