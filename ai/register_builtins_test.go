package ai

import "testing"

func TestLookupBuiltInProvider(t *testing.T) {
	// Verify every registered built-in API can construct a provider.
	for _, api := range []API{
		APIOpenAICompletions,
		APIMistralConversations,
		APIOpenAIResponses,
		APIAnthropicMessages,
		APIGoogleGenerativeAI,
		// providers:
		APIOpenAICodexResponses,
		// Bedrock stub (returns error on Stream but constructs successfully):
	} {
		f, ok := LookupBuiltInProvider(api)
		if !BuiltAPI(api) {
			// A build with this API's pig_strip tag registers no factory for it.
			if ok {
				t.Errorf("LookupBuiltInProvider(%q) found a factory for an API this build strips", api)
			}
			continue
		}
		if !ok {
			t.Errorf("LookupBuiltInProvider(%q) not found", api)
			continue
		}
		p := f("key", "model", "")
		if p == nil {
			t.Errorf("factory for %q returned nil", api)
		}
		_ = p.Close()
	}
}

func TestLookupBuiltInProvider_NotRegistered(t *testing.T) {
	_, ok := LookupBuiltInProvider("nonexistent")
	if ok {
		t.Error("expected unknown API to not be found")
	}
}

func TestRegisteredAPIs(t *testing.T) {
	apis := RegisteredAPIs()
	// 7 built-in APIs are registered, less the APIs this build strips.
	if want := 7 - len(BuiltStrippedAPIs()); len(apis) < want {
		t.Errorf("expected at least %d registered APIs, got %d", want, len(apis))
	}
	for _, api := range apis {
		if api == API("google-gemini-cli") {
			t.Fatalf("RegisteredAPIs unexpectedly includes removed built-in API %q", api)
		}
	}
}
