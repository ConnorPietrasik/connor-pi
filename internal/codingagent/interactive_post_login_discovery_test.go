package codingagent

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/tui"
)

func TestPostLoginModelSelectionRules(t *testing.T) {
	const action = "Logged in to Provider"
	for _, tc := range []struct {
		name, provider    string
		ids               []string
		selected, problem string
	}{
		{"oauth default", "openrouter", []string{"other", providerDefault("openrouter")}, providerDefault("openrouter"), ""},
		{"api key default", "openai", []string{"other", providerDefault("openai")}, providerDefault("openai"), ""},
		{"no default", "custom", []string{"first"}, "", `, but no default model is configured for provider "custom". Use /model to select a model.`},
		{"empty no default", "custom", nil, "", `, but no default model is configured for provider "custom". Use /model to select a model.`},
		{"empty catalog", "openai", nil, "", ", but no models are available for that provider. Use /model to select a model."},
		{"missing default", "openai", []string{"other"}, "", `, but its default model "` + providerDefault("openai") + `" is not available. Use /model to select a model.`},
		{"radius default", "radius", []string{"fast", "balanced"}, "balanced", ""},
		{"radius catalog order", "radius", []string{"powerful", "fast"}, "powerful", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			models := []tui.ModelSelectorItem{{Provider: "other", ID: DefaultModelPerProvider()[tc.provider]}}
			for _, id := range tc.ids {
				models = append(models, tui.ModelSelectorItem{Provider: tc.provider, ID: id})
			}
			selected, status, problem := postLoginModel(tc.provider, action, DefaultModelPerProvider()[tc.provider], models)
			wantProblem := tc.problem
			if wantProblem != "" {
				wantProblem = action + wantProblem
			}
			wantStatus := ""
			if selected != tc.selected || status != wantStatus || problem != wantProblem {
				t.Fatalf("selection = %q, %q, %q; want %q, %q, %q", selected, status, problem, tc.selected, wantStatus, wantProblem)
			}
		})
	}
}

// Port of Pi test/suite/regressions/7027-credential-refresh-hang.test.ts:128-219.
// The real registry reads a blocked store; discovery, deadlines, and owner-loop delivery are deterministic.
func drainPostLoginTasks(m *InteractiveMode) {
	for {
		synctest.Wait()
		select {
		case task := <-m.uiTaskCh:
			task()
		default:
			return
		}
	}
}

// Pi's #7027 regression completes a known-model login without awaiting the catalog network operation.
func BenchmarkPostLoginModelSelection(b *testing.B) {
	var models []tui.ModelSelectorItem
	for _, model := range ai.ListModels("") {
		models = append(models, tui.ModelSelectorItem{Provider: model.Provider, ID: model.ID})
	}
	want := providerDefault("openai")
	b.ReportAllocs()
	for b.Loop() {
		selected, _, problem := postLoginModel("openai", "Saved API key for OpenAI", want, models)
		if selected != want || problem != "" {
			b.Fatalf("selection = %s, %s", selected, problem)
		}
	}
}

type postLoginFailingHandle struct{ recordingCompactHandle }

func (*postLoginFailingHandle) SetModelOnMain(_ context.Context, _ *ai.Model, _ ModelMutationOptions, dispatch func(func() error) error) error {
	return dispatch(func() error { return errors.New("cannot persist") })
}
