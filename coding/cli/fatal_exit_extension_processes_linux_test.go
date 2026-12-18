//go:build linux

package cli

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/codingagent/tools"
)

// sendSlashCommand clears the editor, types command, waits for the editor row to render command,
// dismisses any autocomplete popup with Escape (matching autocomplete parity scenarios 14..19), and
// submits with Enter. Waiting for the popup row ("→ <cmd>") can hang under load when the command
// lands before setupAutocompleteProvider finishes or without opening a menu; Escape cancels any
// open or in-flight autocomplete request (editor.ts cancelAutocomplete) and is a no-op when idle
// with no popup open, so Enter always submits the literal editor text without stale completion.
func sendSlashCommand(t *testing.T, p *interactivePig, command string, budget time.Duration) time.Time {
	t.Helper()
	mark := p.output.mark()
	p.send("\x15" + command)
	deadline := time.Now().Add(budget)
	for !screenHasExactEditorLine(p.output.since(mark), command) {
		if time.Now().After(deadline) {
			t.Fatalf("editor never showed %q; screen tail: %q", command, tail(p.output.since(mark), 1500))
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Send Escape and wait past StdinBuffer's 10 ms defaultEscapeTimeout plus one remote-editor
	// ui.editor.input round-trip so cancelAutocomplete() runs before Enter arrives (and never
	// pairs ESC + CR into Alt+Enter / newline).
	p.send("\x1b")
	time.Sleep(100 * time.Millisecond)
	typed := time.Now()
	p.send("\r")
	return typed
}

// screenHasExactEditorLine reports whether any stripped screen row holds exactly command.
// The TUI updates individual rows in place with CSI row;col H and CSI 2K rather than newlines,
// so split on CSI 2K before stripping ANSI sequences to isolate each painted row.
func screenHasExactEditorLine(raw []byte, command string) bool {
	for segment := range bytes.SplitSeq(raw, []byte("\x1b[2K")) {
		for line := range strings.SplitSeq(string(tools.StripANSI(segment)), "\n") {
			if strings.TrimSpace(strings.TrimSuffix(line, "\r")) == command {
				return true
			}
		}
	}
	return false
}

// staleMenuSymptom reports a garbled prompt submitted when Enter met an earlier prefix's autocomplete menu.
func staleMenuSymptom(screen string) string {
	for _, garbled := range []string{"/nname", "/nesettings", "/arsettings"} {
		if strings.Contains(screen, garbled) {
			return garbled
		}
	}
	return ""
}

// processRunning reports whether pid is a process that has not ended: a zombie has ended and only waits to be reaped.
func processRunning(pid int) bool {
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return false
	}
	for line := range strings.SplitSeq(string(status), "\n") {
		if state, ok := strings.CutPrefix(line, "State:"); ok {
			state = strings.TrimSpace(state)
			return !strings.HasPrefix(state, "Z") && !strings.HasPrefix(state, "X")
		}
	}
	return true
}
