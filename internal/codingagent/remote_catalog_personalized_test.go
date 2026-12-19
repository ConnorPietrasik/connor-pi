package codingagent

// pi-mono ee409a85 packages/coding-agent/test/remote-catalog-provider.test.ts "personalized catalog provider", and the registry wiring of
// model-runtime.ts:create (withPersonalizedCatalog for provider "openrouter").

import (
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

func catalogImageModel() *ai.ImageModel {
	return &ai.ImageModel{ID: "image", Name: "image", API: ai.APIImagesOpenRouterChat, Provider: "test-provider", BaseURL: "https://example.test/v1", Input: []string{"text"}, Output: []string{"image"}}
}

func catalogAllModelIDs(t *testing.T, provider *ai.ModelsProvider) []string {
	t.Helper()
	models, err := provider.GetAllModels()
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, model := range models {
		ids = append(ids, model.ModelID())
	}
	return ids
}

func TestPersonalizedCatalogProviderKeepsTheSavedListAndSavesNothingWhenPersonalizationFails(t *testing.T) {
	// Saving the catalog without personalization would replace the key's list with every model.
	server := newCatalogServer(t, true, catalogResponse{status: http.StatusNotFound, body: "not found"})
	store := ai.NewInMemoryModelsStore()
	saved := ai.ModelsStoreEntry{Models: []ai.AnyModel{catalogStaticModel("allowed")}, CheckedAt: new(float64(1))}
	if err := store.Write(t.Context(), "test-provider", saved); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("user models request failed")
	provider := WithPersonalizedCatalog(catalogBuiltinProvider(), func([]ai.AnyModel, ai.RefreshModelsContext) ([]ai.AnyModel, error) { return nil, failure }, server.URL, nil)

	if err := refreshCatalogProvider(t, provider, store, refreshOverrides{}); !errors.Is(err, failure) {
		t.Fatalf("refresh error = %v, want %v", err, failure)
	}
	requireIDs(t, "models", catalogModelIDs(t, provider), []string{"allowed"})
	requireIDs(t, "saved models", storedCatalogIDs(t, store), []string{"allowed"})
	if entry, _ := store.Read(t.Context(), "test-provider"); entry == nil || entry.CheckedAt == nil || *entry.CheckedAt != 1 {
		t.Fatalf("saved entry = %+v, want checkedAt 1 untouched", entry)
	}
}

func TestPersonalizedCatalogProviderRestoresASavedListAsIsAndFallsBackToTheBuiltInModelsOnlyWhenItIsEmpty(t *testing.T) {
	provider := WithPersonalizedCatalog(catalogBuiltinProvider(), func([]ai.AnyModel, ai.RefreshModelsContext) ([]ai.AnyModel, error) {
		return nil, errors.New("not used offline")
	}, "", nil)
	store := ai.NewInMemoryModelsStore()
	offline := refreshOverrides{allowNetwork: new(false)}

	// pi versions before per-key lists stored the plain pi.dev catalog here, and saved an empty list after a missing pi.dev catalog or a failed first request.
	// Only such an entry can be empty.
	if err := store.Write(t.Context(), provider.ID, ai.ModelsStoreEntry{Models: []ai.AnyModel{}, CheckedAt: new(float64(1))}); err != nil {
		t.Fatal(err)
	}
	if err := refreshCatalogProvider(t, provider, store, offline); err != nil {
		t.Fatal(err)
	}
	requireIDs(t, "models of an empty saved list", catalogModelIDs(t, provider), []string{"static"})

	// A key that may use no chat models keeps its image models and shows no chat models.
	if err := store.Write(t.Context(), provider.ID, ai.ModelsStoreEntry{Models: []ai.AnyModel{catalogImageModel()}, CheckedAt: new(float64(1))}); err != nil {
		t.Fatal(err)
	}
	if err := refreshCatalogProvider(t, provider, store, offline); err != nil {
		t.Fatal(err)
	}
	requireIDs(t, "chat models of an image-only list", catalogModelIDs(t, provider), []string{})
	requireIDs(t, "all models of an image-only list", catalogAllModelIDs(t, provider), []string{"image"})
}

// withPersonalizedCatalog: the list personalize receives is the built-in models plus a pi.dev catalog newer than the bundled data, the result is saved without
// etag or Last-Modified, replaces the catalog, and the refresh interval and revalidation do not apply (every refresh requests the catalog and personalizes again).
func TestPersonalizedCatalogProviderPersonalizesTheBuiltInModelsPlusANewerPiDevCatalogOnEveryRefresh(t *testing.T) {
	newer := map[string]string{"last-modified": "Thu, 01 Jan 2099 00:00:00 GMT", "etag": `"v1"`}
	server := newCatalogServer(t, true, catalogJSONResponse(newer, map[string]any{"remote": catalogChatModel("remote")}))
	var received [][]string
	personalize := func(catalog []ai.AnyModel, _ ai.RefreshModelsContext) ([]ai.AnyModel, error) {
		ids := []string{}
		for _, model := range catalog {
			ids = append(ids, model.ModelID())
		}
		received = append(received, ids)
		return slices.DeleteFunc(slices.Clone(catalog), func(model ai.AnyModel) bool { return model.ModelID() == "static" }), nil
	}
	provider := WithPersonalizedCatalog(catalogBuiltinProvider(), personalize, server.URL, new(float64(1)))
	store := ai.NewInMemoryModelsStore()

	for range 2 {
		if err := refreshCatalogProvider(t, provider, store, refreshOverrides{}); err != nil {
			t.Fatal(err)
		}
	}
	if server.count() != 2 {
		t.Fatalf("catalog requests = %d, want one per refresh", server.count())
	}
	if got := server.request(1).header.Get("if-none-match"); got != "" {
		t.Fatalf("a personalized refresh revalidated with %q", got)
	}
	for _, ids := range received {
		requireIDs(t, "catalog given to personalize", ids, []string{"static", "remote"})
	}
	requireIDs(t, "models", catalogModelIDs(t, provider), []string{"remote"})
	requireIDs(t, "saved models", storedCatalogIDs(t, store), []string{"remote"})
	if entry, _ := store.Read(t.Context(), "test-provider"); entry == nil || entry.ETag != "" || entry.LastModified != nil || entry.CheckedAt == nil {
		t.Fatalf("saved entry = %+v, want only models and checkedAt", entry)
	}

	// A pi.dev catalog that is not newer than the bundled data is not offered to personalize; a catalog the server lacks (404, 501) is skipped, other failures reject.
	old := newCatalogServer(t, true, catalogJSONResponse(map[string]string{"last-modified": "Thu, 01 Jan 1970 00:00:00 GMT"}, map[string]any{"remote": catalogChatModel("remote")}))
	received = nil
	older := WithPersonalizedCatalog(catalogBuiltinProvider(), personalize, old.URL, new(float64(1e12)))
	if err := refreshCatalogProvider(t, older, ai.NewInMemoryModelsStore(), refreshOverrides{}); err != nil {
		t.Fatal(err)
	}
	requireIDs(t, "catalog given to personalize with an older pi.dev catalog", received[0], []string{"static"})
	for _, status := range []int{http.StatusNotFound, http.StatusNotImplemented} {
		missing := newCatalogServer(t, true, catalogResponse{status: status})
		received = nil
		if err := refreshCatalogProvider(t, WithPersonalizedCatalog(catalogBuiltinProvider(), personalize, missing.URL, nil), ai.NewInMemoryModelsStore(), refreshOverrides{}); err != nil {
			t.Fatalf("%d: %v", status, err)
		}
		requireIDs(t, "catalog given to personalize without a pi.dev catalog", received[0], []string{"static"})
	}
	broken := newCatalogServer(t, true, catalogResponse{status: http.StatusInternalServerError})
	if err := refreshCatalogProvider(t, WithPersonalizedCatalog(catalogBuiltinProvider(), personalize, broken.URL, nil), ai.NewInMemoryModelsStore(), refreshOverrides{}); err == nil || err.Error() != "Model catalog request failed for test-provider: 500" {
		t.Fatalf("a 500 from the catalog: %v", err)
	}
}

// Ports packages/coding-agent/test/remote-catalog-provider.test.ts (Pi a523974e31):
// saved OpenRouter image lists from pi 1.7.0 (openrouter-images) migrate to openrouter-chat-images
// unless the list already contains an openrouter-chat-images entry.
func TestWithPersonalizedCatalogMigratesSavedOpenRouterImageModels(t *testing.T) {
	t.Run("restores image models saved by pi 1.7.0 with the chat completions image API", func(t *testing.T) {
		store := ai.NewInMemoryModelsStore()
		provider := WithPersonalizedCatalog(catalogBuiltinProvider(), func([]ai.AnyModel, ai.RefreshModelsContext) ([]ai.AnyModel, error) {
			return nil, errors.New("not used offline")
		}, "", nil)
		oldImage := &ai.ImageModel{ID: "image", Name: "image", API: ai.APIImagesOpenRouter, Provider: "test-provider", BaseURL: "https://example.test/v1", Input: []string{"text"}, Output: []string{"image"}}
		if err := store.Write(t.Context(), provider.ID, ai.ModelsStoreEntry{Models: []ai.AnyModel{catalogStaticModel("allowed"), oldImage}, CheckedAt: new(float64(1))}); err != nil {
			t.Fatal(err)
		}
		if err := refreshCatalogProvider(t, provider, store, refreshOverrides{allowNetwork: new(false)}); err != nil {
			t.Fatal(err)
		}
		all, err := provider.GetAllModels()
		if err != nil {
			t.Fatal(err)
		}
		if len(all) != 2 {
			t.Fatalf("models = %d, want 2", len(all))
		}
		img, ok := all[1].(*ai.ImageModel)
		if !ok || img.API != ai.APIImagesOpenRouterChat {
			t.Fatalf("restored image = %#v, want api %q", all[1], ai.APIImagesOpenRouterChat)
		}
	})

	t.Run("restores a list saved after the rename unchanged, keeping openrouter-images for POST /images", func(t *testing.T) {
		store := ai.NewInMemoryModelsStore()
		provider := WithPersonalizedCatalog(catalogBuiltinProvider(), func([]ai.AnyModel, ai.RefreshModelsContext) ([]ai.AnyModel, error) {
			return nil, errors.New("not used offline")
		}, "", nil)
		chatImage := catalogImageModel()
		imagesEndpoint := &ai.ImageModel{ID: "images-endpoint", Name: "image", API: ai.APIImagesOpenRouter, Provider: "test-provider", BaseURL: "https://example.test/v1", Input: []string{"text"}, Output: []string{"image"}}
		if err := store.Write(t.Context(), provider.ID, ai.ModelsStoreEntry{Models: []ai.AnyModel{chatImage, imagesEndpoint}, CheckedAt: new(float64(1))}); err != nil {
			t.Fatal(err)
		}
		if err := refreshCatalogProvider(t, provider, store, refreshOverrides{allowNetwork: new(false)}); err != nil {
			t.Fatal(err)
		}
		all, err := provider.GetAllModels()
		if err != nil {
			t.Fatal(err)
		}
		if len(all) != 2 {
			t.Fatalf("models = %d, want 2", len(all))
		}
		first, ok1 := all[0].(*ai.ImageModel)
		second, ok2 := all[1].(*ai.ImageModel)
		if !ok1 || !ok2 || first.API != ai.APIImagesOpenRouterChat || second.API != ai.APIImagesOpenRouter {
			t.Fatalf("restored = %#v, %#v", all[0], all[1])
		}
	})

	t.Run("migrates a pre-rename remote catalog so it does not overwrite chat image models with openrouter-images", func(t *testing.T) {
		newer := map[string]string{"last-modified": "Thu, 01 Jan 2099 00:00:00 GMT"}
		oldImage := map[string]any{
			"type": "image", "id": "image", "name": "image", "api": "openrouter-images",
			"provider": "test-provider", "baseUrl": "https://example.test/v1",
			"input": []string{"text"}, "output": []string{"image"},
			"cost": map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0},
		}
		server := newCatalogServer(t, true, catalogJSONResponse(newer, map[string]any{"remote": catalogChatModel("remote"), "image": oldImage}))
		store := ai.NewInMemoryModelsStore()
		provider := WithPersonalizedCatalog(catalogBuiltinProvider(), func(catalog []ai.AnyModel, _ ai.RefreshModelsContext) ([]ai.AnyModel, error) {
			return catalog, nil
		}, server.URL, new(float64(1)))
		if err := refreshCatalogProvider(t, provider, store, refreshOverrides{}); err != nil {
			t.Fatal(err)
		}
		all, err := provider.GetAllModels()
		if err != nil {
			t.Fatal(err)
		}
		var found *ai.ImageModel
		for _, m := range all {
			if img, ok := m.(*ai.ImageModel); ok && img.ID == "image" {
				found = img
			}
		}
		if found == nil || found.API != ai.APIImagesOpenRouterChat {
			t.Fatalf("remote image = %#v, want api %q", found, ai.APIImagesOpenRouterChat)
		}
	})
}
