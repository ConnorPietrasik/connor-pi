package ai

import (
	"encoding/json"
	"testing"
	"time"
)

// upstream: packages/ai/test/xiaomi-token-plan-ams-anthropic-empty-signature-smoke.test.ts:8-21.
func xiaomiEmptySignatureModel() *Model {
	return &Model{ID: "mimo-v2.6-pro", DisplayName: "MiMo-V2.6-Pro Anthropic smoke", Input: []string{"text"}, ProviderMeta: ProviderMetadata{API: APIAnthropicMessages, ProviderID: "xiaomi-token-plan-ams", BaseURL: "https://token-plan-ams.xiaomimimo.com/anthropic", Reasoning: true, Compat: &ModelCompat{AllowEmptySignature: new(true)}}, Capabilities: ModelCapabilities{MaxThinking: ThinkingLevelHigh, ContextWindow: 1048576, MaxOutputTokens: 1024, InputCostPer1M: 1, OutputCostPer1M: 3, CacheReadCostPer1M: 0.2, CacheWriteCostPer1M: 0}}
}

// upstream: packages/ai/test/xiaomi-token-plan-ams-anthropic-empty-signature-smoke.test.ts:35-47.
func xiaomiEmptySignatureContext() Context {
	return Context{SystemPrompt: "You are concise. Follow the requested output format exactly.", Messages: []Message{UserMessage{Content: UserText("Think internally if you need to, then reply with exactly this text and nothing else: first-ok"), Timestamp: time.Now().UnixMilli()}}}
}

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
