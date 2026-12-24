package ai

import "testing"

// packages/ai/src/utils/overflow.ts:37-63 (OVERFLOW_PATTERNS), :151-169 (isContextOverflow cases 2 and 3).
func TestOverflowPatternsEachMatchTheirProviderMessage(t *testing.T) {
	samples := overflowPatternSamples()
	patterns := GetOverflowPatterns()
	if len(patterns) != len(samples) {
		t.Fatalf("%d patterns, %d samples", len(patterns), len(samples))
	}
	for i, sample := range samples {
		if !patterns[i].MatchString(sample) {
			t.Errorf("pattern %d %q does not match %q", i, patterns[i], sample)
		}
		message := AssistantMessage{Provider: "p", StopReason: StopReasonError, ErrorMessage: sample}
		if !IsContextOverflow(message, 0) {
			t.Errorf("IsContextOverflow(%q) = false", sample)
		}
		// Case 1 needs stopReason "error" and a message; a success with the same text is not an overflow.
		message.StopReason = StopReasonStop
		if IsContextOverflow(message, 0) {
			t.Errorf("a stopped message with %q must not overflow", sample)
		}
	}
	// :43 the same holds between "maximum context length" and the parenthesized limit.
	message := AssistantMessage{Provider: "p", StopReason: StopReasonError, ErrorMessage: "exceeds model's maximum context length\u00a0(262144)"}
	if !IsContextOverflow(message, 0) {
		t.Error("parenthesized maximum context length must accept JavaScript whitespace")
	}
	// getOverflowPatterns returns a copy.
	patterns[0] = nil
	if GetOverflowPatterns()[0] == nil {
		t.Error("GetOverflowPatterns exposes the internal slice")
	}
}

func TestOverflowUsageBoundaries(t *testing.T) {
	// :151-157 silent overflow needs input+cacheRead strictly above the window.
	stop := AssistantMessage{StopReason: StopReasonStop, Usage: Usage{Input: 100, CacheRead: 28}}
	if IsContextOverflow(stop, 128) {
		t.Error("input+cacheRead equal to the window is not overflow")
	}
	stop.Usage.CacheRead = 29
	if !IsContextOverflow(stop, 128) {
		t.Error("input+cacheRead above the window is overflow")
	}
	// :159-168 a length stop needs zero output and at least 99% of the window.
	length := AssistantMessage{StopReason: StopReasonLength, Usage: Usage{Input: 990}}
	if !IsContextOverflow(length, 1000) {
		t.Error("99% of the window with no output is overflow")
	}
	length.Usage.Input = 989
	if IsContextOverflow(length, 1000) {
		t.Error("below 99% of the window is not overflow")
	}
	length.Usage.Input, length.Usage.Output = 1000, 1
	if IsContextOverflow(length, 1000) {
		t.Error("a length stop with output is not overflow")
	}
	// A non-overflow pattern wins over an overflow pattern in the same message (:141-149).
	for _, text := range []string{"rate limit: too many tokens", "Too many requests: too many tokens", "Throttling error: too many tokens", "Service unavailable: too many tokens"} {
		if IsContextOverflow(AssistantMessage{Provider: "p", StopReason: StopReasonError, ErrorMessage: text}, 0) {
			t.Errorf("%q must not be an overflow", text)
		}
	}
	if !IsContextOverflow(AssistantMessage{Provider: "p", StopReason: StopReasonError, ErrorMessage: "wrapped Throttling error: too many tokens"}, 0) {
		t.Error("the Bedrock prefix exclusion is anchored to the start of the message")
	}
}

// overflowPatternSamples has one provider message per OVERFLOW_PATTERNS entry, in pattern order.
func overflowPatternSamples() []string {
	return []string{
		"prompt is too long: 213462 tokens > 200000 maximum",
		`413 {"error":{"type":"request_too_large","message":"Request exceeds the maximum size"}}`,
		"Upstream request failed: [invalid_request_error] decoded body exceeds 50331648 bytes",
		"Your input exceeds the context window of this model",
		"Requested token count exceeds the model's maximum context length of 131,072 tokens",
		"litellm.BadRequestError: litellm._pre_call_checks: Context Window exceeded for given call.", // Pi 36ae26b4: LiteLLM pre-call check
		"the request exceeds the available context size, try increasing it",
		"tokens to keep from the initial prompt is greater than the context length",
		"invalid params, context window exceeds limit",
		"Your request exceeded model token limit: 5 (requested: 6)",
		"Prompt has 5 tokens, but the configured context size is 4 tokens",
		"prompt too long; exceeded context length by 5 tokens",
		"context_length_exceeded",
		"too many tokens",
		"token limit exceeded",
		`github-copilot API error (413): {"message":"failed to parse request","code":""}`, // Pi 73f8de80: HTTP 413 request-size overflow
	}
}
