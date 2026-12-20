package ai

// ProviderDisplayName returns providerID: this fork's catalog lists no
// provider, so every provider's display name is its id and models.json
// supplies any display name a provider wants.
func ProviderDisplayName(providerID string) string { return providerID }

// ProviderBaseURL returns "" : no built-in provider declares a base URL;
// models.json declares a provider's own.
func ProviderBaseURL(string) string { return "" }
