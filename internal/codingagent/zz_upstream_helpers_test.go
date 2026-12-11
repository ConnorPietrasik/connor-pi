// SPDX-License-Identifier: MIT

package codingagent

import (
	"encoding/json"
	"fmt"
	"github.com/Pi-in-Go/PiG/internal/jsstring"
)

func firstFrameDifference(got, want [][]string) string {
	for f := range min(len(got), len(want)) {
		for l := range max(len(got[f]), len(want[f])) {
			var g, w string
			if l < len(got[f]) {
				g = got[f][l]
			}
			if l < len(want[f]) {
				w = want[f][l]
			}
			if g != w {
				return fmt.Sprintf("frame %d line %d:\n  pig %q\n  Pi  %q", f, l, g, w)
			}
		}
	}
	return "frames equal"
}

func piJSONLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = asPiJSON(line)
	}
	return out
}

func asPiJSON(text string) string {
	encoded, err := jsstring.MarshalJSON(text)
	if err != nil {
		return text
	}
	var decoded string
	if json.Unmarshal(encoded, &decoded) != nil {
		return text
	}
	return decoded
}
