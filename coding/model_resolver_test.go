package coding

import (
	"testing"
)

// Ports packages/coding-agent/test/model-resolver.test.ts (v1.1.0) through the public entry points over a real ModelRuntime: the "resolveModelScopeWithDiagnostics" cases (:224) and the "resolveCliModel" cases (:321).

func resolverRuntimeFixture(t *testing.T, providers ...string) *ModelRuntime {
	t.Helper()
	services := newTestServices(t)
	for _, provider := range providers {
		services.Registry().SetRuntimeAPIKey(provider, "test-key")
	}
	return services.ModelRuntime()
}

func scopedModelIDs(result ResolveModelScopeResult) []string {
	ids := make([]string, 0, len(result.ScopedModels))
	for _, scoped := range result.ScopedModels {
		ids = append(ids, scoped.Model.ID)
	}
	return ids
}
