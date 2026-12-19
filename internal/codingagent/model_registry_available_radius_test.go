package codingagent

import (
	"testing"
)

// A start with no Radius auth does not build the Radius catalog: its models are discarded unseen, so listing the available models costs less than reading that catalog.
func TestGetAvailableModelDataDoesNotBuildAnUnconfiguredRadiusCatalog(t *testing.T) {
	registry := NewModelRegistry(t.TempDir())
	registry.SetRuntimeAPIKey("xai", "key-xai")
	if registry.HasConfiguredAuth(RadiusProviderID) {
		t.Skip("the environment configures Radius auth")
	}
	radius := testing.AllocsPerRun(5, func() { registry.GetProviderModelData(RadiusProviderID) })
	available := testing.AllocsPerRun(5, func() { registry.GetAvailableModelData() })
	t.Logf("allocs: Radius catalog %.0f, available %.0f", radius, available)
	if available >= radius {
		t.Fatalf("GetAvailableModelData allocated %.0f, not fewer than the %.0f the unconfigured Radius catalog costs alone", available, radius)
	}
}
