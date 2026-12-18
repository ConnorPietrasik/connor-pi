package ai

// allocatedBytes measures the heap a workload allocates. The allocation-scaling
// tests use it; it lived in an Anthropic scaling test that this fork removed, so
// it moved here rather than take those tests with it.

import "runtime"

func allocatedBytes(work func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	work()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}
