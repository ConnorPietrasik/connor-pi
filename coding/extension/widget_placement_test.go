package extension

import (
	"testing"
)

// Pi core/extensions/types.ts WidgetPlacement is exactly "aboveEditor" | "belowEditor"; the host layers and the SDK wire use these literals.
func TestWidgetPlacementLiteralsMatchUpstream(t *testing.T) {
	if WidgetPlacementAboveEditor != "aboveEditor" || WidgetPlacementBelowEditor != "belowEditor" {
		t.Fatalf("placements %q %q", WidgetPlacementAboveEditor, WidgetPlacementBelowEditor)
	}
}
