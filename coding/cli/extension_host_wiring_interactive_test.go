//go:build linux

package cli

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// waitReportLines polls report until it holds at least n lines and returns them.
func waitReportLines(t *testing.T, report string, n int, output *ptyOutput) []string {
	t.Helper()
	deadline := time.Now().Add(testbudget.Wait(t))
	for {
		if data, err := os.ReadFile(report); err == nil {
			if lines := strings.Split(strings.TrimSpace(string(data)), "\n"); strings.TrimSpace(string(data)) != "" && len(lines) >= n {
				return lines
			}
		}
		if time.Now().After(deadline) {
			data, _ := os.ReadFile(report)
			t.Fatalf("interactive mode wrote %q, want %d lines; screen tail: %q", data, n, tail(output.since(0), 1500))
		}
		time.Sleep(50 * time.Millisecond)
	}
}
