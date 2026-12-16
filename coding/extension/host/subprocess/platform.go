package subprocess

import (
	"fmt"
	"path/filepath"
	"strconv"
)

// extensionArtifactName is the file name of a compiled extension artifact.
const extensionArtifactName = "bin"

func socketDirFrom(xdgRuntimeDir, tmpDir, systemTempDir string, uid int) string {
	if xdgRuntimeDir != "" {
		return filepath.Join(xdgRuntimeDir, "pig")
	}
	if tmpDir == "" {
		tmpDir = systemTempDir
	}
	return filepath.Join(tmpDir, fmt.Sprintf("pig-%d", uid))
}

// socketRuntimeDirPrefix is the os.MkdirTemp prefix of a Host's private runtime directory.
const socketRuntimeDirPrefix = "h"

// socketLeafExtension ends every socket file name newSocketPath makes.
const socketLeafExtension = ".s"

// socketLeaf is the file name of the count'th socket path of a Host: the count in base 36, then socketLeafExtension.
func socketLeaf(count uint32) string {
	return strconv.FormatUint(uint64(count), 36) + socketLeafExtension
}

// worstRuntimeSocketLeaf is the longest socket file name newSocketPath makes: the count of a uint32 at its largest.
const worstRuntimeSocketLeaf = "1z141z3" + socketLeafExtension

// lastSocketCount is the largest count a Host makes a socket path for; the next call fails rather than make a path again.
const lastSocketCount = ^uint32(0)

// worstRuntimeSocketSuffix is the longest path below the socket directory: os.MkdirTemp's <prefix><uint32> directory
// and the longest socket file name.
const worstRuntimeSocketSuffix = len("/" + socketRuntimeDirPrefix + "4294967295" + "/" + worstRuntimeSocketLeaf)

// unixSocketPathLimit is the AF_UNIX path limit Linux enforces, NUL terminator included.
const unixSocketPathLimit = 107

// socketRuntimeBase returns the directory below which a Host creates its private runtime directory. It is socketDir
// unless a socket below it could exceed unixSocketPathLimit, as with a deep $TMPDIR, and then a short per-user
// directory: /tmp/pig-<uid>. Pi's in-process extensions have no such limit, so a deep temp directory must not stop
// PiG from starting an extension. When that directory is itself too deep, socketDir stays and newSocketPath reports
// the over-long path.
func socketRuntimeBase(socketDir string, uid int) string {
	if len(socketDir)+worstRuntimeSocketSuffix <= unixSocketPathLimit {
		return socketDir
	}
	return fmt.Sprintf("/tmp/pig-%d", uid)
}

func validateUnixSocketPath(path string) error {
	if len([]byte(path)) > unixSocketPathLimit {
		return fmt.Errorf("Unix socket path is %d bytes; Linux supports at most %d: %s", len([]byte(path)), unixSocketPathLimit, path)
	}
	return nil
}
