package cli

import (
	"testing"

	"github.com/Pi-in-Go/PiG/coding"
)

// main.ts:753 passes `extensionFlagValues: parsed.unknownFlags`, a Map in command-line order, and a repeated flag keeps
// its first position with its last value.
func TestExtensionFlagValuesKeepCommandLineOrder(t *testing.T) {
	flags := parseArgs([]string{"--zeta", "--piglet", "p", "--plan", "fast", "--unsafe-host", "--alpha=1", "--zeta=z"})
	want := []coding.ExtensionFlagValue{{Name: "zeta", Value: "z"}, {Name: "piglet", Value: "p"}, {Name: "plan", Value: "fast"}, {Name: "unsafe-host", Value: true}, {Name: "alpha", Value: "1"}}
	got := flags.extensionFlagValues()
	if len(got) != len(want) {
		t.Fatalf("values = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("value %d = %v, want %v", i, got[i], want[i])
		}
	}
}
