package codingagent

import (
	"io"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/tui"
)

// stopSpyRenderer embeds a real renderer (so it satisfies tui.Renderer) and
// counts Stop() invocations, proving the centralized teardown fires exactly once.
type stopSpyRenderer struct {
	*tui.TuiMainScreen
	stops int
}

func (s *stopSpyRenderer) Stop() { s.stops++ }

func (s *stopSpyRenderer) StopWithOptions(tui.StopOptions) { s.stops++ }

// TestStopInteractiveTuiIsIdempotentAndTearsDown proves the fix for the
// cancellation/error-path teardown gap: stopInteractiveTui stops the renderer,
// and repeated calls (the Run() defer plus an explicit quit handler both firing)
// stop the renderer only once. Before the fix, ctx.Done and input-error paths
// returned without any renderer teardown.
func TestStopInteractiveTuiIsIdempotentAndTearsDown(t *testing.T) {
	spy := &stopSpyRenderer{TuiMainScreen: tui.NewWithOutput(io.Discard, 80, 24)}
	m := &InteractiveMode{tuiInst: spy}

	m.stopInteractiveTui()
	if !m.tuiTornDown {
		t.Fatal("first teardown must set tuiTornDown")
	}
	if spy.stops != 1 {
		t.Fatalf("renderer Stop calls after first teardown = %d, want 1", spy.stops)
	}

	// A second call (e.g. the explicit quit handler after the deferred teardown,
	// or vice versa) must be a no-op.
	m.stopInteractiveTui()
	if spy.stops != 1 {
		t.Fatalf("renderer Stop calls after second teardown = %d, want 1 (idempotent)", spy.stops)
	}
}

// TestRequestShutdownDoesNotTearDownOffLoop proves extension-triggered shutdown
// (which runs off the owner loop) requests exit without mutating renderer state.
// requestShutdown must set the exit flag and post a wake, but leave the actual
// teardown to the owner loop; tearing down here would race the input loop and the
// deferred teardown over renderer state.
func TestRequestShutdownDoesNotTearDownOffLoop(t *testing.T) {
	spy := &stopSpyRenderer{TuiMainScreen: tui.NewWithOutput(io.Discard, 80, 24)}
	m := &InteractiveMode{tuiInst: spy, uiTaskCh: make(chan func(), 64)}

	m.requestShutdown()

	if !m.requestExit.Load() {
		t.Error("requestShutdown must set the exit flag the loop observes")
	}
	if spy.stops != 0 {
		t.Errorf("requestShutdown tore down the renderer off-loop (Stop calls=%d): teardown must run on the owner loop", spy.stops)
	}
	select {
	case <-m.uiTaskCh:
	default:
		t.Error("requestShutdown did not post a wake task for the loop")
	}
}

// stop() disposes the footer (interactive-mode.ts:7098) and its data provider (:7099). Disposing stops the git watcher and drops the branch
// subscribers (footer-data-provider.ts:187) and leaves the footer's rendered rows as they were (footer.ts:93).
func TestStopInteractiveTuiDisposesTheFooterWithoutChangingIt(t *testing.T) {
	spy := &stopSpyRenderer{TuiMainScreen: tui.NewWithOutput(io.Discard, 80, 24)}
	model := &ai.Model{ID: "model-id", DisplayName: "Model", Capabilities: ai.ModelCapabilities{ContextWindow: 200000}}
	footer := NewFooterComponent(model, "agent", nil)
	before := strings.Join(footer.Render(80), "\n")
	m := &InteractiveMode{tuiInst: spy, statusLine: footer}

	m.stopInteractiveTui()

	if after := strings.Join(footer.Render(80), "\n"); after != before {
		t.Fatalf("teardown changed the footer:\nbefore %q\nafter  %q", before, after)
	}
	footer.Dispose()
	footer.Dispose()
	if again := strings.Join(footer.Render(80), "\n"); again != before {
		t.Fatalf("a second Dispose changed the footer: %q", again)
	}
}
