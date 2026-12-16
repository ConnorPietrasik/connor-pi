package runtimecell

import (
	"testing"
)

func TestPackedRunnerName(t *testing.T) {
	tests := []struct {
		language, want string
	}{
		{"python", "runner.py"},
		{"go", "runner"},
		{"rust", "runner"},
		{"lisp", "runner"},
		{"unknown", "runner"},
	}
	for _, test := range tests {
		if got := packedRunnerName(test.language); got != test.want {
			t.Errorf("packedRunnerName(%q) = %q, want %q", test.language, got, test.want)
		}
	}
}
