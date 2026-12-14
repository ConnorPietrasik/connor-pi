package piglet

import (
	"strings"
	"testing"
)

func TestClassifyLocationNamesTheSystemPigletDirectory(t *testing.T) {
	if dir := SystemPigletsDir(); dir != "" {
		if got := classifyLocation(dir); got != "system" {
			t.Fatalf("classifyLocation(%q) = %q, want system", dir, got)
		}
	}
	if got := classifyLocation("/etc/elsewhere"); got != "unknown" {
		t.Fatalf("classifyLocation(/etc/elsewhere) = %q, want unknown", got)
	}
}

// The usage lists the system Piglet directory only where the platform searches one.
func TestPigletHelpListsTheSystemDirectoryOnlyWhereItIsSearched(t *testing.T) {
	const line = "/etc/pig/piglets/     system"
	if got := pigletUsageFor("/etc/pig/piglets"); !strings.Contains(got, line) {
		t.Fatalf("usage omits the system directory:\n%s", got)
	}
	if got := pigletUsageFor(""); strings.Contains(got, line) || !strings.Contains(got, "~/.pig/piglets/       user") {
		t.Fatalf("usage without a system directory:\n%s", got)
	}
}
