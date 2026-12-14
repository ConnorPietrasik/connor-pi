package testenv

import (
	"os"
	"path/filepath"
	"testing"
)

// tempRootEnv overrides the /tmp base of MkdirShortTemp and ShortTempDir without resolving symbolic links in it,
// so a Linux gate job can place the test temp root behind a symbolic link (mirroring macOS's /tmp -> /private/tmp).
const tempRootEnv = "PIG_TEST_TEMP_ROOT"

// ShortTempDir creates a directory for the test whose path leaves room for
// Unix-domain socket names below it: sun_path holds 104 bytes on macOS and 108
// on Linux, and t.TempDir's name holds the test's name. It is in /tmp (or
// $PIG_TEST_TEMP_ROOT when set, unresolved), since macOS's TMPDIR is long. Its
// name starts with prefix. Cleanup removes it.
func ShortTempDir(t testing.TB, prefix string) string {
	t.Helper()
	dir, err := MkdirShortTemp(prefix)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		err := os.RemoveAll(dir)
		if err != nil {
			t.Error(err)
		}
	})
	return dir
}

// MkdirShortTemp creates the directory ShortTempDir returns, with no test to remove it: a package's TestMain makes its scoped root with it, scopes the process temporary directory to
// it with ScopeTempDir, and removes it after m.Run. The root is then directly in /tmp whatever TMPDIR names (or in $PIG_TEST_TEMP_ROOT when set, without resolving
// symbolic links in it), so every t.TempDir and b.TempDir of the package is <root>/<test>/001 at the same depth on every machine. Code that walks the ancestors of its working directory
// (a reload's context files, the skills of a project, the resolution of a path one component at a time) allocates per level, and the allocs/op of a benchmark that runs in a fixture below
// TMPDIR follows the depth of the TMPDIR of whoever runs it.
func MkdirShortTemp(prefix string) (string, error) {
	base := shortTempBase()
	if root := os.Getenv(tempRootEnv); root != "" {
		base = filepath.Clean(root)
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(base, prefix)
}

// EvalSymlinks returns path with every symbolic link resolved (filepath.EvalSymlinks), failing t on error. Tests use it to build
// expectations for paths that the product, kernel or Pi legitimately canonicalize (os.Getwd, pwd, realpath, os.Executable, esbuild)
// when the test temporary root lies behind a symbolic link (macOS /tmp -> /private/tmp, or Linux PIG_TEST_TEMP_ROOT).
func EvalSymlinks(t testing.TB, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("resolve %q: %v", path, err)
	}
	return resolved
}

// shortTempBase returns the directory ShortTempDir creates its directory in.
func shortTempBase() string { return "/tmp" }
