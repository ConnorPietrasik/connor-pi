// SPDX-FileCopyrightText: Copyright Hewlett Packard Enterprise Development LP
// SPDX-License-Identifier: MIT

package counts

import "strconv"

// implOf names the build as the count gate's cells do.
var implOf = map[string]string{"native": "native"}

// exported are the counts this package adds to the cells of the count baseline (which counts rows, crossings, the heap and the
// allocator's own totals itself), by metric. The calls of the allocator that replay counts by
// name are a different quantity from the runtime's own totals (requested bytes, not blocks), so they have names of their own.
var exported = map[string]string{
	"liveGrowthPerTurn": "liveGrowthPerTurn", "allocCalls": "allocCalls", "allocRequestedBytes": "allocRequestedBytes", "gcCycles": "gcCycles",
}

// Cells turns the phases of a size into the flattened cells of the count baseline: "impl/size" to "cold.metric" and
// "warm.metric". Only the counts that replay measures and the contract's own counters do not are exported; "turns" and the
// per-interval gauges stay in the report.
func Cells(size int, phases map[string]Metrics) map[string]map[string]int64 {
	out := map[string]map[string]int64{}
	for phase, metrics := range phases {
		for name, v := range metrics {
			scope, metric := split(name)
			want, ok := exported[metric]
			impl := implOf[scope]
			if !ok || impl == "" {
				continue
			}
			cell := impl + "/" + strconv.Itoa(size)
			if out[cell] == nil {
				out[cell] = map[string]int64{}
			}
			out[cell][phase+"."+want] = v
		}
	}
	return out
}

func split(name string) (scope, metric string) {
	for i := range len(name) {
		if name[i] == '.' {
			return name[:i], name[i+1:]
		}
	}
	return "", name
}
