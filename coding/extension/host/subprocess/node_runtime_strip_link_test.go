package subprocess

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// stripGoList runs `go list [-tags tags] args...` from this package's module.
func stripGoList(t *testing.T, tags string, args ...string) []string {
	t.Helper()
	if testing.Short() {
		t.Skip("go list of cmd/pig in -short mode")
	}
	cmd := []string{"list"}
	if tags != "" {
		cmd = append(cmd, "-tags", tags)
	}
	out, err := exec.Command("go", append(cmd, args...)...).Output()
	if err != nil {
		t.Fatalf("go %s: %v", strings.Join(append(cmd, args...), " "), err)
	}
	return strings.Fields(string(out))
}

// skipWithoutNodeExtensions skips a test that runs a Node extension in a
// build or process without the node-extensions feature (D92).
func skipWithoutNodeExtensions(t testing.TB) {
	t.Helper()
	testenv.RequireSubprocess(t, "node-extension")
	if err := nodeRuntimeUnavailable(); err != nil {
		t.Skip(err)
	}
}

// The node-extensions tag no longer removes a runtime archive, because PiG embeds none. What it still selects is
// ai's zstd fallback: Codex request bodies are compressed by klauspost in every other build (ai/zstd_codex.go).
// A cmd/pig links the decoder anyway through the docs bundle, the changelog and the SDK bundles, so what this
// guards is a Piglet Binary that strips those too; see TestFullStripBuildOfCmdPigLinksNoZstd.
func TestStripNodeExtensionsSelectsTheRawZstdFallback(t *testing.T) {
	const runtimeTag = "pig_strip_node_extensions"
	const zstd = "github.com/klauspost/compress/zstd"
	const pkg = "github.com/Pi-in-Go/PiG/ai"
	if stock := stripGoList(t, "", "-deps", pkg); !slices.Contains(stock, zstd) {
		t.Errorf("the stock ai package does not link %s", zstd)
	}
	if stripped := stripGoList(t, runtimeTag, "-deps", pkg); slices.ContainsFunc(stripped, func(p string) bool { return p == zstd || strings.HasPrefix(p, zstd+"/") }) {
		t.Errorf("a %s build of the ai package links %s", runtimeTag, zstd)
	}
}

// D92: a cmd/pig built with every Piglet strip tag links no zstd decoder. Each zstd frame (the Node runtime pack, the docs
// bundle, the changelog, the SDK bundles) is stripped by some tag, so the decoder goes with the last of them.
func TestFullStripBuildOfCmdPigLinksNoZstd(t *testing.T) {
	if testing.Short() {
		t.Skip("go run and go list of cmd/pig in -short mode")
	}
	const zstd = "github.com/klauspost/compress/zstd"
	out, err := exec.Command("go", "run", "github.com/Pi-in-Go/PiG/coding/piglet/internal/genstripids", "-print-tags").Output()
	if err != nil {
		t.Fatalf("genstripids -print-tags: %v", err)
	}
	tags := strings.TrimSpace(string(out))
	if tags == "" {
		t.Fatal("genstripids printed no tags")
	}
	if stripped := stripGoList(t, tags, "-deps", "github.com/Pi-in-Go/PiG/cmd/pig"); slices.ContainsFunc(stripped, func(p string) bool { return p == zstd || strings.HasPrefix(p, zstd+"/") }) {
		t.Errorf("a cmd/pig built with every strip tag links %s", zstd)
	}
}
