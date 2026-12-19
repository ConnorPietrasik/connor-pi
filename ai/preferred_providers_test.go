package ai

import "testing"

// IsPreferredProvider is false for every provider: this fork names no preferred partner.
func TestIsPreferredProviderRecognizesOnlyThePreferredPartners(t *testing.T) {
	for _, id := range []string{"radius", "openrouter", "anthropic", "github-copilot"} {
		if got := IsPreferredProvider(id); got {
			t.Errorf("IsPreferredProvider(%q) = %v, want false", id, got)
		}
	}
	if len(PreferredProviderIDs) != 0 {
		t.Errorf("PreferredProviderIDs = %v, want none", PreferredProviderIDs)
	}
}
