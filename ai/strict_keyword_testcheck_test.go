package ai

// strictTestUnsupportedKeyword is the UnsupportedStrictSchemaKeywordCheck the
// strict-sampling tests drive the machinery with. It stood in for
// anthropicStrictUnsupportedKeyword, which went away with the Anthropic provider:
// the check is a parameter of resolveJSONSchemaStrictSampling, so any predicate
// exercises it, and these tests assert the error text and the key order rather
// than Anthropic's keyword list.
func strictTestUnsupportedKeyword(key string, _ any) bool {
	switch key {
	case "format", "additionalProperties", "$ref":
		return true
	}
	return false
}
