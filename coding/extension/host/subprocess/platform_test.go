package subprocess

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateUnixSocketPathLimit(t *testing.T) {
	if err := validateUnixSocketPath(strings.Repeat("x", unixSocketPathLimit)); err != nil {
		t.Fatalf("a %d-byte AF_UNIX path rejected: %v", unixSocketPathLimit, err)
	}
	if err := validateUnixSocketPath(strings.Repeat("x", unixSocketPathLimit+1)); err == nil {
		t.Fatal("an over-long AF_UNIX path accepted without room for the NUL terminator")
	}
}

func TestSocketDirPrefersXDGAndFallsBackToTmpWithTheUID(t *testing.T) {
	dir := socketDirFrom("/run/user/1000", "/tmp/should-not-use", "/unused", 1000)
	if dir != filepath.Join("/run/user/1000", "pig") {
		t.Fatalf("socket directory with $XDG_RUNTIME_DIR = %q, want it there", dir)
	}
	dir = socketDirFrom("", "/var/tmp/T", "/unused", 501)
	if dir != filepath.Join("/var/tmp/T", "pig-501") {
		t.Fatalf("socket directory without $XDG_RUNTIME_DIR = %q, want $TMPDIR/pig-<uid>", dir)
	}
	dir = socketDirFrom("", "", "/fallback", 7)
	if dir != filepath.Join("/fallback", "pig-7") {
		t.Fatalf("socket directory with no $TMPDIR = %q, want the system temp directory", dir)
	}
}
