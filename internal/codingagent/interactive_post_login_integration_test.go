package codingagent

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/tui"
)

func drainIntegratedCatalogTasks(m *InteractiveMode) {
	m.backgroundTasks.Wait()
	for len(m.uiTaskCh) > 0 {
		(<-m.uiTaskCh)()
		m.backgroundTasks.Wait()
	}
}

// Every decision and exact diagnostic comes from interactive-mode.ts:5900-5924.
func TestPostLoginModelBranches(t *testing.T) {
	for _, tc := range []struct {
		name, provider, defaultID string
		models                    []string
		wantID, wantError         string
	}{
		{name: "default", provider: "opencode-go", defaultID: "kimi-k2.6", models: []string{"other", "kimi-k2.6"}, wantID: "kimi-k2.6"},
		{name: "no default", provider: "custom", models: []string{"first"}, wantError: `Saved API key for Provider, but no default model is configured for provider "custom". Use /model to select a model.`},
		{name: "no models", provider: "opencode-go", defaultID: "kimi-k2.6", wantError: "Saved API key for Provider, but no models are available for that provider. Use /model to select a model."},
		{name: "missing default", provider: "opencode-go", defaultID: "kimi-k2.6", models: []string{"other"}, wantError: `Saved API key for Provider, but its default model "kimi-k2.6" is not available. Use /model to select a model.`},
		{name: "radius prefers balanced", provider: "radius", defaultID: "balanced", models: []string{"z-first", "balanced"}, wantID: "balanced"},
		{name: "radius catalog order", provider: "radius", defaultID: "balanced", models: []string{"z-first", "a-last"}, wantID: "z-first"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			models := []tui.ModelSelectorItem{{Provider: "unrelated", ID: tc.defaultID}}
			for _, id := range tc.models {
				models = append(models, tui.ModelSelectorItem{Provider: tc.provider, ID: id})
			}
			before := slices.Clone(models)
			id, status, message := postLoginModel(tc.provider, "Saved API key for Provider", tc.defaultID, models)
			wantStatus := ""
			if id != tc.wantID || status != wantStatus || message != tc.wantError {
				t.Fatalf("got %q, %q, %q; want %q, %q, %q", id, status, message, tc.wantID, wantStatus, tc.wantError)
			}
			if !slices.Equal(before, models) {
				t.Fatal("mutated catalog snapshot")
			}
		})
	}
}

func TestPostLoginKeepsSelectedModel(t *testing.T) {
	t.Setenv("PIG_OFFLINE", "1")
	for _, provider := range []string{"opencode-go", "radius", "custom", "llama.cpp"} {
		t.Run(provider, func(t *testing.T) {
			m := newPostLoginTestMode(t)
			previous := &ai.Model{ID: "already-selected"}
			m.opts.Model = previous
			m.opts.ModelBuilder = func(string) (*ai.Model, error) {
				t.Error("replaced selected model")
				return nil, errors.New("unexpected")
			}
			m.completeProviderAuthentication(provider, "Provider", "api_key", previous, "", nil)
			drainIntegratedCatalogTasks(m)
			if m.opts.Model != previous {
				t.Fatal("model changed")
			}
			if got := plainRender(m.chatContainer); strings.Contains(got, "Error:") || strings.Contains(got, "Refreshing") || !strings.Contains(got, "Saved API key for Provider. Credentials saved to ") {
				t.Fatalf("chat = %q", got)
			}
			if m.opts.SettingsManager.GetDefaultModel() != "" {
				t.Fatal("saved a default for existing model")
			}
		})
	}
}

type postLoginModelHandle struct {
	*recordingCompactHandle
	settings  *SettingsManager
	err       error
	persisted bool
}

func (h *postLoginModelHandle) SetModelOnMain(_ context.Context, model *ai.Model, options ModelMutationOptions, dispatch func(func() error) error) error {
	return dispatch(func() error { return h.SetModel(model, options) })
}

func (h *postLoginModelHandle) SetModel(model *ai.Model, options ...ModelMutationOptions) error {
	h.persisted = len(options) > 0 && options[0].Persist
	if h.err != nil {
		return h.err
	}
	h.agent.SetModel(model)
	h.agent.SetThinkingLevel(ai.ThinkingHigh)
	h.appendPersistedDefaultToScope(model, options)
	if h.persisted {
		if err := h.settings.SetDefaultModelAndProvider(model.ProviderMeta.ProviderID, model.ID); err != nil {
			return err
		}
		// Session.SetModel also extends a nonempty enabledModels setting.
		if enabled := h.settings.GetEnabledModels(); len(enabled) > 0 {
			spec := model.ProviderMeta.ProviderID + "/" + model.ID
			return h.settings.UpdateGlobal(func(s *Settings) { s.EnabledModels = append(slices.Clone(enabled), spec) })
		}
	}
	return nil
}

// Pi defers missing defaults until refresh and checks Session and model identity
// before finishing (interactive-mode.ts:5889-5894,5961-5963).
type postLoginOAuthProvider struct{}

func (*postLoginOAuthProvider) ID() string   { return "opencode-go" }
func (*postLoginOAuthProvider) Name() string { return "OpenCode Go" }
func (*postLoginOAuthProvider) Login(ai.OAuthLoginCallbacks) (ai.OAuthCredentials, error) {
	return ai.OAuthCredentials{Access: "fake-access", Refresh: "fake-refresh"}, nil
}

func TestPostLoginRefreshWarnings(t *testing.T) {
	for _, tc := range []struct {
		result CatalogRefreshResult
		want   string
	}{
		{CatalogRefreshResult{}, ""},
		{CatalogRefreshResult{Aborted: true}, "Logged in to Provider, but its model catalog refresh timed out; using cached models."},
		{CatalogRefreshResult{Errors: map[string]error{"provider": errors.New("bad gateway")}}, "Logged in to Provider, but its model catalog could not be refreshed; using cached models."},
	} {
		if got := catalogRefreshWarning("Logged in to Provider", tc.result); got != tc.want {
			t.Fatalf("warning = %q, want %q", got, tc.want)
		}
	}
}

func BenchmarkPostLoginModel(b *testing.B) {
	models := make([]tui.ModelSelectorItem, 4096)
	for i := range models {
		models[i] = tui.ModelSelectorItem{Provider: "other", ID: "model"}
	}
	models[len(models)-1] = tui.ModelSelectorItem{Provider: "opencode-go", ID: "kimi-k2.6"}
	b.ReportAllocs()
	for b.Loop() {
		postLoginModel("opencode-go", "Saved API key for OpenCode Go", "kimi-k2.6", models)
	}
}
