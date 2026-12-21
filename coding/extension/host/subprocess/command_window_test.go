package subprocess

import (
	"slices"
	"testing"
)

// The window count is Pi's view when it reads stdin's end: a command a runtime reported suspended, or a command of a runtime with no microtask continuation that is still running, never answers; a Node command that has not reported, and any answered command, may still answer before the shutdown (rpc-mode.ts:802-805, output-guard.ts:105-108). The window handler receives it without applying the flush checkpoint to the flights.
func TestCommandWindowCountsOnlyCommandsPiLeavesUnanswered(t *testing.T) {
	h := NewHost(t.TempDir())
	var window, flush []int
	h.SetCommandWindowHandler(func(n int) { window = append(window, n) })
	h.SetCommandSuspendHandler(func(n int) { flush = append(flush, n) })
	suspended := h.beginCommandFlight(&managedExt{})
	running := h.beginCommandFlight(&managedExt{})
	answered := h.beginCommandFlight(&managedExt{})

	h.notifyCommandSuspended()
	if got := window[len(window)-1]; got != 3 {
		t.Fatalf("window count = %d, want 3: every unanswered command counts at stdin's end", got)
	}
	h.setCommandAnswered(answered)
	if got := window[len(window)-1]; got != 2 {
		t.Fatalf("window count after a command answered = %d, want 2", got)
	}
	h.setCommandSuspended(suspended, true)
	if got := window[len(window)-1]; got != 2 {
		t.Fatalf("window count after a command reported suspended = %d, want 2", got)
	}
	if got := flush[len(flush)-1]; got != 1 {
		t.Fatalf("flush count = %d, want 1: only the suspended command counts for the flush", got)
	}
	h.endCommandFlight(running)
	if got := window[len(window)-1]; got != 1 {
		t.Fatalf("window count after a command ended = %d, want 1", got)
	}
}
func TestSettleTailCountsHandlersPiServesStdinDuring(t *testing.T) {
	h := NewHost(t.TempDir())
	var counts []int
	h.SetSettleTailHandler(func(n int) { counts = append(counts, n) })
	node := h.beginTailFlight(&managedExt{})
	native := h.beginTailFlight(&managedExt{})
	if len(counts) != 0 {
		t.Fatalf("handlers that reported nothing before input end changed the count: %v", counts)
	}
	h.setTailSuspended(node)
	h.setTailSuspended(node)
	h.EndInput()
	h.endTailFlight(node)
	h.endTailFlight(native)
	h.setTailSuspended(node)
	if want := []int{1, 2, 1, 0}; !slices.Equal(counts, want) {
		t.Fatalf("settle-tail counts = %v, want %v: Node report, input end, Node answer, native answer", counts, want)
	}
	late := h.beginTailFlight(&managedExt{})
	h.endTailFlight(late)
	if want := []int{1, 2, 1, 0, 1, 0}; !slices.Equal(counts, want) {
		t.Fatalf("settle-tail counts = %v, want %v: a native handler after input end waits at once", counts, want)
	}
}

// A handler of a runtime that cannot report its waits counts as waiting once the host took it to be (HandlerWaitQuantum), before input ends, and stops counting when it answers.
func TestSettleTailCountsNativeHandlerSuspendedByTheQuantum(t *testing.T) {
	h := NewHost(t.TempDir())
	var counts []int
	h.SetSettleTailHandler(func(n int) { counts = append(counts, n) })
	native := h.beginTailFlight(&managedExt{})
	h.setTailSuspended(native)
	h.endTailFlight(native)
	if want := []int{1, 0}; !slices.Equal(counts, want) {
		t.Fatalf("settle-tail counts = %v, want %v: quantum, answer", counts, want)
	}
}
