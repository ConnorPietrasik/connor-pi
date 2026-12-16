package outputfiles

import "strings"

// nodeTmpdir is Node's os.tmpdir() (lib/os.js tmpdir; src/node_os.cc GetTempDir) on Linux: the first non-empty TMPDIR, TMP or
// TEMP, else /tmp, without one trailing slash unless the path is "/".
func nodeTmpdir(getenv func(string) string) string {
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		if path := getenv(name); path != "" {
			if len(path) > 1 && strings.HasSuffix(path, "/") {
				path = path[:len(path)-1]
			}
			return path
		}
	}
	return "/tmp"
}
