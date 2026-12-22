package codingagent

import "github.com/Pi-in-Go/PiG/ai"

// isUnknownModel includes the nil model used by PiG for Pi's initial unknown/unknown/unknown sentinel.
func isUnknownModel(model *ai.Model) bool {
	return model == nil || (model.ID == "unknown" && model.ProviderMeta.ProviderID == "unknown" && model.ProviderMeta.API == "unknown")
}

// invalidatePostLoginSelection invalidates pending authentication selection when an owner-loop model or Session command starts, including commands that retain the same model pointer.
func (m *InteractiveMode) invalidatePostLoginSelection() { m.modelSelectionGeneration++ }
