package ai

import (
	"maps"
	"slices"
	"testing"
)

// upstream: packages/ai/src/image-models.ts:12-14,23-26,40-42: BuiltinImageProvider names exactly the catalog providers with at least one image model, getImageProviders lists those, and getImageModel(provider, id) reads the model by that provider.
func TestGetImageProvidersAreBuiltinImageProvidersWithModels(t *testing.T) {
	want := map[BuiltinImageProvider]bool{}
	for _, model := range GeneratedImageModels {
		want[BuiltinImageProvider(model.Provider)] = true
	}
	if len(want) == 0 {
		t.Skip("the image catalog holds no rows")
	}
	providers := GetImageProviders()
	for _, provider := range providers {
		named := provider
		models := GetImageModels(named)
		if len(models) == 0 {
			t.Errorf("%s listed as a built-in image provider without an image model", named)
		}
		for _, model := range models {
			got, ok := GetImageModel(named, model.ID)
			if !ok || got.Provider != string(named) {
				t.Errorf("GetImageModel(%s, %s) = %+v, %v", named, model.ID, got, ok)
			}
		}
		delete(want, named)
	}
	if len(want) != 0 {
		t.Errorf("catalog image providers missing from %v: %v", providers, slices.Sorted(maps.Keys(want)))
	}
	if len(GetImageModels("no-such-provider")) != 0 {
		t.Error("a provider outside the catalog must have no image models")
	}
}
