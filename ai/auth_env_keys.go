package ai

// Environment API-key discovery. Mirrors upstream packages/ai/src/env-api-keys.ts
// (findEnvKeys, getEnvApiKey). Provider env values resolve through
// getProviderEnvValue (provider_env.go).

import (
	"slices"
	"sync"
)

// Anthropic credential variables. Mirrors upstream ANTHROPIC_AUTH_TOKEN_ENV,
// ANTHROPIC_OAUTH_TOKEN_ENV, ANTHROPIC_API_KEY_ENV and the workload identity
// federation variables of packages/ai/src/env-api-keys.ts.
const (
	AnthropicAuthTokenEnv         = "ANTHROPIC_AUTH_TOKEN"
	AnthropicOAuthTokenEnv        = "ANTHROPIC_OAUTH_TOKEN"
	AnthropicAPIKeyEnv            = "ANTHROPIC_API_KEY"
	AnthropicFederationRuleIDEnv  = "ANTHROPIC_FEDERATION_RULE_ID"
	AnthropicOrganizationIDEnv    = "ANTHROPIC_ORGANIZATION_ID"
	AnthropicServiceAccountIDEnv  = "ANTHROPIC_SERVICE_ACCOUNT_ID"
	AnthropicIdentityTokenFileEnv = "ANTHROPIC_IDENTITY_TOKEN_FILE"
	AnthropicWorkspaceIDEnv       = "ANTHROPIC_WORKSPACE_ID"
)

// envAPIKeyVars mirrors the envMap of upstream getApiKeyEnvVars: each provider's
// variables in lookup order. github-copilot and anthropic are in getAPIKeyEnvVars, as upstream.
var envAPIKeyVars = sync.OnceValue(func() map[string][]string {
	return map[string][]string{
		"ant-ling": {"ANT_LING_API_KEY"},
		// Qwen Token Plan: the per-plan variable first, then the region variable both plans used to share.
		"qwen-token-plan":               {"QWEN_TOKEN_PLAN_TEAM_API_KEY", "QWEN_TOKEN_PLAN_API_KEY"},
		"qwen-token-plan-cn":            {"QWEN_TOKEN_PLAN_TEAM_CN_API_KEY", "QWEN_TOKEN_PLAN_CN_API_KEY"},
		"qwen-token-plan-individual":    {"QWEN_TOKEN_PLAN_INDIVIDUAL_API_KEY", "QWEN_TOKEN_PLAN_API_KEY"},
		"qwen-token-plan-individual-cn": {"QWEN_TOKEN_PLAN_INDIVIDUAL_CN_API_KEY", "QWEN_TOKEN_PLAN_CN_API_KEY"},
		"openai":                        {"OPENAI_API_KEY"},
		"nvidia":                        {"NVIDIA_API_KEY"},
		"deepseek":                      {"DEEPSEEK_API_KEY"},
		"google":                        {"GEMINI_API_KEY"},
		"groq":                          {"GROQ_API_KEY"},
		"cerebras":                      {"CEREBRAS_API_KEY"},
		"xai":                           {"XAI_API_KEY"},
		"typesafe":                      {"TYPESAFE_API_KEY"},
		"radius":                        {"RADIUS_API_KEY"},
		"openrouter":                    {"OPENROUTER_API_KEY"},
		"vercel-ai-gateway":             {"AI_GATEWAY_API_KEY"},
		"zai":                           {"ZAI_API_KEY"},
		"zai-coding-cn":                 {"ZAI_CODING_CN_API_KEY"},
		"mistral":                       {"MISTRAL_API_KEY"},
		"minimax":                       {"MINIMAX_API_KEY"},
		"minimax-cn":                    {"MINIMAX_CN_API_KEY"},
		"moonshotai":                    {"MOONSHOT_API_KEY"},
		"moonshotai-cn":                 {"MOONSHOT_API_KEY"},
		"huggingface":                   {"HF_TOKEN"},
		"fireworks":                     {"FIREWORKS_API_KEY"},
		"together":                      {"TOGETHER_API_KEY"},
		"baseten":                       {"BASETEN_API_KEY"},
		"opencode":                      {"OPENCODE_API_KEY"},
		"opencode-go":                   {"OPENCODE_API_KEY"},
		"kimi-coding":                   {"KIMI_API_KEY"},
		"meta":                          {"META_API_KEY"},
		"xiaomi":                        {"XIAOMI_API_KEY"},
		"xiaomi-token-plan-cn":          {"XIAOMI_TOKEN_PLAN_CN_API_KEY"},
		"xiaomi-token-plan-ams":         {"XIAOMI_TOKEN_PLAN_AMS_API_KEY"},
		"xiaomi-token-plan-sgp":         {"XIAOMI_TOKEN_PLAN_SGP_API_KEY"},
	}
})

func getAPIKeyEnvVars(provider string) []string {
	switch provider {
	case "github-copilot":
		// Generic GitHub tokens are not Copilot credentials.
		return []string{"COPILOT_GITHUB_TOKEN"}
	case "anthropic":
		// ANTHROPIC_AUTH_TOKEN participates in discovery and status, but
		// GetEnvAPIKey skips it: requests send it as Authorization: Bearer.
		return []string{AnthropicAuthTokenEnv, AnthropicOAuthTokenEnv, AnthropicAPIKeyEnv}
	}
	// pig divergence (D645): the table holds own entries, so a provider named like an Object.prototype member (constructor, toString, __proto__) has no environment key; Pi's `envMap[provider]` on a plain object finds the inherited member and findEnvKeys throws "TypeError: envVars.filter is not a function".
	return envAPIKeyVars()[provider]
}

// FindEnvKeys returns the configured environment variables that can provide
// an API key for provider, in lookup order, or nil. Ambient credential
// sources (AWS profiles and IAM, Google ADC) are not API keys and are not
// reported.
func FindEnvKeys(provider string, env map[string]string) []string {
	var found []string
	for _, envVar := range getAPIKeyEnvVars(provider) {
		if getProviderEnvValue(envVar, env) != "" {
			found = append(found, envVar)
		}
	}
	return found
}

// GetEnvAPIKey returns a provider's API key from its environment variables, or "".
func GetEnvAPIKey(provider string, env map[string]string) string {
	if envKeys := FindEnvKeys(provider, env); len(envKeys) > 0 {
		apiKeyEnv := envKeys[0]
		if provider == "anthropic" {
			index := slices.IndexFunc(envKeys, func(key string) bool { return key != AnthropicAuthTokenEnv })
			apiKeyEnv = ""
			if index >= 0 {
				apiKeyEnv = envKeys[index]
			}
		}
		if apiKeyEnv != "" {
			return getProviderEnvValue(apiKeyEnv, env)
		}
	}
	return ""
}
