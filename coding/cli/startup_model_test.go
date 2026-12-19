package cli

// pi: packages/coding-agent/src/core/model-resolver.ts

import (
	"context"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"os"
	"slices"
	"strings"
	"testing"
)

// Upstream model-resolver.test.ts mock models.
var (
	resolverMockModels = []codingagent.RuntimeModel{
		{Provider: "anthropic", ID: "claude-sonnet-4-6", Name: "Claude Sonnet 4.5"},
		{Provider: "openai", ID: "gpt-4o", Name: "GPT-4o"},
	}
	resolverMockOpenRouterModels = []codingagent.RuntimeModel{
		{Provider: "openrouter", ID: "qwen/qwen3-coder:exacto", Name: "Qwen3 Coder Exacto"},
		{Provider: "openrouter", ID: "openai/gpt-4o:extended", Name: "GPT-4o Extended"},
	}
	resolverAllModels = append(slices.Clone(resolverMockModels), resolverMockOpenRouterModels...)
)

func mockStartupRuntime(models []codingagent.RuntimeModel, authenticated ...string) *startupModelRuntime {
	return newStartupModelRuntime(models, func(provider string) bool { return slices.Contains(authenticated, provider) })
}

func scopedRefs(scoped []ScopedModel) []string {
	refs := make([]string, 0, len(scoped))
	for _, entry := range scoped {
		refs = append(refs, modelRef(entry.Model)+":"+entry.ThinkingLevel)
	}
	return refs
}

// Ports upstream model-resolver.test.ts resolveModelScopeWithDiagnostics.
func TestResolveModelScopeFromModelsMatchesUpstream(t *testing.T) {
	bracketed := codingagent.RuntimeModel{Provider: "custom", ID: "bracketed-model[1m]", Name: "Bracketed Model"}
	for _, tc := range []struct {
		name     string
		patterns []string
		models   []codingagent.RuntimeModel
		want     []string
		warnings []string
	}{
		{
			name:     "returns scoped models and structured diagnostics",
			patterns: []string{"sonnet:high", "gpt-4o:invalid", "missing"},
			models:   resolverAllModels,
			want:     []string{"anthropic/claude-sonnet-4-6:high", "openai/gpt-4o:"},
			warnings: []string{
				`Invalid thinking level "invalid" in pattern "gpt-4o:invalid". Using default instead.`,
				`No models match pattern "missing"`,
			},
		},
		{
			name:     "resolves bracketed model ids as exact references before glob matching",
			patterns: []string{"custom/bracketed-model[1m]"},
			models:   append(slices.Clone(resolverAllModels), bracketed),
			want:     []string{"custom/bracketed-model[1m]:"},
		},
		{
			name:     "resolves bracketed model ids with thinking levels as exact references",
			patterns: []string{"custom/bracketed-model[1m]:high"},
			models:   append(slices.Clone(resolverAllModels), bracketed),
			want:     []string{"custom/bracketed-model[1m]:high"},
		},
		{
			name:     "glob matches provider/id or bare id and applies the thinking suffix",
			patterns: []string{"*gpt-4o*:low", "anthropic/*"},
			models:   resolverAllModels,
			want:     []string{"openai/gpt-4o:low", "anthropic/claude-sonnet-4-6:"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scoped, warnings := resolveModelScopeFromModels(tc.patterns, tc.models)
			if got := scopedRefs(scoped); !slices.Equal(got, tc.want) {
				t.Fatalf("scoped = %q, want %q", got, tc.want)
			}
			if !slices.Equal(warnings, tc.warnings) {
				t.Fatalf("warnings = %q, want %q", warnings, tc.warnings)
			}
		})
	}
}

// Ports upstream model-resolver.test.ts resolveCliModel cases over the
// runtime startup model selection reads.
func TestResolveCliModelMatchesUpstream(t *testing.T) {
	for _, tc := range []struct {
		name          string
		provider      string
		model         string
		models        []codingagent.RuntimeModel
		authenticated []string
		want          string
		thinking      string
		errContains   string
	}{
		{name: "does not strip an invalid suffix as a thinking level", provider: "openai", model: "gpt-4o:extended", models: resolverAllModels, want: "openai/gpt-4o:extended"},
		{name: "allows custom ids for explicit providers without double prefixing", provider: "openrouter", model: "openrouter/openai/ghost-model", models: resolverAllModels, want: "openrouter/openai/ghost-model"},
		{name: "returns a clear error when there are no models", provider: "openai", model: "gpt-4o", errContains: "No models available"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := ResolveCliModel(tc.provider, tc.model, "", false, mockStartupRuntime(tc.models, tc.authenticated...))
			if tc.errContains != "" {
				if result.Model != nil || !strings.Contains(result.Error, tc.errContains) {
					t.Fatalf("result = %+v, want error containing %q", result, tc.errContains)
				}
				return
			}
			if result.Error != "" || result.Model == nil {
				t.Fatalf("result = %+v, want %s", result, tc.want)
			}
			if got := modelRef(*result.Model); got != tc.want || string(result.ThinkingLevel) != tc.thinking {
				t.Fatalf("model = %s:%s, want %s:%s", got, result.ThinkingLevel, tc.want, tc.thinking)
			}
		})
	}
}

