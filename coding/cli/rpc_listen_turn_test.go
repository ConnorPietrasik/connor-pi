package cli

import ()

// The tests of this file prove the --listen server's concurrency contracts (D232) with the Node fixture's node_slow tool, a tool call that runs until the host cancels it, so a session sits in a running turn for as long as a test needs.
// Ordering: the turns of different connections overlap, and each connection's records keep their own order. Cancellation: closing a connection during a turn is that session's input end, so the turn is cancelled and only that session's Host and extension processes end. Draining: a termination signal during a turn cancels it and every session's shutdown has run when the server exits.

// startSlowTurn starts a turn whose tool call does not end until it is cancelled, and returns once the call has begun.
func startSlowTurn(p *rpcProcess) {
	p.t.Helper()
	p.sendJSON(map[string]any{"id": "slow", "type": "prompt", "message": "Run: ext tool node_slow"})
	p.await("node_slow started", func(r rpcRecord) bool {
		return r["type"] == "tool_execution_start" && r["toolName"] == "node_slow"
	})
}
