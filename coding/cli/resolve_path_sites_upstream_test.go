package cli

import (
	"net/url"
	"path/filepath"
	"runtime"
	"testing"
)

func fileURLOf(path string) string {
	p := filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

func resolvePathCases(t *testing.T, base string) (cases []struct{ name, input, want string }) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	spaced := filepath.Join(base, "extra dir", "one")
	return []struct{ name, input, want string }{
		{"trim and relative", "  rel/dir \n", filepath.Join(base, "rel", "dir")},
		{"tilde", "~/probe", filepath.Join(home, "probe")},
		{"file URL with percent-encoding", fileURLOf(spaced), spaced},
		{"absolute", spaced, spaced},
	}
}

// paths.ts:75-106 resolvePath(p, cwd, { trim: true }), applied by
// resource-loader.ts:850-867 to --skill, --prompt-template and --theme paths.
func TestResolveSettingsPathFollowsResolvePath(t *testing.T) {
	base := t.TempDir()
	for _, tc := range resolvePathCases(t, base) {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveSettingsPath(base, tc.input); got != tc.want {
				t.Fatalf("resolveSettingsPath(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
