package ai

import "sync"

// builtinProviderNames and builtinProviderBaseURLs mirror the `name` and `baseUrl` fields of the built-in providers
// (interactive-mode.ts:getLoginProviderOptions reads name; bug reports and provider composition read baseUrl).
// This fork's catalog lists no provider, so both are empty: ProviderDisplayName falls back to the provider id and
// ProviderBaseURL to "", which is what a provider the catalog does not list already got. A models.json provider
// declares its own name and base URL.

var builtinProviderNames = sync.OnceValue(func() map[string]string { return map[string]string{} })

// ProviderDisplayName returns the upstream provider.name for a built-in
// provider, or providerID when the provider is not in the catalog.
func ProviderDisplayName(providerID string) string {
	if name, ok := builtinProviderNames()[providerID]; ok {
		return name
	}
	return providerID
}

// ProviderBaseURL returns the upstream provider.baseUrl of a built-in provider, or "" when the provider declares none.
func ProviderBaseURL(providerID string) string { return builtinProviderBaseURLs()[providerID] }

var builtinProviderBaseURLs = sync.OnceValue(func() map[string]string { return map[string]string{} })
