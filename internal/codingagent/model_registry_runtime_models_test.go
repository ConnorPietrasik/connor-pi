package codingagent

import (
	"testing"

	"github.com/Pi-in-Go/PiG/internal/benchalloc"
)

// BenchmarkRuntimeModelsSelection projects runtime selection metadata across the
// catalog. Non-Radius built-in providers share zero-clone listings, so per-call
// allocations scale with the Radius catalog count: allocs/op is reported per
// 1,000 Radius entries (internal/benchalloc) so catalog refreshes do not move the row.
func BenchmarkRuntimeModelsSelection(b *testing.B) {
	registry := NewModelRegistry(b.TempDir())
	b.Cleanup(registry.CloseModelTasks)
	entries := len(registry.GetProviderModelData(RadiusProviderID))
	// Warm up process-wide catalog listings so standalone runs match full-package runs.
	if len(registry.RuntimeModels()) == 0 {
		b.Fatal("empty catalog")
	}
	b.Run("per-1000-entries", func(b *testing.B) {
		benchalloc.Per1000Entries(b, entries, func() {
			if len(registry.RuntimeModels()) == 0 {
				b.Fatal("empty catalog")
			}
		})
	})
}
