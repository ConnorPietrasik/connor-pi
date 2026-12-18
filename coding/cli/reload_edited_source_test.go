package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// reloadSourceProbe is one extension whose factory logs the version its helper source file defines and whose /rl command awaits the reload. entry is the path that -e names and version the file the test edits, both relative to the probe directory; build is the longest a cold build of the probe may take.
type reloadSourceProbe struct {
	name    string
	files   map[string]string
	entry   string
	version string
	build   time.Duration
}

// probeWait is the hang bound for a probe whose cold build may take up to build: the test budget, or build when that is longer, capped below the test's deadline as the budget is.
func probeWait(t *testing.T, build time.Duration) time.Duration {
	t.Helper()
	wait := testbudget.Wait(t)
	if build <= wait {
		return wait
	}
	deadline, hasDeadline := t.Deadline()
	capped, err := testbudget.Resolve(strconv.FormatInt(int64(build/time.Second), 10), time.Until(deadline), hasDeadline)
	if err != nil {
		t.Fatal(err)
	}
	return capped
}

// awaitReloadLog waits up to wait until the probe log holds line.
func awaitReloadLog(t *testing.T, logPath, line string, wait time.Duration) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for !strings.Contains(string(mustReadFile(logPath)), line) {
		if time.Now().After(deadline) {
			t.Fatalf("the probe never logged %q; log:\n%s", line, mustReadFile(logPath))
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// rustHome is key=<value> for a cargo or rustup home: the environment's, or the default under the real home, for a test that
// passes a fresh HOME.
func rustHome(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return key + "=" + value
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return key + "="
	}
	return key + "=" + filepath.Join(home, fallback)
}
