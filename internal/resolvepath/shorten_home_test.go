package resolvepath

import "testing"

// pi: packages/coding-agent/src/utils/paths.ts

// Ports test/paths.test.ts "shortenHomePath replaces only a leading home directory" (Pi 1be312b4, #10488).
func TestShortenHomePathReplacesOnlyALeadingHomeDirectory(t *testing.T) {
	for _, tc := range []struct{ path, home, want string }{
		{"/home/me", "/home/me", "~"},
		{"/home/me/project", "/home/me", "~/project"},
		{"/home/me2/project", "/home/me", "/home/me2/project"},
		{"/home/Me/project", "/home/me", "/home/Me/project"},
		{"/etc/passwd", "/", "~/etc/passwd"},
		{"home/me/project", "/home/me", "home/me/project"},
		{"/home/me/project", "", "/home/me/project"},
	} {
		if got := ShortenHomePath(tc.path, tc.home); got != tc.want {
			t.Errorf("ShortenHomePath(%q, %q) = %q, want %q", tc.path, tc.home, got, tc.want)
		}
	}
}

