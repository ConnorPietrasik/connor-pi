package ai

// Environment API-key discovery. A provider's key comes from the environment
// variable derived from its id (openai -> OPENAI_API_KEY, my-local ->
// MY_LOCAL_API_KEY), or from models.json / auth.json. Provider env values
// resolve through getProviderEnvValue (provider_env.go).

import (
	"strings"
)

// apiKeyEnvVar derives the environment variable that carries provider's API
// key: the id upper-cased, every non-alphanumeric run folded to one
// underscore, with _API_KEY appended.
func apiKeyEnvVar(provider string) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToUpper(provider) {
		switch {
		case r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			lastUnderscore = false
		case !lastUnderscore:
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_") + "_API_KEY"
}

// getAPIKeyEnvVars returns the environment variables that can provide
// provider's API key, in lookup order.
func getAPIKeyEnvVars(provider string) []string {
	if provider == "" {
		return nil
	}
	return []string{apiKeyEnvVar(provider)}
}

// FindEnvKeys returns the configured environment variables that can provide
// an API key for provider, in lookup order, or nil.
func FindEnvKeys(provider string, env map[string]string) []string {
	for _, envVar := range getAPIKeyEnvVars(provider) {
		if getProviderEnvValue(envVar, env) != "" {
			return []string{envVar}
		}
	}
	return nil
}

// GetEnvAPIKey returns a provider's API key from its environment variables, or "".
func GetEnvAPIKey(provider string, env map[string]string) string {
	if keys := FindEnvKeys(provider, env); len(keys) > 0 {
		return getProviderEnvValue(keys[0], env)
	}
	return ""
}