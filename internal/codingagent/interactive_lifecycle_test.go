package codingagent

import (
	"errors"
	"slices"
	"testing"
)

// Pi interactive-mode.ts:7090 stop(): the teardowns of init() and run() are released in reverse order, once, and a second stop() does nothing.
// mutation-checked: running the teardowns first-in-first-out, or keeping them after a stop, fails it.
func TestInteractiveModeStopReleasesTeardownsLastInFirstOutOnce(t *testing.T) {
	m := NewInteractiveMode(nil, InteractiveModeOptions{CWD: t.TempDir(), AgentDir: t.TempDir()})
	var order []string
	failure := errors.New("second teardown failed")
	m.onStop(func() error { order = append(order, "first"); return nil })
	m.onStop(func() error { order = append(order, "second"); return failure })
	m.onStop(func() error { order = append(order, "third"); return nil })
	m.isInitialized = true
	if err := m.Stop(); !errors.Is(err, failure) {
		t.Fatalf("Stop = %v, want the teardown failure joined", err)
	}
	if want := []string{"third", "second", "first"}; !slices.Equal(order, want) {
		t.Fatalf("teardown order = %q, want %q", order, want)
	}
	if m.isInitialized {
		t.Fatal("Stop left the mode initialized")
	}
	if err := m.Stop(); err != nil || len(order) != 3 {
		t.Fatalf("second Stop = %v after %q, want a no-op", err, order)
	}
}

// Pi init() returns at once when isInitialized, and a failed init leaves the teardowns registered so far for stop().
// mutation-checked: an Init that rebuilds when initialized, or a Stop that skips a partial Init, fails it.
func TestInteractiveModeInitIsGuardedAndAFailedInitIsStoppable(t *testing.T) {
	restoreStartupTheme(t)
	t.Setenv("PIG_HOME", t.TempDir())
	done := NewInteractiveMode(nil, InteractiveModeOptions{CWD: t.TempDir(), AgentDir: t.TempDir(), NoThemes: true})
	done.isInitialized = true
	if err := done.Init(t.Context()); err != nil || done.backgroundCtx != nil {
		t.Fatalf("Init on an initialized mode = %v with background %v, want no work", err, done.backgroundCtx)
	}

	m := NewInteractiveMode(nil, InteractiveModeOptions{
		CWD: t.TempDir(), AgentDir: t.TempDir(), NoThemes: true,
		StartupMark: func(name string) {
			if name == "pre-raw-mode" {
				panic("init stopped here")
			}
		},
	})
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("Init did not reach the failing mark")
			}
		}()
		_ = m.Init(t.Context())
	}()
	if m.backgroundCtx == nil || m.isInitialized {
		t.Fatalf("a failed Init left background %v initialized %v", m.backgroundCtx, m.isInitialized)
	}
	if err := m.Stop(); err != nil {
		t.Fatal(err)
	}
	if m.backgroundCtx != nil {
		t.Fatalf("Stop after a failed Init left background %v", m.backgroundCtx)
	}
	if len(m.teardowns) != 0 {
		t.Fatalf("Stop kept %d teardowns", len(m.teardowns))
	}
}
