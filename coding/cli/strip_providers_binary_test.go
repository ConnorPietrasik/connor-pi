package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// apiStripTag is the build tag that compiles api out of a Piglet Binary.
func apiStripTag(t *testing.T, api ai.API) string {
	t.Helper()
	if !slices.Contains(ai.StrippableAPIs(), api) {
		t.Fatalf("%s is not a strippable API", api)
	}
	return pigstrip.Tag(string(api))
}

// countLinkedWithPrefix counts the packages in deps whose import path starts with one of prefixes.
func countLinkedWithPrefix(deps []string, prefixes ...string) int {
	n := 0
	for _, dep := range deps {
		for _, prefix := range prefixes {
			if strings.HasPrefix(dep, prefix) {
				n++
				break
			}
		}
	}
	return n
}
