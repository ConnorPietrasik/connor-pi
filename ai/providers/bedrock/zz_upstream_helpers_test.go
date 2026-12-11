// SPDX-License-Identifier: MIT

package bedrock

import (
	"os"
	"strings"
	"testing"
)

func withoutAWSEnvironment(environment []string) []string {
	kept := make([]string, 0, len(environment))
	for _, entry := range environment {
		if !strings.HasPrefix(entry, "AWS_") {
			kept = append(kept, entry)
		}
	}
	return kept
}

func clearAWSEnvironment(t *testing.T) {
	t.Helper()
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(name, "AWS_") {
			continue
		}
		t.Setenv(name, "") // registers the restore; the variable must then be unset, not empty
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
}
