package ai

import (
	"context"
	"testing"
)

func BenchmarkModelsGenerateImagesAuthDispatch(b *testing.B) {
	models := CreateModels()
	provider := typedTestProvider(typedProviderInput{id: "p1"})
	provider.Auth.APIKey.Resolve = func(context.Context, APIKeyAuthInput) (*AuthResult, error) {
		return &AuthResult{Auth: ModelAuth{APIKey: "resolved", Headers: ProviderHeaders{"X-Provider": new("value")}}, Env: map[string]string{"PROVIDER": "value"}}, nil
	}
	models.SetProvider(provider)
	model := imageModelOf(b, models, "p1", "model-a")
	request := ImagesContext{Input: []ContentBlock{TextContent{Text: "a red circle"}}}
	options := ModelsImagesOptions{Headers: ProviderHeaders{"X-Request": new("request")}, Env: map[string]string{"REQUEST": "request"}}
	b.ReportAllocs()
	for b.Loop() {
		result := models.GenerateImages(b.Context(), model, request, options)
		if result.StopReason != ImagesStopReasonStop {
			b.Fatal(result.ErrorMessage)
		}
	}
}
