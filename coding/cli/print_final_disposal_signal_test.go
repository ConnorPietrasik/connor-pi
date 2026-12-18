//go:build linux

package cli

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// awaitExitLogLine waits until exit.log holds a line with want: the process has taken that signal in. It stops early when the process has ended.
func awaitExitLogLine(t *testing.T, agentDir, want string, waited <-chan error) {
	t.Helper()
	deadline := time.Now().Add(testbudget.Wait(t))
	for {
		if data, _ := os.ReadFile(codingagent.ExitLogPath(agentDir)); strings.Contains(string(data), want) {
			return
		}
		select {
		case err := <-waited:
			t.Fatalf("process ended (%v) before exit.log said %q", err, want)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("exit.log never said %q", want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