// Ports upstream model-resolver.test.ts findInitialModel cases.
func TestFindInitialModelMatchesUpstream(t *testing.T) {
	gatewayOpus := codingagent.RuntimeModel{Provider: "vercel-ai-gateway", ID: "anthropic/claude-opus-4-6"}
	savedDeepSeek := codingagent.RuntimeModel{Provider: "deepseek", ID: "deepseek-v4-flash"}
	localDeepSeek := codingagent.RuntimeModel{Provider: "spark-two", ID: "deepseek-v4-flash"}
	// anthropic is no longer a default provider of this fork, so the ordering case walks to xai instead.
	xaiDefault := codingagent.RuntimeModel{Provider: "xai", ID: "grok-4.7"}
	openAIDefault := codingagent.RuntimeModel{Provider: "openai", ID: codingagent.DefaultModelPerProvider()["openai"]}
	for _, tc := range []struct {
		name            string
		models          []codingagent.RuntimeModel
		authenticated   []string
		defaultProvider string
		defaultModel    string
		want            string
	}{
		{name: "selects the ai-gateway default when available", models: []codingagent.RuntimeModel{gatewayOpus}, authenticated: []string{"vercel-ai-gateway"}, want: "vercel-ai-gateway/anthropic/claude-opus-4-6"},
		{name: "ignores an unauthenticated saved default", models: []codingagent.RuntimeModel{savedDeepSeek, localDeepSeek}, authenticated: []string{"spark-two"}, defaultProvider: "deepseek", defaultModel: "deepseek-v4-flash", want: "spark-two/deepseek-v4-flash"},
		{name: "uses an authenticated saved default", models: []codingagent.RuntimeModel{openAIDefault, savedDeepSeek}, authenticated: []string{"deepseek", "openai"}, defaultProvider: "deepseek", defaultModel: "deepseek-v4-flash", want: "deepseek/deepseek-v4-flash"},
		{name: "walks known provider defaults in declaration order", models: []codingagent.RuntimeModel{localDeepSeek, openAIDefault, xaiDefault}, authenticated: []string{"spark-two", "xai"}, want: "xai/grok-4.7"},
		{name: "falls back to the first available model", models: []codingagent.RuntimeModel{savedDeepSeek, localDeepSeek}, authenticated: []string{"spark-two"}, want: "spark-two/deepseek-v4-flash"},
		{name: "no available model", models: []codingagent.RuntimeModel{savedDeepSeek}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := findInitialModel(mockStartupRuntime(tc.models, tc.authenticated...), tc.defaultProvider, tc.defaultModel)
			if err != nil {
				t.Fatal(err)
			}
			ref := ""
			if got != nil {
				ref = modelRef(*got)
			}
			if ref != tc.want {
				t.Fatalf("findInitialModel = %q, want %q", ref, tc.want)
			}
		})
	}
}

// isolateProviderAuthEnv clears ambient provider credentials so startup model
// selection sees only what a test sets.
func isolateProviderAuthEnv(t *testing.T) string {
	t.Helper()
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasSuffix(name, "_API_KEY") || strings.HasSuffix(name, "_TOKEN") || strings.HasPrefix(name, "ANTHROPIC_") || strings.HasPrefix(name, "GOOGLE_") {
			t.Setenv(name, "")
		}
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	previous := agentDirForModelOverride
	agentDirForModelOverride = dir
	t.Cleanup(func() { agentDirForModelOverride = previous })
	return dir
}

// TestSelectStartupModelKeepsTestFaux keeps the uncatalogued test-only
// provider selectable by --model when PIG_TEST_FAUX=1.
func TestSelectStartupModelKeepsTestFaux(t *testing.T) {
	dir := isolateProviderAuthEnv(t)
	t.Setenv("PIG_TEST_FAUX", "1")
	for _, options := range []startupModelOptions{{CLIModel: "test-faux/faux-1:high"}, {CLIProvider: "test-faux", CLIModel: "faux-1:high"}} {
		selected, err := selectStartupModel(context.Background(), options, codingagent.Settings{}, testServices(t, dir))
		if err != nil {
			t.Fatal(err)
		}
		if selected.Model == nil || selected.Model.ProviderMeta.ProviderID != "test-faux" || selected.Model.ID != "faux-1" || selected.Thinking != "high" {
			t.Fatalf("%+v: model = %+v thinking %q", options, selected.Model, selected.Thinking)
		}
	}
}

// Startup selection reads the composed models when a step first needs them, once: a selection that never reads them (an explicit --model,
// which resolves through ModelRuntime) does not list them.
func TestLazyStartupModelRuntimeLoadsOnFirstReadOnly(t *testing.T) {
	loads := 0
	rt := newLazyStartupModelRuntime(func() []codingagent.RuntimeModel {
		loads++
		return []codingagent.RuntimeModel{{Provider: "anthropic", ID: "a"}, {Provider: "openai", ID: "b"}}
	}, func(string) bool { return true }, func(models []codingagent.RuntimeModel) []codingagent.RuntimeModel { return models })
	if loads != 0 {
		t.Fatalf("loads before a read = %d, want 0", loads)
	}
	if got := rt.getModel("openai", "b"); got == nil || got.ID != "b" {
		t.Fatalf("getModel = %+v, want openai/b", got)
	}
	if got := rt.GetModels("anthropic"); len(got) != 1 || len(rt.getAvailable()) != 2 || len(rt.GetModels("")) != 2 {
		t.Fatalf("reads after the first disagree: %+v", got)
	}
	if loads != 1 {
		t.Fatalf("loads after several reads = %d, want 1", loads)
	}
}
