package subprocess

import (
	"path/filepath"
	"strings"
)

// nodeFileURL returns the href Node's url.pathToFileURL returns for path.
// Node resolves an --import value as a module specifier, so a relative path
// fails there with ERR_UNSUPPORTED_ESM_URL_SCHEME.
func nodeFileURL(path string) (string, error) {
	resolved, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	// Node's path.resolve drops a trailing separator; pathToFileURL restores it.
	if strings.HasSuffix(path, "/") {
		if !strings.HasSuffix(resolved, string(filepath.Separator)) {
			resolved += "/"
		}
	}
	return "file://" + encodeFileURLPath(resolved), nil
}

// encodeFileURLPath percent-encodes the bytes Node 24's pathToFileURL encodes
// in a path: C0 controls, space, DEL, non-ASCII UTF-8 bytes, and
// "#%<>?[\]^`{|}~.
func encodeFileURLPath(p string) string {
	const upperhex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(p))
	for i := range len(p) {
		c := p[i]
		if c <= ' ' || c >= 0x7f || strings.IndexByte("\"#%<>?[\\]^`{|}~", c) >= 0 {
			b.WriteByte('%')
			b.WriteByte(upperhex[c>>4])
			b.WriteByte(upperhex[c&0x0f])
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}
