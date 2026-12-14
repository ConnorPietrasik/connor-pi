package node

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Pi-in-Go/PiG/internal/nodeurl"
)

// resolvePath expands "~", "~/" (and "~\" on Windows), and file:// URLs, then
// resolves the result against cwd. A malformed file URL stays an ordinary
// path so filesystem methods keep their non-throwing contract.
func resolvePath(cwd, path string) string {
	normalized := path
	switch {
	case normalized == "~":
		normalized = homeDir()
	case strings.HasPrefix(normalized, "~/"):
		normalized = filepath.Join(homeDir(), normalized[2:])
	case strings.HasPrefix(normalized, "file://"):
		if converted, err := nodeurl.FileURLToPath(normalized, false); err == nil {
			normalized = converted
		}
	}
	if filepath.IsAbs(normalized) {
		return filepath.Clean(normalized)
	}
	return filepath.Join(cwd, normalized)
}

func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}
