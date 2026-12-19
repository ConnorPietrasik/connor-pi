package ai

import (
	"runtime"
)

// requestBuildCost returns the mean allocations and allocated bytes of one build. The allocation count alone misses a copy of the history per message: that is one allocation whose size grows with the history.
func requestBuildCost(build func()) (allocs, bytes float64) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	const runs = 3
	build()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range runs {
		build()
	}
	runtime.ReadMemStats(&after)
	return float64(after.Mallocs-before.Mallocs) / runs, float64(after.TotalAlloc-before.TotalAlloc) / runs
}
