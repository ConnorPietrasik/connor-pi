package codingagent

import (
	"strings"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

const unknownProvider = "unknown"

// ProviderAuthHelp points at the ways to give a provider an API key: a
// models.json provider, an environment variable, or an auth.json entry.
func ProviderAuthHelp() string {
	return "Set an API key for the provider in models.json, an environment variable, or auth.json."
}

func FormatNoModelsAvailableMessage() string {
	return strings.TrimSuffix("No models available. "+ProviderAuthHelp(), " ")
}

func FormatNoModelSelectedMessage() string {
	parts := []string{"No model selected."}
	if help := ProviderAuthHelp(); help != "" {
		parts = append(parts, help)
	}
	// pig additive (D92): a stripped /model is not suggested.
	if !pigstrip.Has(pigstrip.ListCommands, "/model") {
		parts = append(parts, "Then use /model to select a model.")
	}
	return strings.Join(parts, "\n\n")
}

func FormatNoAPIKeyFoundMessage(provider string) string {
	providerDisplay := provider
	if providerDisplay == "" || providerDisplay == unknownProvider {
		providerDisplay = "the selected model"
	}
	return strings.TrimSuffix("No API key found for "+providerDisplay+".\n\n"+ProviderAuthHelp(), "\n\n")
}
