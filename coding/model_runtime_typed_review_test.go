package coding

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// Review regressions for the typed ModelRuntime surface (Pi 0.99.1).

// lazy.ts:83 (Pi f3a64af07, #8635): lazyStream reports a setup rejection, including assertChatModel's, with reason "aborted" under an aborted signal (model-runtime.ts passes options?.signal).
func TestModelRuntimeNonChatRejectionIsAbortedUnderCancellation(t *testing.T) {
	for _, provider := range []string{"openrouter", "anthropic"} {
		t.Run(provider, func(t *testing.T) {
			services, _ := nativeCompatServices(t, "", nil)
			runtime := services.ModelRuntime()
			chat := &ai.Model{ID: "shared", Type: ai.ModelTypeImage, ProviderMeta: ai.ProviderMetadata{ProviderID: provider, API: ai.APIOpenAICompletions, BaseURL: "https://images.test/v1"}}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			request := ai.Context{Messages: []ai.Message{}}
			for name, result := range map[string]*ai.AssistantMessage{
				"Stream":       runtime.Stream(ctx, chat, request, ai.StreamOptions{}).Result(),
				"StreamSimple": runtime.StreamSimple(ctx, chat, request, ai.StreamOptions{}).Result(),
			} {
				if result.StopReason != ai.StopReasonAborted || !strings.Contains(result.ErrorMessage, "is not a chat model") {
					t.Errorf("%s: stopReason=%s error=%q", name, result.StopReason, result.ErrorMessage)
				}
			}
		})
	}
}

func typedModelIDs(models []ai.AnyModel) []string {
	ids := make([]string, 0, len(models))
	for _, model := range models {
		ids = append(ids, string(model.ModelType())+":"+model.ModelID())
	}
	return ids
}

// provider-composer.ts composeModelProvider: an extension image model composes under the baseUrl its provider
// registration declares. It cannot inherit one from models.json: readConfig drops a "type" written there, so the
// composed list holds no image model to take defaults from, and the fork ships no built-in image catalog either.
func TestModelRuntimeExtensionImageComposesUnderItsProviderBaseURL(t *testing.T) {
	services, _ := nativeCompatServices(t, `{"providers":{}}`, nil)
	runtime := services.ModelRuntime()
	image := &ai.ImageModel{ID: "proxy-image", Name: "Proxy image", API: ai.ImageAPI("test-images"), Input: []string{"text"}, Output: []string{"image"}}
	if err := runtime.RegisterProvider("ext-images", ProviderConfigInput{BaseURL: "https://or-config.test/v1", APIKey: "extension-secret", Models: []ai.AnyModel{image}}); err != nil {
		t.Fatal(err)
	}
	model, _ := runtime.GetModelOfType(ai.ModelTypeImage, "ext-images", image.ID).(*ai.ImageModel)
	if model == nil || model.BaseURL != "https://or-config.test/v1" || model.API != ai.ImageAPI("test-images") {
		t.Fatalf("image model = %+v", model)
	}
}

// provider-composer.ts getAllModels: with an OAuth credential, modifyModels projects the chat models and the other model types follow them, so a chat model modifyModels adds is listed by getAllModels and getModelOfType("chat").


func TestComposedProviderMissingImageImplementationResolvesAnErrorResult(t *testing.T) {
	services, _ := nativeCompatServices(t, "", nil)
	runtime := services.ModelRuntime()
	image := imagesTestImageModel("extension-images", "flux")
	image.API = "other-images"
	if err := runtime.RegisterProvider("extension-images", ProviderConfigInput{APIKey: "k", Models: []ai.AnyModel{image}, Images: ai.ProviderImageAPIMap{"test-images": {GenerateImages: func(_ context.Context, model *ai.ImageModel, _ ai.ImagesContext, _ ai.ImagesOptions) (ai.AssistantImages, error) {
		return imagesTestOKResult(model), nil
	}}}}); err != nil {
		t.Fatal(err)
	}
	provider := runtime.GetProvider("extension-images")
	if provider == nil || provider.GenerateImages == nil {
		t.Fatalf("provider = %+v", provider)
	}
	model, _ := runtime.GetModelOfType(ai.ModelTypeImage, "extension-images", "flux").(*ai.ImageModel)
	if model == nil {
		t.Fatal("missing image model")
	}
	result, err := provider.GenerateImages(t.Context(), model, imagesTestContext, ai.ImagesOptions{})
	if err != nil || result.StopReason != ai.ImagesStopReasonError || result.ErrorMessage != `Provider extension-images has no image implementation for "other-images"` || result.Model != "flux" {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
}

// model-runtime.ts getProvider returns a usable Provider; a provider with chat models keeps its stream functions. Every
// provider here is one this fork declares itself: the built-in catalog lists no provider.
func TestModelRuntimeGetProviderKeepsStreamFunctions(t *testing.T) {
	services, _ := nativeCompatServices(t, `{"providers":{"custom-compatible":{"baseUrl":"https://compat.test/v1","apiKey":"k","api":"openai-completions","models":[{"id":"m"}]},"plain-key":{"apiKey":"k"}}}`, nil)
	runtime := services.ModelRuntime()
	for _, id := range []string{"custom-compatible", "plain-key"} {
		provider := runtime.GetProvider(id)
		if provider == nil || provider.Stream == nil || provider.StreamSimple == nil {
			t.Fatalf("%s provider = %+v", id, provider)
		}
	}
}

// Models.getAllModels returns the provider's list without changing it; binding the chat models for the runtime must not write into a native provider's own slice.
func TestModelRuntimeGetAllModelsLeavesTheProviderListUnchanged(t *testing.T) {
	services, _ := nativeCompatServices(t, "", nil)
	runtime := services.ModelRuntime()
	chat := nativeCompatModel("owned", "owned-list", "https://owned.test/v1")
	owned := []ai.AnyModel{chat, imagesTestImageModel("owned-list", "flux")}
	provider := nativeCompatProvider(chat)
	provider.ID = "owned-list"
	provider.GetAllModels = func() ([]ai.AnyModel, error) { return owned, nil }
	if err := runtime.RegisterNativeProvider(provider); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got := typedModelIDs(runtime.GetAllModels("owned-list")); !reflect.DeepEqual(got, []string{"chat:owned", "image:flux"}) {
			t.Fatalf("GetAllModels = %v", got)
		}
	}
	if owned[0] != ai.AnyModel(chat) {
		t.Fatalf("provider list was rewritten: %p != %p", owned[0], chat)
	}
}
