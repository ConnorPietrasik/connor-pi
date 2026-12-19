package ai

import (
	"testing"
)

// .upstream/v0.87.1/packages/ai/test/xai-responses.test.ts:116
func TestXAIResponsesExcludesRetiredAndRedundantModels(t *testing.T) {
	for _, id := range []string{"grok-3", "grok-3-fast", "grok-4.20-0309-non-reasoning", "grok-4.20-0309-reasoning", "grok-build-0.1", "grok-code-fast-1"} {
		if _, ok := LookupModelExact("xai/" + id); ok {
			t.Errorf("retired model %s in catalog", id)
		}
	}
}
