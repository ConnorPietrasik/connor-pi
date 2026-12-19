package coding

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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
	image := &ai.ImageModel{ID: "proxy-image", Name: "Proxy image", API: ai.APIImagesOpenRouter, Input: []string{"text"}, Output: []string{"image"}}
	if err := runtime.RegisterProvider("ext-images", ProviderConfigInput{BaseURL: "https://or-config.test/v1", APIKey: "extension-secret", Models: []ai.AnyModel{image}}); err != nil {
		t.Fatal(err)
	}
	model, _ := runtime.GetModelOfType(ai.ModelTypeImage, "ext-images", image.ID).(*ai.ImageModel)
	if model == nil || model.BaseURL != "https://or-config.test/v1" || model.API != ai.APIImagesOpenRouter {
		t.Fatalf("image model = %+v", model)
	}
}

// provider-composer.ts getAllModels: with an OAuth credential, modifyModels projects the chat models and the other model types follow them, so a chat model modifyModels adds is listed by getAllModels and getModelOfType("chat").
func TestModelRuntimeModifyModelsProjectionReachesTypedLists(t *testing.T) {
	services, _ := nativeCompatServices(t, "", map[string]ai.Credential{"extension-oauth": {Type: ai.CredentialOAuth, Access: "access", Refresh: "refresh", Expires: time.Now().Add(time.Minute).UnixMilli()}})
	runtime := services.ModelRuntime()
	model := nativeCompatModel("base", "extension-oauth", "https://example.test/v1")
	image := imagesTestImageModel("extension-oauth", "flux")
	if err := runtime.RegisterProvider("extension-oauth", ProviderConfigInput{BaseURL: model.ProviderMeta.BaseURL, API: model.ProviderMeta.API, Models: []ai.AnyModel{image, model}, Images: ai.ProviderImageAPIMap{"test-images": {GenerateImages: func(_ context.Context, model *ai.ImageModel, _ ai.ImagesContext, _ ai.ImagesOptions) (ai.AssistantImages, error) {
		return imagesTestOKResult(model), nil
	}}}, OAuth: &ExtensionOAuthConfig{Name: "Extension OAuth", RefreshToken: func(_ context.Context, credential ai.Credential) (ai.Credential, error) { return credential, nil }, GetAPIKey: func(credential ai.Credential) string { return credential.Access }, ModifyModels: func(models []*ai.Model, credential ai.Credential) ([]*ai.Model, error) {
		if credential.Access == "access" {
			return append(models, nativeCompatModel("credential-model", "extension-oauth", "https://example.test/v1")), nil
		}
		return models, nil
	}}}); err != nil {
		t.Fatal(err)
	}
	if result := runtime.Refresh(t.Context(), ai.ModelsRefreshOptions{AllowNetwork: new(false)}); result.Aborted || len(result.Errors) > 0 {
		t.Fatalf("refresh=%+v", result)
	}
	if got, want := typedModelIDs(runtime.GetAllModels("extension-oauth")), []string{"chat:base", "chat:credential-model", "image:flux"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("GetAllModels = %v, want %v", got, want)
	}
	if runtime.GetModelOfType(ai.ModelTypeChat, "extension-oauth", "credential-model") == nil {
		t.Fatal("GetModelOfType misses the modifyModels projection")
	}
}

// provider-composer.ts:566-575: modifyModels is synchronous and the composer does not catch it, so an exception of the hook reaches the caller of the model listing. Here the hook's error is the listing's error, from getModels and getAllModels alike, and the listing recovers once the hook stops failing.
func TestModelRuntimeModifyModelsErrorIsTheListingsError(t *testing.T) {
	services, _ := nativeCompatServices(t, "", map[string]ai.Credential{"extension-oauth": {Type: ai.CredentialOAuth, Access: "access", Refresh: "refresh", Expires: time.Now().Add(time.Minute).UnixMilli()}})
	runtime := services.ModelRuntime()
	model := nativeCompatModel("base", "extension-oauth", "https://example.test/v1")
	var failing atomic.Bool
	failing.Store(true)
	if err := runtime.RegisterProvider("extension-oauth", ProviderConfigInput{BaseURL: model.ProviderMeta.BaseURL, API: model.ProviderMeta.API, Models: []ai.AnyModel{model}, OAuth: &ExtensionOAuthConfig{Name: "Extension OAuth", RefreshToken: func(_ context.Context, credential ai.Credential) (ai.Credential, error) { return credential, nil }, GetAPIKey: func(credential ai.Credential) string { return credential.Access }, ModifyModels: func(models []*ai.Model, _ ai.Credential) ([]*ai.Model, error) {
		if failing.Load() {
			return nil, errors.New("modify exploded")
		}
		return models, nil
	}}}); err != nil {
		t.Fatal(err)
	}
	runtime.Refresh(t.Context(), ai.ModelsRefreshOptions{AllowNetwork: new(false)})
	provider := runtime.GetProvider("extension-oauth")
	if _, err := provider.GetModels(); err == nil || err.Error() != "modify exploded" {
		t.Fatalf("GetModels error = %v, want the hook's error", err)
	}
	if _, err := provider.GetAllModels(); err == nil || err.Error() != "modify exploded" {
		t.Fatalf("GetAllModels error = %v, want the hook's error", err)
	}
	failing.Store(false)
	if models, err := provider.GetModels(); err != nil || len(models) != 1 || models[0].ID != "base" {
		t.Fatalf("GetModels after the hook recovered = %v, %v", models, err)
	}
}

// provider-composer.ts composeModelProvider: a composed provider whose extension lacks the model's image API resolves an error result instead of rejecting.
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
