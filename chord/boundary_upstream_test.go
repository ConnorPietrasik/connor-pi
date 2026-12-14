package chord

// Ports packages/chord/test/boundary.test.ts: Chord depends on no Pi package outside chord/ but product-neutral helpers
// (JSON, numbers, strings, sort and watch plumbing) or a vendored third-party library under third_party/, never another
// Pi port.

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

const module = "github.com/Pi-in-Go/PiG/"

// chordHelpers are the module packages outside chord/ that Chord may link. The list is exactly what chord/... links on
// every shipped platform, so a new dependency fails here until it is named.
var chordHelpers = []string{
	"extensions/sdk/json",
	"internal/chord/chordjson",
	"internal/goroutineid",
	"internal/jsnumber",
	"internal/jv", // JavaScript number and JSON string primitives, reached through internal/jsparity
	"internal/jsparity",
	"internal/jsstring",
	"internal/sortx",        // sorts short slices with one shared copy of the sort algorithm: a stdlib-only leaf, read by internal/jsstring and chord/delta
	"internal/watchentered", // tells a watch delivery that its listener went on to a wait of the host (chord/watch_impl.go)
}

// Every shipped platform is checked, not only the host's, so a platform-only dependency cannot slip in.
func TestPackageBoundaryDoesNotDependOnPiPackagesOrFilesOutsideChord(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			command := exec.CommandContext(t.Context(), "go", "list", "-deps", "./chord/...")
			command.Dir = testenv.ModuleRoot(t)
			command.Env = append(os.Environ(), "GOOS="+goos, "CGO_ENABLED=0")
			output, err := command.Output()
			if err != nil {
				t.Fatal(err)
			}
			var violations []string
			for line := range strings.SplitSeq(strings.TrimSpace(string(output)), "\n") {
				path, ok := strings.CutPrefix(line, module)
				if !ok || path == "chord" || strings.HasPrefix(path, "chord/") || slices.Contains(chordHelpers, path) {
					continue
				}
				violations = append(violations, path)
			}
			if len(violations) > 0 {
				t.Fatalf("chord links %v", violations)
			}
		})
	}
}
