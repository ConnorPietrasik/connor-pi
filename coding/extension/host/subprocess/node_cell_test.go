package subprocess

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// N8 (docs/additive-features.md D20; blog-pack EXTENSION-ARCH.md item N8):
// TS/JS extensions must share one Node process (a "Node cell") like upstream
// Pi's loader.ts/runner.ts, instead of one Node process per extension. These
// tests gate that work: TestNodeCellHostsFiveExtensionsInOneProcess,
// TestNodeCellRegistrationOrderMatchesConfigOrder, and
// TestNodeCellReloadKeepsOneProcessForAllExtensions must fail on main before
// the Node-cell fix lands.

// nodeCellTrivialExtension writes a minimal TS/JS extension at path that
// registers one tool (named toolName) answering with toolName, so the test
// can prove both "loaded" and "answers a call" per extension.
func nodeCellTrivialExtension(t testing.TB, path, toolName string) {
	t.Helper()
	src := fmt.Sprintf(`export default function (pi) {
  pi.registerTool({
    name: %[1]q,
    label: %[1]q,
    description: "trivial node-cell probe tool",
    parameters: {type: "object", properties: {}},
    async execute() { return {content: [{type: "text", text: %[1]q}]}; },
  });
}
`, toolName)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

// nodeCellOrderedExtension is like nodeCellTrivialExtension, but it also
// synchronously appends its own name to orderLog at module-evaluation time,
// before registerTool runs. That captures the true in-process registration
// order (as Pi's loader.ts iterates configs), independent of any later,
// possibly re-sorted, reporting order.
func nodeCellOrderedExtension(t testing.TB, path, name, orderLog string) {
	t.Helper()
	src := fmt.Sprintf(`import fs from "node:fs";
fs.appendFileSync(%[2]q, %[1]q + "\n");
export default function (pi) {
  pi.registerTool({
    name: %[1]q,
    label: %[1]q,
    description: "order probe tool",
    parameters: {type: "object", properties: {}},
    async execute() { return {content: [{type: "text", text: %[1]q}]}; },
  });
}
`, name, orderLog)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

// nodeCellThrowingExtension writes a TS/JS extension that throws synchronously
// while loading, matching Pi's loader.ts continue-on-error contract: one
// extension's load failure must not block the others.
func nodeCellThrowingExtension(t testing.TB, path string) {
	t.Helper()
	src := "export default function () { throw new Error(\"node-cell-boom\"); }\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

// nodeCellProcessesForMarker lists real Node processes using a test-unique path marker, independently of the host's process registry.
func nodeCellProcessesForMarker(t testing.TB, marker string) []int {
	t.Helper()
	out, err := nodeCellProcessSnapshot(func(name string, args ...string) ([]byte, error) {
		return exec.Command(name, args...).Output()
	})
	if err != nil {
		t.Fatalf("list Node processes: %v", err)
	}
	var pids []int
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(line, marker) {
			continue
		}
		// The Bun row of the runtime matrix (PIG_TS_RUNTIME=bun) starts the same runtime tree with Bun.
		if !strings.Contains(line, "node") && !strings.Contains(line, "bun") {
			continue
		}
		fields := strings.SplitN(line, " ", 2)
		if len(fields) == 0 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		pids = append(pids, pid)
	}
	return pids
}

func nodeCellRequireNode(t testing.TB) {
	t.Helper()
	testenv.RequireSubprocess(t, "node-cell")
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatalf("node is required for the Node-cell fixture: %v", err)
	}
}
