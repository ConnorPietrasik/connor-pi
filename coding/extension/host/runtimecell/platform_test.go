package runtimecell

import (
	"testing"
)

func TestPackedRunnerNameByPlatform(t *testing.T) {
	tests := []struct {
		goos, language, want string
	}{
		{"windows", "go", "runner.exe"},
		{"linux", "go", "runner"},
	}
	for _, test := range tests {
		if got := packedRunnerName(test.goos, test.language); got != test.want {
			t.Errorf("packedRunnerName(%q, %q) = %q, want %q", test.goos, test.language, got, test.want)
		}
	}
}
