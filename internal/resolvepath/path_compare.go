package resolvepath

import (
	"strings"

	"github.com/Pi-in-Go/PiG/internal/nodepath"
)

// ComparisonKey is Pi's getPathComparisonKey: the resolved absolute POSIX path. It does not touch the filesystem; call CanonicalizePath first when symlinks must compare equal. Use it only for
// comparison, never for display or filesystem access. A relative path that cannot be resolved because the working directory is gone keeps its spelling,
// where Pi's path.resolve throws.
func ComparisonKey(path string) string {
	var resolved string
	var err error
	if nodepath.PosixIsAbsolute(path) {
		// posix.resolve reads process.cwd() only for a relative path; skip the getcwd(3) it costs.
		resolved, err = nodepath.PosixResolve(nodepath.Env{}, path)
	} else {
		resolved, err = nodepath.PosixResolve(nodepath.Process(), path)
	}
	if err != nil {
		return path
	}
	return resolved
}

// HasComparisonKey reports ComparisonKey(resolved) == key without allocating, for a resolved path already absolute and normalized as path.resolve leaves it, but for its separators (a path from
// filepath.Dir of one) and a key from ComparisonKey.
func HasComparisonKey(resolved, key string) bool { return resolved == key }

// PathsEqual is Pi's pathsEqual: both paths name the same location (see ComparisonKey).
func PathsEqual(left, right string) bool {
	return ComparisonKey(left) == ComparisonKey(right)
}

// IsPathWithin is Pi's isPathWithin: child is parent or inside it, matching whole path segments (see ComparisonKey).
func IsPathWithin(parent, child string) bool {
	parentKey, childKey := ComparisonKey(parent), ComparisonKey(child)
	if childKey == parentKey {
		return true
	}
	// Filesystem roots (`/`) already end with a separator.
	if !strings.HasSuffix(parentKey, "/") {
		parentKey += "/"
	}
	return strings.HasPrefix(childKey, parentKey)
}