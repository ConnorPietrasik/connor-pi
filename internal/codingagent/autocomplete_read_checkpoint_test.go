package codingagent

import (
	"context"
	"testing"
)

// completionReadMode wires the mode's editor as interactive.go does (native completions on owned workers, results posted to the
// owner loop) and records what Enter submits. The posted tasks pile up in tasks: the owner loop reads the next terminal read
// before it runs them, as priorityInput prefers an arrived keystroke to a posted task.
func completionReadMode(t *testing.T, m *InteractiveMode) (submitted *[]string, tasks chan func(), ctx context.Context) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	tasks = make(chan func(), 64)
	m.isIdle = true
	m.editor.SetAsyncApply(func(fn func()) {
		select {
		case tasks <- fn:
		case <-ctx.Done():
		}
	})
	m.editor.SetAutocompleteTaskOwner(ctx, m.backgroundTasks.Go, func(err error) { t.Error(err) })
	t.Cleanup(func() { cancel(); m.backgroundTasks.Wait(); m.abortFn() })
	m.editor.SetAutocomplete(m.buildAutocompleteProvider())
	submitted = new([]string)
	m.editor.OnSubmit = func(text string) { *submitted = append(*submitted, text) }
	return submitted, tasks, ctx
}

// dispatchRead handles keys as one terminal read: StdinBuffer emits every sequence of a read before anything else runs, so the
// loop dispatches them back to back and the read ends after the last one (dispatchTerminalRead).
func dispatchRead(t *testing.T, ctx context.Context, m *InteractiveMode, keys ...string) {
	t.Helper()
	rest := make(chan inputChunk, len(keys))
	for i, key := range keys[1:] {
		rest <- inputChunk{data: []byte(key), more: i < len(keys)-2}
	}
	if err := m.dispatchTerminalRead(ctx, inputChunk{data: []byte(keys[0]), more: len(keys) > 1}, &rest, make(chan error)); err != nil {
		t.Fatal(err)
	}
}

func splitKeys(text string) []string {
	var keys []string
	for _, r := range text {
		keys = append(keys, string(r))
	}
	return keys
}
