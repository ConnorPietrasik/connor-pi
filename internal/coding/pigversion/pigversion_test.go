package pigversion

import (
	"regexp"
	"testing"
)

// PigVersion is what `make set-version` writes and what release tags carry, so
// it must stay a plain release version: semver comparison, the Piglet
// compatibility check, and self-update all order by it.
func TestPigVersionIsAReleaseVersion(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(PigVersion) {
		t.Fatalf("PigVersion = %q, want a release version like 0.9.5", PigVersion)
	}
}

// Version is the one string the binary reports, so it carries no build
// metadata that would name something a user cannot look up.
func TestVersionIsPigVersion(t *testing.T) {
	if Version != PigVersion {
		t.Fatalf("Version = %q, want %q", Version, PigVersion)
	}
}
