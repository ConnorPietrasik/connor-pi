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
