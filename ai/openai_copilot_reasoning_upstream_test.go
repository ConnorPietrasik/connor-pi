package ai

// pi: packages/ai/test/openai-completions-tool-choice.test.ts
// pi: packages/ai/src/api/openai-completions.ts
// pi: packages/ai/catalog/providers/github-copilot.ts
//
// Pi 86918f9eeb (#12110, closes #12019): GitHub Copilot's chat-completions models send reasoning_effort (their catalog
// records say supportsReasoningEffort from models.dev's effort options, and so gain a thinkingLevelMap), and
// parseChunkUsage reads a top-level usage.reasoning_tokens when completion_tokens_details has none.

import (
	"encoding/json"
	"reflect"
	"testing"
)

// zzEffortFixture is a chat-completions model of a fixed fixture catalog: a hand-written record (id zz-fixture-..., never a models.dev id) that goes through
// the path a catalog record takes (GeneratedModel.ToModel and ToCapabilities), so the behaviour under test does not follow models.dev data. compat is the
// record's compat bag and levels its thinkingLevelMap; the shapes below are the ones Pi's catalog gives the models the tests are about.
func zzEffortFixture(provider, id string, compat *ModelCompat, levels ThinkingLevelMap) *Model {
	generated := GeneratedModel{ID: id, Provider: provider, DisplayName: "ZZ Fixture " + id, API: APIOpenAICompletions, BaseURL: "https://fixture.invalid/v1",
		Compat: compat, ThinkingLevelMap: levels, ContextWindow: 128000, MaxOutputTokens: 8192, Reasoning: levels != nil, Capabilities: []string{"text"}}
	model := generated.ToModel()
	model.Capabilities = generated.ToCapabilities()
	model.Capabilities.MaxThinking = thinkingMaxLevel(generated.Reasoning, generated.ThinkingLevelMap)
	model.ProviderMeta.API = APIOpenAICompletions
	return model
}

var (
	// zzCopilotEffortCompat is the compat of Pi's github-copilot chat-completions records that gained supportsReasoningEffort (Pi #12110).
	zzCopilotEffortCompat = func() *ModelCompat {
		return &ModelCompat{SupportsStrictMode: new(true), SupportsStore: new(false), SupportsDeveloperRole: new(false), SupportsReasoningEffort: new(true)}
	}
	// zzLowMediumHigh is the effort map of Pi's gemini-4-argon / gemini-3.8-flash records; zzLowHighMax the one of kimi-k3.
	zzLowMediumHigh = ThinkingLevelMap{ThinkingOff: nil, ThinkingMinimal: nil, ThinkingLow: new("low"), ThinkingMedium: new("medium"), ThinkingHigh: new("high"), ThinkingXHigh: nil, ThinkingMax: nil}
	zzLowHighMax    = ThinkingLevelMap{ThinkingOff: nil, ThinkingMinimal: nil, ThinkingLow: new("low"), ThinkingMedium: nil, ThinkingHigh: new("high"), ThinkingXHigh: nil, ThinkingMax: new("max")}
)

// copilotReasoningUsage is a chunk usage with Pi's counts (prompt 10, completion 40, no cache read), the nested details member and the
// top-level reasoning_tokens member as raw JSON; an empty string leaves the member out.
func copilotReasoningUsage(nested, top string) string {
	usage := `{"prompt_tokens":10,"completion_tokens":40,"prompt_tokens_details":{"cached_tokens":0}`
	if nested != "" {
		usage += `,"completion_tokens_details":` + nested
	}
	if top != "" {
		usage += `,"reasoning_tokens":` + top
	}
	return usage + "}"
}

var copilotReasoningUsageRows = []struct {
	name        string
	nested, top string
	reasoning   int
}{
	// openai-completions-tool-choice.test.ts:1771 "reads top-level reasoning_tokens when completion_tokens_details has none"
	{"top-level only (Pi #12019)", "", "30", 30},
	{"nested zero, top-level present", `{"reasoning_tokens":0}`, "30", 30},
	{"nested member missing, top-level present", `{}`, "30", 30},
	{"nested null, top-level present", `{"reasoning_tokens":null}`, "30", 30},
	{"details not an object, top-level present", `"x"`, "30", 30},
	{"both present: the nested count wins", `{"reasoning_tokens":21}`, "30", 21},
	{"nested present, top-level mistyped and unread", `{"reasoning_tokens":21}`, `"x"`, 21},
	{"nested only", `{"reasoning_tokens":21}`, "", 21},
	{"neither", "", "", 0},
	{"top-level zero", "", "0", 0},
	{"top-level null", "", "null", 0},
	{"top-level false", "", "false", 0},
	{"top-level empty string", "", `""`, 0},
}

func usageReasoning(usage *Usage) int {
	if usage == nil || usage.Reasoning == nil {
		return 0
	}
	return *usage.Reasoning
}

// The typed path alone: parseChunkUsage over the decoded usage, with a priced model.
func TestParseChunkUsageTopLevelReasoningTokens(t *testing.T) {
	cost := ModelCost{Input: 2, Output: 10, CacheRead: 0.1}
	parse := func(t *testing.T, text string) *Usage {
		t.Helper()
		var raw oaiUsage
		if err := json.Unmarshal([]byte(text), &raw); err != nil {
			t.Fatal(err)
		}
		return parseChunkUsage(&raw, cost, false)
	}
	for _, row := range []struct {
		name        string
		nested, top string
		reasoning   int
	}{
		{"top-level only (Pi #12019)", "", "30", 30},
		{"nested zero, top-level present", `{"reasoning_tokens":0}`, "30", 30},
		{"nested member missing, top-level present", `{}`, "30", 30},
		{"both present: the nested count wins", `{"reasoning_tokens":21}`, "30", 21},
		{"nested only", `{"reasoning_tokens":21}`, "", 21},
		{"neither", "", "", 0},
		{"top-level zero", "", "0", 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			usage := parse(t, copilotReasoningUsage(row.nested, row.top))
			if got := usageReasoning(usage); got != row.reasoning || usage.Input != 10 || usage.Output != 40 || usage.TotalTokens != 50 {
				t.Fatalf("usage=%+v, want reasoning %d, input 10, output 40, totalTokens 50", usage, row.reasoning)
			}
			plain := parse(t, copilotReasoningUsage(row.nested, ""))
			if !reflect.DeepEqual(usage.Cost, plain.Cost) || usage.Cost.Total == 0 {
				t.Fatalf("cost %+v, without the top-level count %+v: reasoning tokens are part of completion_tokens and have no cost of their own", usage.Cost, plain.Cost)
			}
		})
	}
}
