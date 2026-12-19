package coding

import (
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// model-registry.ts:210-218 registerProvider(provider) hands the Provider object to registerNativeProvider: a provider the runtime rejects
// (no id or getModels) is an error to the caller and registers nothing.
func TestModelRegistryRegisterProviderObjectReturnsTheRuntimesRejection(t *testing.T) {
	_, services := newAvailabilitySession(t)
	registry := services.Registry()
	before := len(services.ModelRuntime().GetProviders())
	if err := registry.RegisterProviderObject(&ai.ModelsProvider{}); err == nil {
		t.Fatal("a provider without an id or getModels was accepted")
	}
	if err := registry.RegisterProviderObject(nil); err == nil {
		t.Fatal("a nil provider was accepted")
	}
	if after := len(services.ModelRuntime().GetProviders()); after != before {
		t.Fatalf("a rejected provider changed the provider count from %d to %d", before, after)
	}
}
