package packagemanager

import "testing"

// Pi 1be312b4 (#10488): local package matching is case-sensitive on POSIX.
func TestPackageSourcesMatchIsCaseSensitive(t *testing.T) {
	if match, err := PackageSourcesMatch(`C:\work`, `C:\work`, `C:\pkg`, `c:\PKG`); err != nil || match {
		t.Fatalf("match = %v, %v; want no match on a case-sensitive platform", match, err)
	}
}
