package ai

// The local-server path and the cloud strip are this fork's two load-bearing
// invariants, so they are asserted together: an openai-completions model on a
// models.json base URL still streams, while every API without an
// implementation in this fork is stripped and therefore offered nowhere.

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// TestLocalOpenAICompletionsStreamsFromABaseURL is the local OpenAI-style
// server: a model whose api is openai-completions and whose base URL is a
// caller's own endpoint completes a stream through the built-in provider.
func TestLocalOpenAICompletionsStreamsFromABaseURL(t *testing.T) {
	var gotModel string
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := r.ParseForm(); err == nil {
			_ = err
		}
		body := make([]byte, 0, 256)
		buf := make([]byte, 256)
		for {
			n, err := r.Body.Read(buf)
			body = append(body, buf[:n]...)
			if err != nil {
				break
			}
		}
		gotModel = string(body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"local-test\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"PONG\"},\"finish_reason\":null}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"local-test\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":1,\"total_tokens\":4}}\n\ndata: [DONE]\n\n"))
	}))
	defer server.Close()

	// A models.json entry becomes a GeneratedModel with these fields.
	model := &Model{
		ID: "local-test",
		ProviderMeta: ProviderMetadata{
			API:        APIOpenAICompletions,
			ProviderID: "local",
			BaseURL:    server.URL + "/v1",
		},
	}
	if model.ProviderMeta.API != APIOpenAICompletions {
		t.Fatalf("api = %q, want openai-completions", model.ProviderMeta.API)
	}
	if _, ok := LookupBuiltInProvider(APIOpenAICompletions); !ok {
		t.Fatal("openai-completions is not a registered built-in provider")
	}
	provider, err := directAPIProviderFor(APIOpenAICompletions, model, "test-key", ProviderEnv{})
	if err != nil {
		t.Fatalf("directAPIProviderFor: %v", err)
	}
	if provider == nil {
		t.Fatal("no provider built for openai-completions")
	}

	transcript := NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserText("ping")}}})
	stream, err := provider.Stream(t.Context(), transcript, BuildBaseOptions(model, transcript, StreamOptions{}, ""))
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	result := stream.Result()
	if result.ErrorMessage != "" {
		t.Fatalf("stream error: %s", result.ErrorMessage)
	}
	if !strings.Contains(gotModel, "local-test") {
		t.Fatalf("request did not carry the model id: %s", gotModel)
	}
	if !strings.HasSuffix(gotPath, "/chat/completions") {
		t.Fatalf("request path = %q, want it under /chat/completions", gotPath)
	}
	if got := textOf(result); !strings.Contains(got, "PONG") {
		t.Fatalf("assistant text = %q, want it to contain PONG", got)
	}
}

// TestCloudAPIsAreStrippedAndOfferedNowhere asserts that every API without an
// implementation in this fork is stripped: its models are offered nowhere and
// building one reports the strip rather than reaching a network.
func TestCloudAPIsAreStrippedAndOfferedNowhere(t *testing.T) {
	if len(GeneratedModels) == 0 {
		t.Skip("the built-in catalog is empty in this fork")
	}
	for _, api := range removedAPIs {
		t.Run(string(api), func(t *testing.T) {
			if !pigstrip.Has(pigstrip.ListAPIs, string(api)) {
				t.Fatalf("%s is not stripped", api)
			}
		})
	}
	// The APIs a local server needs stay registered.
	for _, api := range []API{APIOpenAICompletions, APIOpenAIResponses, APIPiMessages} {
		if _, ok := LookupBuiltInProvider(api); !ok {
			t.Errorf("%s is not a registered built-in provider", api)
		}
		if pigstrip.Has(pigstrip.ListAPIs, string(api)) {
			t.Errorf("%s must not be stripped", api)
		}
	}
	// No offered chat model may sit on a removed API.
	offered := OfferedGeneratedModels(GeneratedModels)
	for _, model := range offered {
		if isRemovedModelAPI(model.API) {
			t.Errorf("offered model %s/%s sits on removed API %s", model.Provider, model.ID, model.API)
		}
	}
}

