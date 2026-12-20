package codingagent

import (
	"errors"
	"slices"
)

// onStop registers a teardown for Stop. Stop runs the teardowns last in, first out, as the defers of the former single-function Run did.
func (m *InteractiveMode) onStop(teardown func() error) {
	m.stopMu.Lock()
	defer m.stopMu.Unlock()
	m.teardowns = append(m.teardowns, teardown)
}

// Stop is upstream's stop(): it releases everything Init and Run registered, in reverse order, and marks the mode uninitialized. It is safe to
// call more than once, and after a failed Init it releases what that Init built. The returned error joins the teardown failures.
func (m *InteractiveMode) Stop() error {
	m.stopMu.Lock()
	teardowns := m.teardowns
	m.teardowns = nil
	m.stopMu.Unlock()
	var err error
	for _, teardown := range slices.Backward(teardowns) {
		err = errors.Join(err, teardown())
	}
	m.isInitialized = false
	// The owner loop no longer runs once Stop finished, also when Init ran without Run (PI_STARTUP_BENCHMARK), so a runtime closed later resets the UI in place instead of waiting for the loop.
	m.runEnded.end()
	return err
}

// stopRun is the Stop that ends Run.
func (m *InteractiveMode) stopRun() error {
	return m.Stop()
}
