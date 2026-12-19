package codingagent

import (
	"reflect"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

var builtinChatCatalogSink []ai.GeneratedModel

// piListedModels is the part of models that Pi's catalog lists: it leaves out the OpenRouter routing variants PiG derives when it lists models (D199),
// which builtinChatCatalog leaves out and builtinChatCatalogListed adds.
func piListedModels(models []ai.GeneratedModel) []ai.GeneratedModel {
	listed := make([]ai.GeneratedModel, 0, len(models))
	for _, model := range models {
		if _, _, variant := ai.OpenRouterRoutingVariant(model.Provider, model.ID); !variant {
			listed = append(listed, model)
		}
	}
	return listed
}

// checkBuiltinChatCatalog compares builtinChatCatalog with ai.ListModels, less the routing variants it derives, for every provider and returns how many models they list.
func checkBuiltinChatCatalog(t *testing.T, stage string) int {
	t.Helper()
	listed := 0
	for _, id := range append(ai.ListProviders(), "no-such-provider") {
		want, got := piListedModels(ai.ListModels(id)), builtinChatCatalog(id)
		if len(want) != len(got) || (len(want) > 0 && !reflect.DeepEqual(want, got)) {
			t.Fatalf("%s: builtinChatCatalog(%q) = %d models, ai.ListModels = %d, or they differ", stage, id, len(got), len(want))
		}
		listed += len(got)
		if len(got) == 0 {
			continue
		}
		if cap(got) != len(got) {
			t.Fatalf("%s: builtinChatCatalog(%q) has capacity %d for %d models; an append would write into the shared list", stage, id, cap(got), len(got))
		}
		if again := builtinChatCatalog(id); &again[0] != &got[0] {
			t.Fatalf("%s: builtinChatCatalog(%q) copied the list", stage, id)
		}
	}
	if all := len(piListedModels(ai.ListModels(""))); listed != all || listed == 0 {
		t.Fatalf("%s: the providers list %d models, the catalog %d", stage, listed, all)
	}
	return listed
}

// windowOfGeneratedModels reports whether list is a window of ai.GeneratedModels rather than a copy.
func windowOfGeneratedModels(list []ai.GeneratedModel) bool {
	for i := range ai.GeneratedModels {
		if &ai.GeneratedModels[i] == &list[0] {
			return true
		}
	}
	return false
}

// providerOfAPI is the first bundled provider with a model on api.
func providerOfAPI(t *testing.T, api ai.API) string {
	t.Helper()
	for i := range ai.GeneratedModels {
		if ai.GeneratedModels[i].API == api {
			return ai.GeneratedModels[i].Provider
		}
	}
	t.Fatalf("no bundled model on %s", api)
	return ""
}

func catalogHasAPI(models []ai.GeneratedModel, api ai.API) bool {
	for i := range models {
		if models[i].API == api {
			return true
		}
	}
	return false
}

// A Piglet that strips an API (a build tag, or its strip list applied at startup) pays no allocation for a catalog lookup: the catalog compares the strip generation and does not copy the stripped IDs on every call.
func TestBuiltinChatCatalogDoesNotAllocateWhileAnAPIIsStripped(t *testing.T) {
	undo := pigstrip.Strip(pigstrip.ListAPIs, string(ai.APIOpenAICompletions))
	defer undo()
	builtinChatCatalogSink = builtinChatCatalog("anthropic")
	if allocs := testing.AllocsPerRun(20, func() { builtinChatCatalogSink = builtinChatCatalog("anthropic") }); allocs != 0 {
		t.Fatalf("builtinChatCatalog = %v allocations with an API stripped, want 0", allocs)
	}
}
