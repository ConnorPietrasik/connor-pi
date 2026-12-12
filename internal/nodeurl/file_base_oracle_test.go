package nodeurl

import (
	"testing"
)

// Node 24.22.1's answers, recorded for where Node is not installed.
func TestResolveOnFileBaseDriveLettersNodeSamples(t *testing.T) {
	for _, tc := range []struct{ base, ref, want string }{
		{"file:///C:ab/c", "/v1/config", "file:///v1/config"},
		{"file:///C:/c", "/v1/config", "file:///C:/v1/config"},
		{"file:///C|/c", "/x", "file:///C:/x"},
		{"file:///C:/c", "/D:/x", "file:///D:/x"},
		{"file:///u:p@[::1]:9000", "/systemone", "file:///systemone"},
		{"file:///u:p@h/c", "/x", "file:///x"},
		{"file:///C:ab", "x", "file:///x"},
		{"file:///C:ab/b", "x", "file:///C:ab/x"},
		{"file:///C:", "x", "file:///C:/x"},
		{"file:///C:a/b", "../x", "file:///x"},
	} {
		base, err := ParseURL(tc.base)
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if tc.ref[0] == '/' {
			got, err = base.ResolveAbsolutePath(tc.ref)
		} else {
			var resolved URL
			if resolved, err = base.ResolveRelativePath(tc.ref); err == nil {
				got = resolved.Href()
			}
		}
		if err != nil || got != tc.want {
			t.Errorf("resolve(%q, %q) = %q (%v), want %q", tc.ref, tc.base, got, err, tc.want)
		}
	}
}
