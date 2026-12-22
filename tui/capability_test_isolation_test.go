package tui

import "testing"

func TestDetectCapabilitiesRestoresCachedState(t *testing.T) {
	preserveCapabilityState(t)
	want := TerminalCapabilities{Images: ImageProtocolITerm2, TrueColor: false, Hyperlinks: true}
	SetCapabilities(want)
	t.Run("detection cases", TestDetectCapabilities)
	if got := cachedCapabilities.Load(); got == nil || *got != want {
		t.Fatalf("capability tests changed the surrounding cache: got %+v, want %+v", got, want)
	}
}
