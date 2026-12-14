//go:build !pig_strip_node_extensions

package subprocess

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Spawning a Node extension runs node directly, with exactly the arguments the
// published launcher script would exec, instead of a shell that forks a
// dirname process before exec'ing node. The command line holds the runtime's
// bootstrap entry and no --import, so process.execArgv in the extension is empty
// as in Pi (issue #517). The cache root contains a space, as CI's TEMP does.
func TestNodeLauncherSpawnsNodeDirectlyWithLauncherArguments(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "cache root with spaces")
	src := filepath.Join(t.TempDir(), "direct.mjs")
	if err := os.WriteFile(src, []byte("export default function () {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := NewBuilderWithConfigRoot(root, root).Build("direct", src)
	if err != nil {
		t.Fatal(err)
	}

	cmd := buildExtCommand(context.Background(), result.BinaryPath, "")
	if cmd.Path != node {
		t.Fatalf("spawned %s, want node (%s) without the launcher shell", cmd.Path, node)
	}
	runtimeDir := result.BinaryPath + ".runtime"
	want := []string{filepath.Join(runtimeDir, "node-cli.mjs"), src}
	if !slices.Equal(cmd.Args[1:], want) {
		t.Fatalf("direct node args = %q, want %q", cmd.Args[1:], want)
	}

	// The bootstrap registers the loader before it imports the entry: the pi-ai alias resolves only through the registered hooks.
	loaderURL := nodePathToFileURLs(t, node, filepath.Join(runtimeDir, "register-loader.mjs"))[0]
	probe := exec.Command(node, "--import", loaderURL,
		"--input-type=module", "--eval", `import { Type } from "@earendil-works/pi-ai"; if (typeof Type.Object !== "function") process.exit(1);`)
	if output, err := probe.CombinedOutput(); err != nil {
		t.Fatalf("node --import %s: %v\n%s", loaderURL, err, output)
	}
}

// nodeFileURL must produce the href Node's url.pathToFileURL produces for the
// same path, so every --import value names the file Node would name.
func TestNodeFileURLMatchesNodePathToFileURL(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	base := filepath.Join(t.TempDir(), "dir with spaces")
	paths := []string{
		filepath.Join(base, "register-loader.mjs"),
		filepath.Join(base, "é 日本", "x.mjs"),
		filepath.Join(base, "a#b%c[d]e^f~g{h}i`j!k$l&m'n(o)p+q,r;s=t@u", "x.mjs"),
		filepath.Join(base, "a", "..", "b", ".", "c.mjs"),
		base + string(filepath.Separator),
		"relative dir" + string(filepath.Separator) + "x.mjs",
	}
	paths = append(paths, filepath.Join(base, `quote"less<greater>question?pipe|back\slash`, "x.mjs"), filepath.Join(base, "tab\tnewline\ncr\rdel\x7f"))
	want := nodePathToFileURLs(t, node, paths...)
	for i, path := range paths {
		got, err := nodeFileURL(path)
		if err != nil {
			t.Fatalf("nodeFileURL(%q): %v", path, err)
		}
		if got != want[i] {
			t.Errorf("nodeFileURL(%q) = %q, want Node's %q", path, got, want[i])
		}
	}
}

// nodePathToFileURLs returns url.pathToFileURL(path).href for each path, as
// computed by the node binary under test.
func nodePathToFileURLs(t *testing.T, node string, paths ...string) []string {
	t.Helper()
	input, err := json.Marshal(paths)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "--input-type=module", "--eval",
		`import { pathToFileURL } from "node:url"; import { readFileSync } from "node:fs"; process.stdout.write(JSON.stringify(JSON.parse(readFileSync(0, "utf8")).map((p) => pathToFileURL(p).href)));`)
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("node pathToFileURL: %v", err)
	}
	var hrefs []string
	if err := json.Unmarshal(output, &hrefs); err != nil || len(hrefs) != len(paths) {
		t.Fatalf("node pathToFileURL output %q: %v", output, err)
	}
	return hrefs
}

func TestNodeLauncherArtifactDoesNotRequirePOSIXShell(t *testing.T) {
	src := filepath.Join(t.TempDir(), "portable.mjs")
	if err := os.WriteFile(src, []byte("export default function () {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := NewBuilderWithConfigRoot(t.TempDir(), t.TempDir()).Build("portable", src)
	if err != nil {
		t.Fatal(err)
	}
	artifact, err := os.ReadFile(result.BinaryPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(string(artifact), "#!/bin/sh") {
		t.Fatalf("node launcher still requires /bin/sh:\n%s", artifact)
	}
}

// An artifact without a recorded Node entry is still executed as-is.
func TestBuildExtCommandRunsOtherArtifactsAsIs(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bin")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if cmd := buildExtCommand(context.Background(), bin, "go"); cmd.Path != bin {
		t.Fatalf("spawned %s, want %s", cmd.Path, bin)
	}
}

// The bootstrap reaches cli.mjs and cell.mjs through relative specifiers, so a runtime tree under a directory whose name holds URL
// specials (space, #, %, a non-ASCII letter) still starts: each script answers its own usage line, which only the script's own
// code writes, and the loader hooks it registers serve the pi-ai alias to the entry the bootstrap runs.
func TestNodeBootstrapStartsInADirectoryWithURLSpecials(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "space # percent% é")
	src := filepath.Join(t.TempDir(), "specials.mjs")
	if err := os.WriteFile(src, []byte("export default function () {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := NewBuilderWithConfigRoot(root, root).Build("specials", src)
	if err != nil {
		t.Fatal(err)
	}
	runtimeDir := result.BinaryPath + ".runtime"
	for script, usage := range map[string]string{"node-cli.mjs": "usage: node cli.mjs <extension-entry>", "node-cell.mjs": "Node cell manifest is required"} {
		cmd := exec.CommandContext(t.Context(), node, filepath.Join(runtimeDir, script))
		output, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(output), usage) {
			t.Errorf("%s: err = %v, output %q, want a failure that says %q", script, err, output, usage)
		}
	}
}