// TestRemovedAPIsAreOfferedToNoProvider asserts the user-facing half of the cut:
// a removed API is stripped, so its provider is no login provider and its models
// are offered nowhere. The provider implementations are still on disk and still
// dispatchable, which is what lets the rest of the tree keep compiling; what
// matters is that nothing offers or selects them.
func TestRemovedAPIsAreOfferedToNoProvider(t *testing.T) {
	if len(GeneratedModels) == 0 {
		t.Skip("the built-in catalog is empty in this fork")
	}
	for _, api := range removedAPIs {
		t.Run(string(api), func(t *testing.T) {
			if !pigstrip.Has(pigstrip.ListAPIs, string(api)) {
				t.Fatalf("%s is not stripped", api)
			}
		})
	}
	// A catalog model on a removed API is not offered.
	offered := OfferedGeneratedModels(GeneratedModels)
	for _, model := range offered {
		if isRemovedModelAPI(model.API) {
			t.Errorf("offered model %s/%s sits on removed API %s", model.Provider, model.ID, model.API)
		}
	}
	// The APIs a local server needs stay registered and unstripped. pi-messages is
	// not a directAPIKnown case: it is reached through the compat registry, not
	// through directAPIProviderFor.
	for _, api := range []API{APIOpenAICompletions, APIOpenAIResponses, APIPiMessages} {
		if _, ok := LookupBuiltInProvider(api); !ok {
			t.Errorf("%s is not a registered built-in provider", api)
		}
		if pigstrip.Has(pigstrip.ListAPIs, string(api)) {
			t.Errorf("%s must not be stripped", api)
		}
	}
	for _, api := range []API{APIOpenAICompletions, APIOpenAIResponses} {
		if !directAPIKnown(api) {
			t.Errorf("directAPIKnown does not report %s as known", api)
		}
	}
	// A removed API is no longer known to the direct dispatcher.
	for _, api := range removedAPIs {
		if directAPIKnown(api) {
			t.Errorf("directAPIKnown still reports the removed %s as known", api)
		}
	}
}

func textOf(result *AssistantMessage) string {
	var out strings.Builder
	for _, block := range result.Content {
		if text, ok := block.(TextContent); ok {
			out.WriteString(text.Text)
		}
	}
	return out.String()
}
func pigstripHasAPI(id string) bool { return pigstrip.Has(pigstrip.ListAPIs, id) }

func isRemovedModelAPI(api API) bool {
	return slices.Contains(removedAPIs, api)
}

// removedAPIsList is the string form of removedAPIs for the tests that key by api name.
func removedAPIsList() []string {
	out := make([]string, 0, len(removedAPIs))
	for _, api := range removedAPIs {
		out = append(out, string(api))
	}
	return out
}

// TestStrippingAnAPIKeepsOpenRouterVariantsShared closes the bug that stripping an API some other
// provider's catalog serves used to cause. ListModels and the caller's own catalog both leave a
// stripped API's models out, and SharedOpenRouterRoutingVariants only returns the held list when the
// models it is given alias the bundled source. When the two disagreed about which models exist, the
// listed variants became copies while LookupModelExact kept returning the held ones, so one variant was
// held twice. The assertion is the pointer identity the D199 invariant is about.
func TestStrippingAnAPIKeepsOpenRouterVariantsShared(t *testing.T) {
	for _, provider := range []string{"openrouter", "anthropic"} {
		catalog := bundledOpenRouterModels()
		if provider != "openrouter" || len(catalog) == 0 {
			continue
		}
		listed := SharedOpenRouterRoutingVariants(catalog)
		if len(listed) == 0 {
			t.Fatal("no listed openrouter models")
		}
		variants := 0
		for i := range listed {
			if _, _, ok := OpenRouterRoutingVariant(listed[i].Provider, listed[i].ID); !ok {
				continue
			}
			variants++
			if got, ok := LookupModelExact("openrouter/" + listed[i].ID); !ok || got != &listed[i] {
				t.Fatalf("LookupModelExact(openrouter/%s) = %p, %t; want the listed entry %p", listed[i].ID, got, ok, &listed[i])
			}
		}
		if variants == 0 {
			t.Fatal("no routing variant was listed")
		}
	}
}
