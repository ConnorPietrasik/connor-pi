package codingagent

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/Pi-in-Go/PiG/tui"
)

// A frontend session's click on an extension's ui.custom overlay (D91) reaches
// the extension through the production hooks and overlay only when the terminal
// reports the mouse; the regular terminal does not, so it hands it nothing.
func TestFrontendClickReachesAnExtensionOverlayOnlyWithMouse(t *testing.T) {
	for _, tc := range []struct {
		want []string
	}{
		{nil},
	} {
		t.Run("regular", func(t *testing.T) {
			session := &fakeFrontendSession{}
			m, _ := newFrontendProbe(t, &fakeFrontend{session: session})
			overlay := newCustomOverlay(nil)
			overlay.UpdateLines([]string{"probe 0", "probe 1", "probe 2"})
			var got []string
			overlay.SetOnMouse(func(event extension.RemoteMouseEvent) extension.ViewMouseResult {
				got = append(got, fmt.Sprintf("%s %d,%d c%d", event.Type, event.X, event.Y, event.ClickCount))
				return extension.ViewMouseResult{Handled: true}
			})
			handle := m.tuiInst.ShowOverlay(overlay, tui.OverlayOptions{})
			t.Cleanup(func() {
				if handle != nil {
					handle.Close()
				}
			})
			m.tuiInst.Render()
			var node string
			for _, frame := range session.frames {
				for _, op := range frame.Ops {
					if strings.HasPrefix(op.ID, "overlay.") {
						node = op.ID
					}
				}
			}
			if node == "" {
				t.Fatalf("no overlay node in %d frames", len(session.frames))
			}
			m.surface.Click(frontend.Click{Node: node, Row: 1, Column: 2})
			if !slices.Equal(got, tc.want) {
				t.Fatalf("the overlay got %q, want %q", got, tc.want)
			}
		})
	}
}

// A frontend session's Env.Wheel over an extension's ui.custom overlay (D91)
// reaches the extension through the production hooks and the owner loop only
// when the terminal reports the mouse; the regular terminal does not. The test
// calls Env.Wheel as Open received it.
func TestFrontendWheelReachesAnExtensionOverlayOnlyWithMouse(t *testing.T) {
	for _, tc := range []struct {
		want []string
	}{
		{nil},
	} {
		t.Run("regular", func(t *testing.T) {
			session := &fakeFrontendSession{}
			fe := &fakeFrontend{session: session}
			m, _ := newFrontendProbe(t, fe)
			ctx, cancel := context.WithCancel(t.Context())
			t.Cleanup(cancel)
			m.backgroundCtx = ctx
			overlay := newCustomOverlay(nil)
			overlay.UpdateLines([]string{"probe 0", "probe 1", "probe 2"})
			var got []string
			overlay.SetOnMouse(func(event extension.RemoteMouseEvent) extension.ViewMouseResult {
				got = append(got, fmt.Sprintf("%s %d,%d d%d", event.Type, event.X, event.Y, event.WheelDelta))
				return extension.ViewMouseResult{Handled: true}
			})
			handle := m.tuiInst.ShowOverlay(overlay, tui.OverlayOptions{})
			t.Cleanup(func() {
				if handle != nil {
					handle.Close()
				}
			})
			m.tuiInst.Render()
			var node string
			for _, frame := range session.frames {
				for _, op := range frame.Ops {
					if strings.HasPrefix(op.ID, "overlay.") {
						node = op.ID
					}
				}
			}
			if node == "" {
				t.Fatalf("no overlay node in %d frames", len(session.frames))
			}
			fe.env.Wheel(frontend.Wheel{Node: node, Row: 1, Column: 2, Delta: -3})
			runPostedTasks(t, m)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("the overlay got %q, want %q", got, tc.want)
			}
		})
	}
}
