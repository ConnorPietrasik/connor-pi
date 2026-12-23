package ai

import "reflect"

// defaultOpenAICompletionsCompat is the compat every openai-completions
// provider starts from: the generic OpenAI-compatible shape. No provider id,
// base URL, or model id implies anything; a model's own compat (models.json
// or an extension) overlays these defaults field by field.
func defaultOpenAICompletionsCompat() OpenAICompat {
	return OpenAICompat{
		SupportsStore:                               new(true),
		SupportsDeveloperRole:                       new(false),
		SupportsReasoningEffort:                     new(true),
		SupportsUsageInStreaming:                    new(true),
		SupportsFinishReason:                        new(true),
		MaxTokensField:                              "max_completion_tokens",
		RequiresToolResultName:                      new(false),
		RequiresAssistantAfterToolResult:            new(false),
		RequiresNonNullAssistantContent:             new(false),
		RequiresToolsWithToolHistory:                new(false),
		RequiresThinkingAsText:                      new(false),
		RequiresReasoningContentOnAssistantMessages: new(false),
		ThinkingFormat:                              "openai",
		ZaiToolStream:                               new(false),
		SupportsThinkingTokenBudget:                 new(false),
		// OpenAI compatibility alone does not imply strict JSON-schema tool support.
		SupportsStrictMode:             new(false),
		SupportsOpenAIGrammarTools:     new(false),
		SupportsMidConvoSystemMessages: new(false),
		SupportsMidConvoToolAdditions:  new(false),
		CacheControlFormat:             "",
		SendSessionAffinityHeaders:     new(false),
		SessionAffinityFormat:          SessionAffinityOpenAI,
		SupportsLongCacheRetention:     new(true),
	}
}

// getOpenAICompletionsCompat is the default compat with each setting the
// model's own compat gives overlaid.
func getOpenAICompletionsCompat(model *OpenAICompat) *OpenAICompat {
	detected := defaultOpenAICompletionsCompat()
	if model == nil {
		return &detected
	}
	merged := reflect.ValueOf(&detected).Elem()
	overlay := reflect.ValueOf(*model)
	for i := range overlay.NumField() {
		if field := merged.Type().Field(i); field.IsExported() && !overlay.Field(i).IsZero() {
			merged.Field(i).Set(overlay.Field(i))
		}
	}
	// Deprecated alias: keep existing models.json files valid now that the
	// format it named uses the deepseek toggle.
	if detected.ThinkingFormat == "ant-ling" {
		detected.ThinkingFormat = "deepseek"
	}
	detected.objectOrder = model.objectOrder
	return &detected
}
