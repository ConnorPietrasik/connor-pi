//go:build !pig_strip_node_extensions

package subprocess

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// BenchmarkFactoryCacheThroughNodeHost includes source-host startup, the inner loader case and joined shutdown with a warm artifact cache.
func BenchmarkFactoryCacheThroughNodeHost(b *testing.B) {
	nodeCellRequireNode(b)
	testenv.PathOf(b, "node")
	entry := filepath.Join(findModuleRoot(b), "test/parity/scenarios/extensions-runtime/testdata/factory-cache/probe.mjs")
	for _, mode := range []string{"same-cwd", "direct", "reload", "cross-cwd"} {
		b.Run(mode, func(b *testing.B) {
			root, cache := b.TempDir(), b.TempDir()
			b.Setenv("PIG_FACTORY_CACHE_ROOT", root)
			b.Setenv("PIG_FACTORY_CACHE_CASE", mode)
			b.Setenv("PIG_FACTORY_CACHE_DIST", "")
			run := func() {
				host := NewHostWithConfigRoot(root, cache)
				loaded, failures := host.LoadAll(b.Context(), []ExtConfig{{Name: "cache-probe", Source: entry, Enabled: true}})
				host.Shutdown("benchmark done")
				if len(failures) != 0 || len(loaded) != 1 {
					b.Fatalf("loaded=%v failures=%v", loaded, failures)
				}
			}
			run()
			b.ReportAllocs()
			for b.Loop() {
				run()
			}
		})
	}
}

// The direct-load and reload cases also exercise the main Go Host, using an append-only evaluation trace because separate runtime processes do not share globalThis.
func TestHostUncachedFactoryModuleEvaluation(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"direct", "reload"} {
		t.Run(mode, func(t *testing.T) {
			nodeCellRequireNode(t)
			root := t.TempDir()
			trace := filepath.Join(root, "evaluations.log")
			entry := filepath.Join(root, "counting.ts")
			write(t, entry, fmt.Sprintf(`import { appendFileSync } from "node:fs";
appendFileSync(%q, "module\n");
export default function() { appendFileSync(%q, "factory\n"); }
`, trace, trace))
			host := NewHost(root)
			t.Cleanup(func() { host.Shutdown("test done") })
			config := ExtConfig{Name: "counting", Source: entry, Enabled: true}
			first, err := host.Load(t.Context(), config)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "direct" {
				// .upstream/v0.87.1/packages/coding-agent/test/suite/regressions/extension-factory-cache.test.ts:83
				second, err := host.Load(t.Context(), config)
				if err != nil {
					t.Fatal(err)
				}
				if first == second {
					t.Fatal("direct load reused the extension instance")
				}
			} else {
				// .upstream/v0.87.1/packages/coding-agent/test/suite/regressions/extension-factory-cache.test.ts:95
				host.SetConfigLoader(func() ([]ExtConfig, error) { return []ExtConfig{config}, nil })
				if loaded, err := host.Reload(t.Context()); err != nil || len(loaded) != 1 {
					t.Fatalf("reload=%v error=%v", loaded, err)
				}
			}
			got, err := os.ReadFile(trace)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != "module\nfactory\nmodule\nfactory\n" {
				t.Fatalf("module/factory evaluation order=%q", got)
			}
		})
	}
}
