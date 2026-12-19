package ai

import (
	"encoding/json"
	"testing"
)

// An empty signature is distinct from an omitted signature in upstream's ThinkingContent data contract.
// upstream: packages/ai/src/types.ts:370-373; packages/ai/src/api/anthropic-messages.ts:645.
func TestXiaomiThinkingSignatureJSONRoundTripUpstream(t *testing.T) {
	for _, encoded := range []string{
		`{"type":"thinking","thinking":"internal reasoning"}`,
		`{"type":"thinking","thinking":"internal reasoning","thinkingSignature":""}`,
		`{"type":"thinking","thinking":"internal reasoning","thinkingSignature":"signature"}`,
	} {
		t.Run(encoded, func(t *testing.T) {
			var content ThinkingContent
			if err := json.Unmarshal([]byte(encoded), &content); err != nil {
				t.Fatal(err)
			}
			actual, err := json.Marshal(content)
			if err != nil {
				t.Fatal(err)
			}
			assertShapeJSON(t, actual, encoded)
		})
	}
}
