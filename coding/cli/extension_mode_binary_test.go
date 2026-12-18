//go:build linux

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Public issue #360: an extension's ctx.Mode() read "print" in the interactive TUI because the host never told the extension the run mode. Pi's ctx.mode is "tui" in the interactive UI and "rpc", "json" and "print" in those runs. These tests run the real binary in every mode with a real Go, Python and Rust extension and the Node fixture, each reporting its ctx mode from session_start.

const goModeProbeSource = `package goprobe

import (
	"os"

	sdk "github.com/Pi-in-Go/PiG/extensions/sdk"
)

func Extension() *sdk.Extension {
	ext := sdk.New("goprobe")
	ext.OnSessionStart(func(ctx sdk.Context, _ map[string]any) (any, error) {
		f, err := os.OpenFile(os.Getenv("MODE_REPORT"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		_, err = f.WriteString("go=" + ctx.Mode() + "\n")
		return nil, err
	})
	return ext
}
`

const nodeModeProbeSource = `import { appendFileSync } from "node:fs";

export default function (pi) {
  pi.on("session_start", (_event, ctx) => {
    appendFileSync(process.env.MODE_REPORT, "node=" + ctx.mode + "\n");
  });
}
`

// writeModeProbes writes each language's probe extension and returns their paths.
func writeModeProbes(t *testing.T) []string {
	t.Helper()
	var paths []string
	for _, language := range []string{"go", "node"} {
		root := filepath.Join(t.TempDir(), language+"probe")
		if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
			t.Fatal(err)
		}
		write := func(name, content string) {
			if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		switch language {
		case "go":
			write("go.mod", fmt.Sprintf("module example.com/goprobe\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.3.0\n\nreplace github.com/Pi-in-Go/PiG/extensions/sdk => %s\n", filepath.Join(fixtureSourceRoot, "extensions", "sdk")))
			write("extension.go", goModeProbeSource)
		case "node":
			write("nodeprobe.mjs", nodeModeProbeSource)
			root = filepath.Join(root, "nodeprobe.mjs")
		}
		paths = append(paths, root)
	}
	return paths
}
