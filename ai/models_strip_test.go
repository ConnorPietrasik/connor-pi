package ai

import ()

// strippedAPICatalogCases are the APIs this fork strips, with one catalog model
// each: the model an exact lookup must still find so that using it reports the
// strip. It matches ai.StrippableAPIs.
var strippedAPICatalogCases = []struct {
	api             API
	provider, model string
}{
	{APIAnthropicMessages, "anthropic", "claude-fable-5"},
	{APIGoogleGenerativeAI, "google", "deep-research-max-preview-04-2026"},
	{APIGoogleInteractions, "google-ai-ultra", "gemini-3.5-flash-lite"},
	{APIMistralConversations, "mistral", "codestral-2508"},
	{APIOpenAICodexResponses, "openai-codex", "gpt-5.6-luna"},
}

func chatModelIDs(models []AnyModel) []string {
	var ids []string
	for _, model := range models {
		ids = append(ids, model.ModelID())
	}
	return ids
}
