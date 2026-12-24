// SPDX-License-Identifier: MIT

package testenv

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ratioGate matches an `if <measured> > <n>*<measured>` comparison, the shape
// of a timing ratio gate. The second operand being `time` (an absolute
// duration such as `20*time.Second`) is a hang guard, not a ratio, and is
// excluded by the caller.
var ratioGate = regexp.MustCompile(`if\s+([A-Za-z_][A-Za-z0-9_]*)\s*>\s*(\d+)\*([A-Za-z_][A-Za-z0-9_]*)`)

// TestTimingGatesAreListed keeps every timing ratio gate in the root module
// behind TimingGate or TimingGateFatal: a test that measures durations with
// time.Since and asserts on a ratio of two of them must call one of them, so
// PIG_PERF_TIMING_REPORT_ONLY can demote it on a loaded machine. A raw
// t.Fatalf on a ratio fails under parallel load with no way to report only.
// Allocation and byte ratios are counts, not timings, and stay blocking
// without this function; they do not measure with time.Since.
func TestTimingGatesAreListed(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	skip := map[string]bool{".git": true, "tmp": true, "extensions": true, "examples": true}
	var offenders []string
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skip[d.Name()] || (d.Name() == "testenv" && filepath.Dir(path) == filepath.Join(root, "internal")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.Contains(string(src), "time.Since(") || strings.Contains(string(src), "TimingGate") {
			return nil
		}
		for line := range strings.SplitSeq(string(src), "\n") {
			if m := ratioGate.FindStringSubmatch(line); m != nil && m[3] != "time" {
				offenders = append(offenders, filepath.ToSlash(path)+": "+strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, offender := range offenders {
		t.Error("timing ratio gate without TimingGate: " + offender)
	}
}
