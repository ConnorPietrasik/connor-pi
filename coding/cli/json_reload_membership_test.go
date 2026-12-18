package cli

import (
	"os"
	"os/exec"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// Pi's reload() discovers the extensions again (resource-loader.ts DefaultResourceLoader.reload) in JSON mode as in the others: a command that changes the extensions folder and awaits ctx.reload() leaves the extensions that are on disk loaded.

// runJSONReload runs `pig --mode json -p /act-and-reload` over a membership fixture and waits for the process to end.
func runJSONReload(t *testing.T, f membershipFixture) {
	t.Helper()
	cmd := exec.CommandContext(testbudget.Context(t), buildPigBinaryForSignalTest(t), "--mode", "json", "--no-session", "--model", "test-faux/faux-1", "-p", "/act-and-reload")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), f.env()...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pig --mode json: %v\n%s", err, out)
	}
}
