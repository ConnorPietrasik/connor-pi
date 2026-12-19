package codingagent

// D199 (docs/parity/divergences/D199.md): OpenRouter's :nitro and :floor routing variants follow every OpenRouter chat model of the current list, whether that
// list is the bundled catalog or the one a refresh (pig update --models) saved. The refreshed list replaces the bundled one, so the variants
// are derived from it where it is read, not from the bundled models alone.

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

func openRouterRefreshedModel(id string) *ai.Model {
	return &ai.Model{
		ID: id, DisplayName: "Refreshed " + id, Input: []string{"text"},
		ProviderMeta: ai.ProviderMetadata{ProviderID: "openrouter", API: "openai-completions", BaseURL: "https://openrouter.ai/api/v1"},
		Capabilities: ai.ModelCapabilities{ContextWindow: 1000, MaxOutputTokens: 100},
	}
}

func openRouterModelIDs(models []*ai.Model) []string {
	var ids []string
	for _, model := range models {
		if model.ProviderMeta.ProviderID == "openrouter" {
			ids = append(ids, model.ID)
		}
	}
	return ids
}

var refreshedOpenRouterIDs = []string{"vendor/refreshed", "vendor/refreshed:nitro", "vendor/refreshed:floor"}

// The refresh path: the provider fetches the catalog from the catalog server, personalizes it, saves it, and lists it in place of the bundled models.
func TestRefreshedOpenRouterProviderListsRoutingVariantsOfTheRefreshedList(t *testing.T) {
	server := newCatalogServer(t, true, catalogJSONResponse(map[string]string{"last-modified": "Thu, 01 Jan 2099 00:00:00 GMT"}, map[string]any{
		"vendor/refreshed": map[string]any{
			"id": "vendor/refreshed", "name": "Refreshed vendor/refreshed", "api": "openai-completions", "provider": "openrouter", "baseUrl": "https://openrouter.ai/api/v1",
			"reasoning": false, "input": []string{"text"}, "cost": map[string]any{"input": 1, "output": 2, "cacheRead": 0, "cacheWrite": 0}, "contextWindow": 1000, "maxTokens": 100,
		},
	}))
	keepRefreshed := func(catalog []ai.AnyModel, _ ai.RefreshModelsContext) ([]ai.AnyModel, error) {
		return slices.DeleteFunc(slices.Clone(catalog), func(model ai.AnyModel) bool { return model.ModelID() != "vendor/refreshed" }), nil
	}
	// This fork's catalog builds no provider, so the test supplies the base the refresh replaces.
	base := &ai.ModelsProvider{ID: openRouterProviderID, GetModels: func() ([]*ai.Model, error) { return nil, nil }}
	provider := WithPersonalizedCatalog(base, keepRefreshed, server.URL, nil)
	store := ai.NewInMemoryModelsStore()
	if err := refreshCatalogProvider(t, provider, store, refreshOverrides{}); err != nil {
		t.Fatal(err)
	}
	if server.count() != 1 {
		t.Fatalf("catalog requests = %d, want 1", server.count())
	}
	requireIDs(t, "chat models after the refresh", catalogModelIDs(t, provider), refreshedOpenRouterIDs)
	requireIDs(t, "all models after the refresh", catalogAllModelIDs(t, provider), refreshedOpenRouterIDs)
	// The saved list is the refreshed list as the catalog returned it: the variants are derived where it is read.
	saved, err := store.Read(t.Context(), openRouterProviderID)
	if err != nil || saved == nil || len(saved.Models) != 1 || saved.Models[0].ModelID() != "vendor/refreshed" {
		t.Fatalf("saved entry = %+v, %v; want only vendor/refreshed", saved, err)
	}
}
