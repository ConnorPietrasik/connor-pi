//go:build !pig_strip_node_extensions

package subprocess

import (
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

func BenchmarkFailedFactoryAPIThroughNodeCell(b *testing.B) {
	nodeCellRequireNode(b)
	testenv.PathOf(b, "node")
	fixtures := filepath.Join(findModuleRoot(b), "test/parity/scenarios/extensions-runtime/testdata/factory-failure")
	root, cache := b.TempDir(), b.TempDir()
	configs := []ExtConfig{
		{Name: "failing", Source: filepath.Join(fixtures, "failing.mjs"), Enabled: true},
		{Name: "survivor", Source: filepath.Join(fixtures, "survivor.mjs"), Enabled: true},
	}
	run := func() {
		host := NewHostWithConfigRoot(root, cache)
		loaded, failures := host.LoadAll(b.Context(), configs)
		host.Shutdown("benchmark complete")
		if len(failures) != 1 || len(loaded) != 1 || loaded[0].Name != "survivor" {
			b.Fatalf("loaded=%v failures=%v", loaded, failures)
		}
	}
	run()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}
