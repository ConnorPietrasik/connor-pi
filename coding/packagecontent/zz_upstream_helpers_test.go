// SPDX-License-Identifier: MIT

package packagecontent

import (
	"testing"
)

func mustApplyPatterns(t testing.TB, allPaths, patterns []string, baseDir string, kind Kind) []string {
	t.Helper()
	kept, err := ApplyPatterns(allPaths, patterns, baseDir, kind)
	if err != nil {
		t.Fatal(err)
	}
	return kept
}

func mustAutoloadStates(t testing.TB, allPaths, patterns []string, baseDir string, kind Kind) []PatternState {
	t.Helper()
	states, err := ApplyAutoloadDisabledPatterns(allPaths, patterns, baseDir, kind)
	if err != nil {
		t.Fatal(err)
	}
	return states
}

func mustResourceEnabled(t testing.TB, relativePath string, patterns []string) bool {
	t.Helper()
	enabled, err := ResourceEnabled(relativePath, patterns)
	if err != nil {
		t.Fatal(err)
	}
	return enabled
}
