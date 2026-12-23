package tui

// pi: packages/coding-agent/src/modes/interactive/components/provider-brand.ts

import (
	"testing"
	"time"
)

// Expected values are the output of Pi 1.5.1 provider-brand.ts openRouterGlow (with pi-tui mixColors and foregroundAnsi) at each elapsed time,
// computed by running the pinned Pi build.
type brandCase struct {
	elapsed time.Duration
	mode    TerminalColorMode
	dark    bool
	want    string
}

var openRouterGlowCases = []brandCase{
	{0 * time.Millisecond, TerminalColorModeTrueColor, true, "\x1b[38;2;198;242;67mOpenRouter\x1b[39m"},
	{0 * time.Millisecond, TerminalColorModeTrueColor, false, "\x1b[38;2;93;50;225mOpenRouter\x1b[39m"},
	{0 * time.Millisecond, TerminalColorMode256, true, "\x1b[38;5;191mOpenRouter\x1b[39m"},
	{0 * time.Millisecond, TerminalColorMode256, false, "\x1b[38;5;62mOpenRouter\x1b[39m"},
	{130 * time.Millisecond, TerminalColorModeTrueColor, true, "\x1b[38;2;199;242;72mOpenRouter\x1b[39m"},
	{130 * time.Millisecond, TerminalColorModeTrueColor, false, "\x1b[38;2;94;52;226mOpenRouter\x1b[39m"},
	{130 * time.Millisecond, TerminalColorMode256, true, "\x1b[38;5;191mOpenRouter\x1b[39m"},
	{130 * time.Millisecond, TerminalColorMode256, false, "\x1b[38;5;62mOpenRouter\x1b[39m"},
	{700 * time.Millisecond, TerminalColorModeTrueColor, true, "\x1b[38;2;225;250;141mOpenRouter\x1b[39m"},
	{700 * time.Millisecond, TerminalColorModeTrueColor, false, "\x1b[38;2;124;88;244mOpenRouter\x1b[39m"},
	{700 * time.Millisecond, TerminalColorMode256, true, "\x1b[38;5;192mOpenRouter\x1b[39m"},
	{700 * time.Millisecond, TerminalColorMode256, false, "\x1b[38;5;99mOpenRouter\x1b[39m"},
	{1200 * time.Millisecond, TerminalColorModeTrueColor, true, "\x1b[38;2;239;255;176mOpenRouter\x1b[39m"},
	{1200 * time.Millisecond, TerminalColorModeTrueColor, false, "\x1b[38;2;143;107;255mOpenRouter\x1b[39m"},
	{1200 * time.Millisecond, TerminalColorMode256, true, "\x1b[38;5;229mOpenRouter\x1b[39m"},
	{1200 * time.Millisecond, TerminalColorMode256, false, "\x1b[38;5;99mOpenRouter\x1b[39m"},
	{1800 * time.Millisecond, TerminalColorModeTrueColor, true, "\x1b[38;2;220;248;128mOpenRouter\x1b[39m"},
	{1800 * time.Millisecond, TerminalColorModeTrueColor, false, "\x1b[38;2;117;81;240mOpenRouter\x1b[39m"},
	{1800 * time.Millisecond, TerminalColorMode256, true, "\x1b[38;5;192mOpenRouter\x1b[39m"},
	{1800 * time.Millisecond, TerminalColorMode256, false, "\x1b[38;5;99mOpenRouter\x1b[39m"},
	{2400 * time.Millisecond, TerminalColorModeTrueColor, true, "\x1b[38;2;198;242;67mOpenRouter\x1b[39m"},
	{2400 * time.Millisecond, TerminalColorModeTrueColor, false, "\x1b[38;2;93;50;225mOpenRouter\x1b[39m"},
	{2400 * time.Millisecond, TerminalColorMode256, true, "\x1b[38;5;191mOpenRouter\x1b[39m"},
	{2400 * time.Millisecond, TerminalColorMode256, false, "\x1b[38;5;62mOpenRouter\x1b[39m"},
	{5000 * time.Millisecond, TerminalColorModeTrueColor, true, "\x1b[38;2;201;243;77mOpenRouter\x1b[39m"},
	{5000 * time.Millisecond, TerminalColorModeTrueColor, false, "\x1b[38;2;96;55;227mOpenRouter\x1b[39m"},
	{5000 * time.Millisecond, TerminalColorMode256, true, "\x1b[38;5;191mOpenRouter\x1b[39m"},
	{5000 * time.Millisecond, TerminalColorMode256, false, "\x1b[38;5;62mOpenRouter\x1b[39m"},
}

func TestOpenRouterGlowMatchesPi(t *testing.T) {
	previous := activeTheme.Load()
	t.Cleanup(func() { activeTheme.Store(previous) })
	style := GetProviderBrandStyle("openrouter")
	for _, c := range openRouterGlowCases {
		name := "light"
		if c.dark {
			name = "dark"
		}
		theme, err := loadBuiltinThemeWithMode(name, c.mode)
		if err != nil {
			t.Fatalf("theme %s in %s: %v", name, c.mode, err)
		}
		if theme.Appearance() != ThemeAppearance(name) || theme.GetColorMode() != c.mode {
			t.Fatalf("theme %s in %s resolved as %s in %s", name, c.mode, theme.Appearance(), theme.GetColorMode())
		}
		activeTheme.Store(theme)
		if got := style("OpenRouter", c.elapsed); got != c.want {
			t.Errorf("glow at %v in %s dark=%v = %q, want %q", c.elapsed, c.mode, c.dark, got, c.want)
		}
	}
}
