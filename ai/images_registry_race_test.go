package ai

import (
	"context"
	"sync"
	"testing"
)

// The image API registry is read and written by provider compositions, and compositions run concurrently, so registration and lookup must be safe together.
// Run with -race.
func TestImagesAPIProviderRegistryIsSafeForConcurrentUse(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 200 {
				RegisterImagesAPIProvider(ImagesAPIProvider{API: APIImagesPiImage, GenerateImages: func(ctx context.Context, model ImageModel, imagesCtx ImagesContext, options ProviderImagesOptions) AssistantImages {
					return AssistantImages{}
				}})
				if _, ok := GetImagesAPIProvider(APIImagesPiImage); !ok {
					t.Error("the registered image provider is not found")
				}
			}
		})
	}
	wg.Wait()
}
