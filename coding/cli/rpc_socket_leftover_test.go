package cli

import (
	"os"
	"strings"
	"testing"
	"time"
)

// socketProbeNode is the probe of the socket-directory tests: one line when its factory runs, which is the moment the
// pig has loaded its extensions and bound its socket.
const socketProbeNode = `import { appendFileSync, mkdirSync } from "node:fs";
import { join } from "node:path";

export default function (pi) {
  mkdirSync(process.env.RELOAD_PROBE_LOG, { recursive: true });
  appendFileSync(join(process.env.RELOAD_PROBE_LOG, "lo_a.log"), "factory\n");
}
`

// awaitProbeLines waits for count lines in logPath and returns them.
func awaitProbeLines(t *testing.T, logPath string, count int, wait time.Duration) []string {
	t.Helper()
	deadline := time.Now().Add(wait)
	for {
		text := strings.TrimRight(string(mustReadFile(logPath)), "\n")
		lines := strings.Split(text, "\n")
		if text != "" && len(lines) >= count {
			return lines
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s holds %d lines, want %d:\n%s", logPath, len(lines), count, text)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// directoryNames lists the entries of dir by name, sorted.
func directoryNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	return names
}
