package ai

import (
	"regexp"

	"github.com/Pi-in-Go/PiG/internal/lazyregexp"
)

// jsSpaceClass is the JavaScript \s class; Go's \s is ASCII-only and lacks \v and the Unicode spaces.
const jsSpaceClass = `[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`

// overflowPatterns detect context overflow errors by their wording. The
// patterns are generic phrasings or those of local OpenAI-compatible
// servers; a vendor-specific wording is not matched.
var overflowPatterns = []*lazyregexp.Regexp{
	lazyregexp.NewJSIgnoreCase(`prompt (?:is )?too long`),
	lazyregexp.NewJSIgnoreCase(`(?:^|[^a-z0-9_])request_too_large(?:[^a-z0-9_]|$)`), // request byte-size error code, not a longer identifier
	lazyregexp.NewJSIgnoreCase(`decoded body exceeds \d+ bytes`),                    // request byte-size limit, sent as HTTP 400
	lazyregexp.NewJSIgnoreCase(`exceeds the context window`),
	lazyregexp.NewJSIgnoreCase(`exceeds (?:the )?(?:model'?s )?maximum context length(?: of [\d,]+ tokens?|` + jsSpaceClass + `*\([\d,]+\))`), // OpenAI-compatible proxies (LiteLLM)
	lazyregexp.NewJSIgnoreCase(`context window exceeded`),                                                                                     // LiteLLM pre-call check (ContextWindowExceededError)
	lazyregexp.NewJSIgnoreCase(`exceeds the available context size`),                                                                          // llama.cpp server
	lazyregexp.NewJSIgnoreCase(`greater than the context length`),                                                                             // LM Studio
	lazyregexp.NewJSIgnoreCase(`context window exceeds limit`),
	lazyregexp.NewJSIgnoreCase(`exceeded model token limit`),
	lazyregexp.NewJSIgnoreCase(`prompt has [\d,]+ tokens?, but the configured context size is [\d,]+ tokens?`), // DS4 server
	lazyregexp.NewJSIgnoreCase(`prompt too long; exceeded (?:max )?context length`),                            // Ollama explicit overflow error
	lazyregexp.NewJSIgnoreCase(`context[_ ]length[_ ]exceeded`),                                                // Generic fallback
	lazyregexp.NewJSIgnoreCase(`too many tokens`),                                                              // Generic fallback
	lazyregexp.NewJSIgnoreCase(`token limit exceeded`),                                                         // Generic fallback
	// HTTP 413 means request-size overflow regardless of provider or body text. Match raw SDK errors and
	// formatProviderError's prefix, not a status mentioned in the body.
	lazyregexp.NewJSIgnoreCase(`^(?:[\w -]+ API error \(413\):|413(?:` + jsSpaceClass + `|:|$))`),
}

// nonOverflowPatterns exclude rate limiting and server errors that also match
// an overflow pattern, such as a "ThrottlingException: Too many tokens"
// throttling error. Mirrors upstream NON_OVERFLOW_PATTERNS.
var nonOverflowPatterns = []*lazyregexp.Regexp{
	lazyregexp.NewJSIgnoreCase(`^(Throttling error|Service unavailable):`), // throttling non-overflow errors
	lazyregexp.NewJSIgnoreCase(`rate limit`),                               // Generic rate limiting
	lazyregexp.NewJSIgnoreCase(`too many requests`),                        // Generic HTTP 429 style
}

func matchesAny(patterns []*lazyregexp.Regexp, text string) bool {
	for _, pattern := range patterns {
		if pattern.MatchString(text) {
			return true
		}
	}
	return false
}

// IsContextOverflow reports whether an assistant message represents a context
// overflow: an error whose message matches a provider overflow pattern, a
// successful response whose input exceeds contextWindow, or a length stop
// with no output that filled the context window. contextWindow 0 disables
// the usage-based cases. Mirrors upstream isContextOverflow.
func IsContextOverflow(message AssistantMessage, contextWindow int) bool {
	if message.StopReason == StopReasonError && message.ErrorMessage != "" && !matchesAny(nonOverflowPatterns, message.ErrorMessage) {
		if matchesAny(overflowPatterns, message.ErrorMessage) {
			return true
		}
	}
	inputTokens := message.Usage.Input + message.Usage.CacheRead
	if contextWindow != 0 && message.StopReason == StopReasonStop && inputTokens > contextWindow {
		return true
	}
	return contextWindow != 0 && message.StopReason == StopReasonLength && message.Usage.Output == 0 &&
		float64(inputTokens) >= float64(contextWindow)*0.99
}

// IsRecoverableLength reports whether a length stop ended below the intended
// output limit. desiredMaxOutput must be the limit before any context-based
// clamping. Mirrors upstream isRecoverableLength.
func IsRecoverableLength(message AssistantMessage, desiredMaxOutput int) bool {
	return message.StopReason == StopReasonLength && desiredMaxOutput > 0 && message.Usage.Output < desiredMaxOutput
}

// GetOverflowPatterns returns a copy of the overflow patterns. Mirrors
// upstream getOverflowPatterns.
func GetOverflowPatterns() []*regexp.Regexp {
	patterns := make([]*regexp.Regexp, len(overflowPatterns))
	for i, pattern := range overflowPatterns {
		patterns[i] = pattern.Regexp()
	}
	return patterns
}
