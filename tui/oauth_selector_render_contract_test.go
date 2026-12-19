package tui

import (
	"strings"
	"testing"
	"time"
)

// oauth-selector.ts render (`if (this.stopAnimation && this.getSelectedBrandStyle()) this.updateList(); return super.render(width)`):
// the list is built from styled text, so every frame rebuilds it while the selected row is a preferred partner's and the selector
// has a TUI to animate in. The selected row is then the accent arrow and the brand style at the time of that frame
// (`brandStyle(provider.name, performance.now() - this.animationStart)`).
// A selected row without a brand style, and a selector without a TUI, render the rows the last key built.
func TestOAuthSelectorRenderRebuildsTheSelectedPartnerRowForEachFrame(t *testing.T) {
	th := ActiveTheme()
	// OpenRouter is the partner: it is the one provider this fork gives a brand style to.
	withPreferredProviders(t, "openrouter")
	providers := []OAuthProvider{
		{ID: "openrouter", Name: "OpenRouter", AuthType: "oauth"},
		{ID: "anthropic", Name: "Anthropic", AuthType: "oauth"},
	}
	elapsed := time.Duration(0)
	clock := func(selector *OAuthSelectorComponent) {
		selector.now = func() time.Time { return selector.animationStart.Add(elapsed) }
	}
	frame := func(selector *OAuthSelectorComponent, at time.Duration) string {
		elapsed = at
		return strings.Join(selector.Render(120), "\n")
	}
	animated := NewOAuthSelectorComponentAnimated("login", providers, func(string, string) {}, func() {}, "", renderFuncTUI{f: func() {}})
	defer animated.Dispose()
	clock(animated)
	// The glow is one colour for the whole row, so the steps have to span enough of its 2400ms cycle for the mixed
	// colour to change; the per-frame rebuild is what these differing frames prove.
	// Each step must move the mixed colour far enough to survive the terminal's colour quantisation: 0 and half a
	// cycle are the two endpoints of the cosine, and the third step comes back to its middle.
	steps := []time.Duration{0, 1200 * time.Millisecond, 600 * time.Millisecond}
	var previous string
	for _, at := range steps {
		got := frame(animated, at)
		want := th.Fg("accent", "→ ") + openRouterGlow("OpenRouter", at)
		if !strings.Contains(got, want) {
			t.Errorf("frame at %v lacks the OpenRouter row of that time %q:\n%q", at, want, got)
		}
		if got == previous {
			t.Errorf("frame at %v equals the frame before it: the selected partner row was not rebuilt", at)
		}
		previous = got
	}

	// Anthropic has no brand style: once it is selected a frame is the list the key built, whatever the time.
	animated.HandleInput("\x1b[B")
	moved := frame(animated, 2*time.Second)
	if later := frame(animated, 3*time.Second); later != moved {
		t.Errorf("frames with a row without a brand style selected differ:\n%q\n%q", moved, later)
	}
	if !strings.Contains(moved, th.Fg("accent", "→ ")+th.Fg("accent", "Anthropic")) || !strings.Contains(moved, "  "+th.Fg("text", "OpenRouter")) {
		t.Errorf("after moving off the partner row the list is not the plain one: %q", moved)
	}

	// Back on the partner row the frames follow the clock again.
	animated.HandleInput("\x1b[A")
	if got, want := frame(animated, 4*time.Second), th.Fg("accent", "→ ")+openRouterGlow("OpenRouter", 4*time.Second); !strings.Contains(got, want) {
		t.Errorf("frame after returning to the partner row lacks %q:\n%q", want, got)
	}

	// Without a TUI nothing animates: the selected partner row keeps the accent style in every frame.
	still := NewOAuthSelectorComponent("login", providers, func(string, string) {}, func() {})
	clock(still)
	first := frame(still, 0)
	if later := frame(still, time.Second); later != first {
		t.Errorf("frames of a selector without a TUI differ:\n%q\n%q", first, later)
	}
	if !strings.Contains(first, th.Fg("accent", "→ ")+th.Fg("accent", "OpenRouter")) {
		t.Errorf("a selector without a TUI does not show the selected partner row in the accent style: %q", first)
	}
}
