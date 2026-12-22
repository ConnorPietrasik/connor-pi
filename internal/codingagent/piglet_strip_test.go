package codingagent

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
	"github.com/Pi-in-Go/PiG/tui"
)

func suggestionValues(mode *InteractiveMode, prefix string) []string {
	suggestions := mode.buildAutocompleteProvider().GetSuggestions(context.Background(), []string{prefix}, 0, len(prefix), tui.AutocompleteSuggestionOptions{})
	if suggestions == nil {
		return nil
	}
	values := make([]string, 0, len(suggestions.Items))
	for _, item := range suggestions.Items {
		values = append(values, item.Value)
	}
	return values
}

// TestPigletStrippedCommandAbsentFromAutocomplete pins that a command the
// process strips leaves autocomplete while its siblings stay, and that
// without a strip the command is offered as in Pi.
func TestPigletStrippedCommandAbsentFromAutocomplete(t *testing.T) {
	mode := &InteractiveMode{opts: InteractiveModeOptions{AgentDir: t.TempDir()}}
	if got := suggestionValues(mode, "/expo"); !slices.Contains(got, "export") {
		t.Fatalf("stock autocomplete for /expo = %v, want export", got)
	}
	t.Cleanup(pigstrip.Strip(pigstrip.ListCommands, "/export"))
	if got := suggestionValues(mode, "/expo"); slices.Contains(got, "export") {
		t.Fatalf("stripped /export still autocompletes: %v", got)
	}
	if got := suggestionValues(mode, "/bu"); !slices.Contains(got, "bug") {
		t.Fatalf("unstripped /bug left autocomplete: %v", got)
	}
}

// TestPigletStrippedCommandAbsentFromRegistry pins that a stripped built-in
// no longer resolves or dispatches, so its text falls through to the model
// like any unknown slash command.
func TestPigletStrippedCommandAbsentFromRegistry(t *testing.T) {
	t.Cleanup(pigstrip.Strip(pigstrip.ListCommands, "/export"))
	registry := NewSlashRegistry()
	if _, ok := registry.Resolve("export"); ok {
		t.Fatal("stripped /export still resolves")
	}
	if registry.IsBuiltin("export") {
		t.Fatal("stripped /export is still a built-in")
	}
	if _, ok := registry.Resolve("bug"); !ok {
		t.Fatal("unstripped /bug no longer resolves")
	}
	for _, info := range registry.All() {
		if info.Name == "export" {
			t.Fatal("stripped /export is still listed")
		}
	}
	if err := registry.Dispatch(&SlashContext{}, "/export", nil); !errors.Is(err, ErrUnknownSlashCommand) {
		t.Fatalf("Dispatch(/export) = %v, want ErrUnknownSlashCommand", err)
	}
}
