package codingagent

// D199: the lists that identify models (RuntimeModels, GetAllModelDataSources) name OpenRouter's routing variants from the listing by
// identity (builtinChatCatalogListing) and build no variant. These tests hold them to the lists built from the entries themselves
// (builtinChatCatalogListed), for every model and every field a reader gets.

import (
	"context"
	"fmt"
	"github.com/Pi-in-Go/PiG/ai"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// eagerRuntimeModels is RuntimeModels built from the listed entries: every model of a bundled catalog read from the entry
// builtinChatCatalogListed holds for it, a routing variant included.
func eagerRuntimeModels(r *ModelRegistry) []RuntimeModel {
	var result []RuntimeModel
	for _, id := range r.modelProviderIDs() {
		if r.hasModelDataOverlay(id) {
			for _, model := range r.GetProviderModelData(id) {
				result = append(result, RuntimeModel{Provider: model.ProviderMeta.ProviderID, ID: model.ID, Name: model.DisplayName, Reasoning: model.ProviderMeta.Reasoning || model.Capabilities.MaxThinking != "", Headers: ai.ProviderHeadersFromStrings(model.ProviderMeta.Headers)})
			}
			continue
		}
		for _, model := range builtinChatCatalogListed(id) {
			result = append(result, RuntimeModel{Provider: model.Provider, ID: model.ID, Name: model.DisplayName, Reasoning: model.Reasoning, Headers: ai.ProviderHeadersFromStrings(model.Headers)})
		}
	}
	return result
}

func requireSameRuntimeModels(t *testing.T, shape string, got, want []RuntimeModel) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d models, want %d", shape, len(got), len(want))
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.Provider != w.Provider || g.ID != w.ID || g.Name != w.Name || g.Reasoning != w.Reasoning || !reflect.DeepEqual(g.Headers, w.Headers) || (g.NativeModel == nil) != (w.NativeModel == nil) {
			t.Fatalf("%s: model %d = {%s %s %q reasoning=%t headers=%v}, want {%s %s %q reasoning=%t headers=%v}", shape, i, g.Provider, g.ID, g.Name, g.Reasoning, g.Headers, w.Provider, w.ID, w.Name, w.Reasoning, w.Headers)
		}
	}
}

// registryShapes are the catalogs a registry composes: the bundled catalogs alone; models.json with a custom OpenAI-compatible provider whose
// ids look like routing variants, and with an override that makes OpenRouter's catalog a composed one; a saved OpenRouter list in place of the
// bundled one; and the bundled catalogs with an API stripped, which thins OpenRouter's list.
func registryShapes(t *testing.T) map[string]*ModelRegistry {
	t.Helper()
	shapes := map[string]*ModelRegistry{}
	plain := NewModelRegistry(t.TempDir())
	t.Cleanup(plain.CloseModelTasks)
	shapes["bundled"] = plain

	custom := t.TempDir()
	config := `{"providers":{
		"custom-gateway":{"baseUrl":"http://127.0.0.1:9/v1","api":"openai-completions","apiKey":"k","models":[{"id":"vendor/model:nitro","name":"Looks like a variant"},{"id":"vendor/model"},{"id":"openai/gpt-4o:floor"}]},
		"openai":{"modelOverrides":{"gpt-4o":{"name":"Renamed 4o"}}}}}`
	if err := os.WriteFile(filepath.Join(custom, "models.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	withCustom := NewModelRegistry(custom)
	t.Cleanup(withCustom.CloseModelTasks)
	shapes["custom provider"] = withCustom

	overridden := t.TempDir()
	if err := os.WriteFile(filepath.Join(overridden, "models.json"), []byte(`{"providers":{"openrouter":{"modelOverrides":{"openai/gpt-4o":{"name":"Overridden 4o"}}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	withOverride := NewModelRegistry(overridden)
	t.Cleanup(withOverride.CloseModelTasks)
	shapes["composed OpenRouter"] = withOverride

	saved := t.TempDir()
	store := ai.NewFileModelsStore(filepath.Join(saved, "models-store.json"))
	if err := store.Write(context.Background(), openRouterProviderID, ai.ModelsStoreEntry{Models: []ai.AnyModel{openRouterRefreshedModel("vendor/refreshed"), openRouterRefreshedModel("vendor/other")}, CheckedAt: new(float64(1))}); err != nil {
		t.Fatal(err)
	}
	refreshed := NewModelRegistry(saved)
	t.Cleanup(refreshed.CloseModelTasks)
	refreshed.SetModelsStore(store)
	if result := refreshed.RefreshCatalogs(context.Background(), CatalogRefreshOptions{AllowNetwork: false, Providers: []string{openRouterProviderID}}); len(result.Errors) != 0 || result.Aborted {
		t.Fatalf("restore = %+v", result)
	}
	shapes["saved OpenRouter list"] = refreshed
	return shapes
}

type fixedResolverRuntime struct {
	models []RuntimeModel
	usable map[string]bool
}

func (r fixedResolverRuntime) GetModels(string) []RuntimeModel {
	return append([]RuntimeModel(nil), r.models...)
}
func (r fixedResolverRuntime) HasConfiguredAuth(provider string) bool { return r.usable[provider] }

func renderCliResult(result ResolveCliModelResult) string {
	if result.Error != "" {
		return "error: " + result.Error
	}
	if result.Model == nil {
		return "no model"
	}
	return fmt.Sprintf("%s/%s (%s) reasoning=%t thinking=%s warning=%s", result.Model.Provider, result.Model.ID, result.Model.Name, result.Model.Reasoning, result.ThinkingLevel, result.Warning)
}
