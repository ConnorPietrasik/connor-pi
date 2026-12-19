package ai

import (
	"context"
	"testing"
	"time"
)

// Ports .upstream/v0.99.1/packages/ai/test/images-models.test.ts, the source-only cases of
// model-types.test.ts, and the added case of models-runtime.test.ts.
// "rejects chat models at the image entry point at runtime" and the compile-time case of model-types.test.ts
// are unrepresentable in Go: Models.GenerateImages takes *ImageModel.

func typedChatModel(provider, id string) *Model {
	return &Model{ID: id, DisplayName: id, ProviderMeta: ProviderMetadata{ProviderID: provider, API: "test-chat", BaseURL: "https://example.test/v1"}, Input: []string{"text"}, Capabilities: ModelCapabilities{ContextWindow: 1000, MaxOutputTokens: 100}}
}

func typedImageModel(provider, id string) *ImageModel {
	return &ImageModel{ID: id, Name: id, API: "test-images", Provider: provider, BaseURL: "https://example.test/v1", Input: []string{"text"}, Output: []string{"image"}}
}

func typedOKResult(model *ImageModel) AssistantImages {
	return AssistantImages{API: model.API, Provider: model.Provider, Model: model.ID, Output: []ContentBlock{ImageContent{Data: "aGk=", MimeType: "image/png"}}, StopReason: ImagesStopReasonStop, Timestamp: time.Now().UnixMilli()}
}

type typedGenerateCall struct {
	model   *ImageModel
	options ImagesOptions
}

type typedProviderInput struct {
	id     string
	models []AnyModel
	envVar string
	calls  *[]typedGenerateCall
	images []ImageAPI
	// chat replaces the default chat implementation, whose streams never settle.
	chat *ProviderStreams
}

func typedTestProvider(input typedProviderInput) *ModelsProvider {
	generate := func(_ context.Context, model *ImageModel, _ ImagesContext, options ImagesOptions) (AssistantImages, error) {
		if input.calls != nil {
			*input.calls = append(*input.calls, typedGenerateCall{model, options})
		}
		return typedOKResult(model), nil
	}
	imageAPIs := input.images
	if imageAPIs == nil {
		imageAPIs = []ImageAPI{"test-images"}
	}
	images := ProviderImageAPIMap{}
	for _, api := range imageAPIs {
		images[api] = &ProviderImages{GenerateImages: generate}
	}
	models := input.models
	if models == nil {
		models = []AnyModel{typedImageModel(input.id, "model-a")}
	}
	chat := input.chat
	if chat == nil {
		chat = typedChatStreams()
	}
	return CreateProvider(CreateProviderOptions{ID: input.id, Auth: ProviderAuth{APIKey: &APIKeyAuth{Name: "Test key", Resolve: func(_ context.Context, request APIKeyAuthInput) (*AuthResult, error) {
		if input.envVar == "" {
			return &AuthResult{}, nil
		}
		key, _ := request.Ctx.Env(input.envVar)
		source := input.envVar
		if request.Credential != nil {
			key = request.Credential.Key
			source = "stored"
		}
		if key == "" {
			return nil, nil
		}
		return &AuthResult{Auth: ModelAuth{APIKey: key}, Source: source}, nil
	}}}, Models: models, API: ProviderAPIMap{"test-chat": chat}, Images: images})
}

func typedChatStreams() *ProviderStreams {
	stream := func(context.Context, *Model, TranscriptContext, StreamOptions) (*AssistantMessageEventStream, error) {
		return NewAssistantMessageEventStream(), nil
	}
	return &ProviderStreams{Stream: stream, StreamSimple: stream}
}

func typedAuthContext(env map[string]string) *AuthContext {
	return &AuthContext{Env: func(name string) (string, bool) { value, ok := env[name]; return value, ok }, FileExists: func(string) bool { return false }}
}

func modelIDs[T AnyModel](models []T) []string {
	ids := []string{}
	for _, model := range models {
		ids = append(ids, model.ModelID())
	}
	return ids
}

func typedNoAuth() ProviderAuth {
	return ProviderAuth{APIKey: &APIKeyAuth{Name: "Test", Resolve: func(context.Context, APIKeyAuthInput) (*AuthResult, error) { return &AuthResult{}, nil }}}
}

func storedModelIDs(t *testing.T, models []AnyModel) []string {
	t.Helper()
	ids := []string{}
	for _, model := range models {
		ids = append(ids, model.ModelID())
	}
	return ids
}

func imageModelOf(t testing.TB, models *Models, provider, id string) *ImageModel {
	t.Helper()
	model, ok := models.GetModelOfType(ModelTypeImage, provider, id).(*ImageModel)
	if !ok || model == nil {
		t.Fatalf("image model %s/%s is missing", provider, id)
	}
	return model
}
