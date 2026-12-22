package codingagent

import "github.com/Pi-in-Go/PiG/ai"

func (r *ModelRegistry) simpleFallback(id string, fallback ai.ModelsStreamFunction) ai.ModelsStreamFunction {
	if fallback == nil {
		return nil
	}
	if simple := r.apiSimpleStreamFor(id); simple != nil {
		return simple
	}
	return fallback
}

// builtinBase is the built-in provider for id, or nil for a provider with no
// built-in model of any type. There is no remote catalog overlay: models
// come from the bundled catalog, models.json, or a registration.
func (r *ModelRegistry) builtinBase(id string, fallback ai.ModelsStreamFunction) *ai.ModelsProvider {
	base := builtinTypedBase(id, fallback)
	if base != nil && fallback != nil {
		base.StreamSimple = r.simpleFallback(id, fallback)
	}
	return base
}