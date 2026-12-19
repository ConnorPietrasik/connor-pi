package coding

import (
	"context"
	"github.com/Pi-in-Go/PiG/ai"
)

// Ports .upstream/v0.99.1/packages/coding-agent/test/model-runtime-images.test.ts.
// The cases that classify (lines 129-172 and the typesafe assertion at line 320) read
// ai.ProviderClassifier.Classify, which family 3 defines; they live in
// model_runtime_classifiers_upstream_test.go once that lands.

func imagesTestImageModel(provider, id string) *ai.ImageModel {
	return &ai.ImageModel{ID: id, Name: id, API: "test-images", Provider: provider, BaseURL: "https://images.test/v1", Input: []string{"text"}, Output: []string{"image"}}
}

func imagesTestClassifierModel(provider, id string) *ai.ClassifierModel {
	return &ai.ClassifierModel{ID: id, Name: id, API: "test-classifier", Provider: provider, BaseURL: "https://classifier.test/v1", Input: []string{"text"}, ContextWindow: 1000}
}

var imagesTestContext = ai.ImagesContext{Input: []ai.ContentBlock{ai.TextContent{Text: "a red circle"}}}

func imagesTestOKResult(model *ai.ImageModel) ai.AssistantImages {
	return ai.AssistantImages{API: model.API, Provider: model.Provider, Model: model.ID, Output: []ai.ContentBlock{ai.ImageContent{Data: "aGk=", MimeType: "image/png"}}, StopReason: ai.ImagesStopReasonStop}
}

func imagesTestKeyAuth(name string) ai.ProviderAuth {
	return ai.ProviderAuth{APIKey: &ai.APIKeyAuth{Name: name, Resolve: func(_ context.Context, input ai.APIKeyAuthInput) (*ai.AuthResult, error) {
		if input.Credential != nil && input.Credential.Key != "" {
			return &ai.AuthResult{Auth: ai.ModelAuth{APIKey: input.Credential.Key}, Source: "stored"}, nil
		}
		return nil, nil
	}}}
}
