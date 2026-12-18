package pigletbuild

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// writeNodePiglet writes a Piglet whose only extension is a TypeScript
// directory extension: a tool the faux model calls (echo_bridge, through a
// relative import) and a command that writes a file in the working directory.
func writeNodePiglet(t *testing.T, root, extra string) string {
	t.Helper()
	writeFiles(t, map[string]string{
		filepath.Join(root, "greeter", "lib", "echo.ts"): "export function echo(text: string): string {\n  return `NODE-BINARY-ECHO ${text}`;\n}\n",
		filepath.Join(root, "greeter", "index.ts"): `import { readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { echo } from "./lib/echo.ts";

export default function (pi: any) {
  pi.registerTool({
    name: "echo_bridge",
    label: "Echo",
    description: "Echo text back",
    parameters: { type: "object", properties: { text: { type: "string" } }, required: ["text"] },
    execute: async (_id: string, params: { text: string }) => ({ content: [{ type: "text", text: echo(params.text) }], details: {} }),
  });
  pi.registerCommand("node-mark", {
    description: "write node-mark.txt in the working directory",
    handler: async (args: string) => { writeFileSync("node-mark.txt", ` + "`NODE-MARK ${args}`" + `); },
  });
  pi.registerCommand("node-links", {
    description: "write node-links.txt with what each path named in args reads through the extension's links",
    handler: async (args: string) => {
      const here = dirname(fileURLToPath(import.meta.url));
      writeFileSync("node-links.txt", args.split(" ").map((path) => readFileSync(join(here, path), "utf8").trim()).join("|"));
    },
  });
}
`,
		filepath.Join(root, "nodebin.yaml"): "name: nodebin\nextensions:\n  - name: greeter\n    origins: [local:./greeter]\n" + extra,
	})
	return filepath.Join(root, "nodebin.yaml")
}

// isolateBuildHome points the build's PiG and user homes at root.
func isolateBuildHome(t *testing.T, root string) {
	t.Helper()
	t.Setenv("PIG_HOME", filepath.Join(root, "home"))
	testenv.SetHome(t, filepath.Join(root, "home"))
	t.Setenv("GOFLAGS", strings.TrimSpace(os.Getenv("GOFLAGS")+" -modcacherw"))
}

// strip.features: [node-extensions] with a Node extension reaches its documented conflict.
func TestNodeExtensionStripConflictNamesTheStripEntry(t *testing.T) {
	root := t.TempDir()
	isolateBuildHome(t, root)
	path := writeNodePiglet(t, root, "strip:\n  features: [node-extensions]\n")
	var stdout, stderr strings.Builder
	code := runBuild([]string{path, "--format", "binary", "--builder", "native", "--out", filepath.Join(root, nativeBinaryName("pig-nodebin"))}, &stdout, &stderr)
	want := "strip.features names node-extensions, but the Piglet Binary runs extension cell"
	if code == 0 || !strings.Contains(stderr.String(), want) {
		t.Fatalf("build exit %d, want the strip conflict %q\nstderr:\n%s", code, want, stderr.String())
	}
}

// nativeBinaryName is the --out name of a native Piglet Binary: Windows rejects an output without an executable extension
// (nativeArtifactPath), so a build test that names its output adds .exe there.
func nativeBinaryName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
