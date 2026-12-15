package codingagent

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/tui"
	"github.com/Pi-in-Go/PiG/tui/widthx"
)

// sentinel colors make the exact ANSI structure assertable without depending on
// the active theme's real palette.
func noticeTestTheme() *tui.Theme {
	return &tui.Theme{Warning: "<W>", Muted: "<M>", Accent: "<A>"}
}


// upstream: interactive-mode.ts:4504-4515, with theme.fg and theme.bold
// closing as above.
func TestPackageUpdateNoticeBodyMatchesUpstreamLayout(t *testing.T) {
	got := packageUpdateNoticeBody(noticeTestTheme(), []string{"alpha", "beta"})
	want := "\x1b[1m<W>Package Updates Available\x1b[39m\x1b[22m" +
		"\n<M>Package updates are available. Run \x1b[39m<A>pig update --extensions\x1b[39m" +
		"\n<M>Packages:\x1b[39m" +
		"\n- alpha\n- beta"
	if got != want {
		t.Fatalf("package notice body mismatch:\n got: %q\nwant: %q", got, want)
	}
}

// noticeLayout renders the chat notice a startup update check appends, as the
// interactive mode shows it: spacer, warning border, body, warning border.
func noticeLayout(t *testing.T, show func(*InteractiveMode), width int) []string {
	t.Helper()
	m := &InteractiveMode{chatContainer: tui.NewContainer(), tuiInst: tui.NewWithOutput(io.Discard, width, 24)}
	show(m)
	lines := m.chatContainer.Render(width)
	visible := make([]string, len(lines))
	for i, line := range lines {
		visible[i] = strings.TrimRight(widthx.StripAnsi(line), " ")
	}
	return visible
}




// upstream: interactive-mode.ts:4504-4520. showPackageUpdateNotification uses
// Text(..., 1, 0), so its lines carry the same one-column padding.
func TestPackageUpdateNotificationPadsLikePi(t *testing.T) {
	const rule = "────────────────────────────────────────────────────────────"
	got := noticeLayout(t, func(m *InteractiveMode) {
		m.finishPackageUpdateCheck("linux", []string{"alpha", "beta"})
	}, 60)
	want := []string{
		"",
		rule,
		" Package Updates Available",
		" Package updates are available. Run pig update --extensions",
		" Packages:",
		" - alpha",
		" - beta",
		rule,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("notice rows:\n got: %q\nwant: %q", got, want)
	}
}

// ShowPackageUpdateNotification is the public member the startup check calls: the same bordered notice, with no windows title restore.
// Pi: packages/coding-agent/src/modes/interactive/interactive-mode.ts:1161 (InteractiveMode.showPackageUpdateNotification).
func TestShowPackageUpdateNotificationAddsTheNotice(t *testing.T) {
	const rule = "────────────────────────────────────────────────────────────"
	got := noticeLayout(t, func(m *InteractiveMode) { m.ShowPackageUpdateNotification([]string{"gamma"}) }, 60)
	want := []string{"", rule, " Package Updates Available", " Package updates are available. Run pig update --extensions", " Packages:", " - gamma", rule}
	if !slices.Equal(got, want) {
		t.Fatalf("notice rows:\n got: %q\nwant: %q", got, want)
	}
}



// renderNoticeBytes renders a notice in the dark theme on a truecolor terminal
// without OSC 8 support and returns every row with its escape sequences.
func renderNoticeBytes(t *testing.T, show func(*InteractiveMode), width int) []string {
	t.Helper()
	restoreStartupTheme(t)
	tui.SetCapabilities(tui.TerminalCapabilities{TrueColor: true})
	tui.SetThemeByName("dark")
	m := &InteractiveMode{chatContainer: tui.NewContainer(), tuiInst: tui.NewWithOutput(io.Discard, width, 24)}
	show(m)
	return m.chatContainer.Render(width)
}


// upstream: interactive-mode.ts:4504-4520. Real upstream 0.99.1 output of
// showPackageUpdateNotification(["alpha", "beta"]) at width 60, rendered as
// above.
func TestPackageUpdateNotificationBytesMatchPi(t *testing.T) {
	got := renderNoticeBytes(t, func(m *InteractiveMode) {
		m.finishPackageUpdateCheck("linux", []string{"alpha", "beta"})
	}, 60)
	want := []string{
		"",
		"\x1b[38;2;205;154;34m────────────────────────────────────────────────────────────\x1b[39m",
		" \x1b[1m\x1b[38;2;205;154;34mPackage Updates Available\x1b[39m\x1b[22m                                  ",
		" \x1b[38;2;157;165;169mPackage updates are available. Run \x1b[39m\x1b[38;2;167;152;215mpig update --extensions\x1b[39m ",
		" \x1b[38;2;157;165;169mPackages:\x1b[39m                                                  ",
		" - alpha                                                    ",
		" - beta                                                     ",
		"\x1b[38;2;205;154;34m────────────────────────────────────────────────────────────\x1b[39m",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("notice rows:\n got: %q\nwant: %q", got, want)
	}
}


