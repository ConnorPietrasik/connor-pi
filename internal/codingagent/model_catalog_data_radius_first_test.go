package codingagent

import (
	"github.com/Pi-in-Go/PiG/ai"
	"slices"
)

// legacyProviderModelData is GetProviderModelData as it was before the Radius branch moved first: the bundled catalog (and a remote overlay) is built for every provider, and a Radius provider's models then replace it.
func legacyProviderModelData(r *ModelRegistry, id string) []*ai.Model {
	if plain, ok := r.plainGeneratedModels(id); ok {
		return plainModelData(plain)
	}
	if r.GetProvider(id) != nil {
		return r.GetNativeModels(id)
	}
	generatedModels := builtinChatCatalogListed(id)
	var baseline []*ai.Model
	if len(generatedModels) > 0 {
		baseline = make([]*ai.Model, 0, len(generatedModels))
	}
	for _, generated := range generatedModels {
		baseline = append(baseline, generated.ToModel())
	}
	// The remote catalog overlay adds models to, and replaces same-id models of, the bundled catalog (remote-catalog-provider.ts:getModels).
	// A personalized catalog (the user's own list) replaces the bundled one instead (remote-catalog-provider.ts:withPersonalizedCatalog getModels).
	if overlay := r.remoteOverlayModels(id); len(overlay) > 0 {
		chatOverlay := slices.DeleteFunc(overlay, func(model ai.AnyModel) bool { return !ai.IsModelType(model, ai.ModelTypeChat) })
		merged := mergeRemoteCatalogModels(ai.AnyModels(baseline), chatOverlay)
		if r.remoteOverlayReplaces(id) {
			// pig divergence (D199): the saved list replaces the bundled one, so OpenRouter's routing variants are derived from it, as they are from the bundled models.
			merged = ai.WithOpenRouterRoutingVariantModels(chatOverlay)
		}
		baseline = baseline[:0:0]
		for _, model := range merged {
			baseline = append(baseline, model.(*ai.Model))
		}
	}
	r.mu.RLock()
	radius := r.radiusProviderLocked(id)
	r.mu.RUnlock()
	if radius != nil {
		baseline = nil
		for _, model := range radius.GetModels() {
			baseline = append(baseline, nativeModelFromEntry(radiusModelEntry(model)))
		}
	}
	r.mu.RLock()
	dynamic, registered := r.dynamic[id]
	r.mu.RUnlock()
	var input *ProviderConfigInput
	compose := r.composeNativeProvider
	if registered {
		if r.NativeProvider(id) != nil {
			input, compose = new(carrierModelInput(id, dynamic)), r.composeCarrierProvider
		} else {
			input = new(providerModelInput(id, dynamic))
		}
	}
	provider, err := compose(&ai.ModelsProvider{ID: id, Name: id, GetModels: func() ([]*ai.Model, error) { return baseline, nil }}, input)
	if err != nil {
		return nil
	}
	models, err := provider.GetModels()
	if err != nil {
		return nil
	}
	return ai.OfferedModels(models)
}
