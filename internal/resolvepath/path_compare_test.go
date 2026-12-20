package resolvepath

import "testing"

// Ports packages/coding-agent/test/paths.test.ts "path comparison" (Pi 1be312b4, #10488).
func TestPathComparisonKeepsCasingOnCaseSensitivePlatforms(t *testing.T) {
	if PathsEqual("/home/me", "/home/Me") {
		t.Error("/home/me equals /home/Me")
	}
	if IsPathWithin("/home/me", "/home/Me/project") {
		t.Error("/home/Me/project is within /home/me")
	}
}

func TestIsPathWithinMatchesWholePathSegments(t *testing.T) {
	for _, tc := range []struct {
		parent, child string
		want          bool
	}{
		{"/home/me", "/home/me", true},
		{"/home/me", "/home/me/project", true},
		{"/home/me/", "/home/me/project", true},
		{"/home/me", "/home/me2", false},
		{"/", "/home", true},
	} {
		if got := IsPathWithin(tc.parent, tc.child); got != tc.want {
			t.Errorf("IsPathWithin(%q, %q) = %v, want %v", tc.parent, tc.child, got, tc.want)
		}
	}
}

// HasComparisonKey is ComparisonKey(path) == key for a resolved path, without the allocations of PathsEqual.
func TestHasComparisonKeyComparesBytesOnCaseSensitivePlatforms(t *testing.T) {
	key := ComparisonKey("/home/me")
	if !HasComparisonKey("/home/me", key) || HasComparisonKey("/home/Me", key) {
		t.Error("HasComparisonKey folded case on a case-sensitive platform")
	}
}
