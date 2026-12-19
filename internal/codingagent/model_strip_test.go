package codingagent

import (
	"slices"
)

// stripResolverRuntime resolves against the registry's composed runtime models, as startup does.
type stripResolverRuntime struct{ registry *ModelRegistry }

func (rt stripResolverRuntime) GetModels(providerID string) []RuntimeModel {
	return slices.DeleteFunc(rt.registry.RuntimeModels(), func(model RuntimeModel) bool { return providerID != "" && model.Provider != providerID })
}

func (rt stripResolverRuntime) HasConfiguredAuth(providerID string) bool {
	return rt.registry.HasConfiguredAuth(providerID)
}
