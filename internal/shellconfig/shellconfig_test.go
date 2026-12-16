package shellconfig

import "testing"

// The first line of the lookup command's output is the match, whatever its line ending.
func TestFirstMatch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		output string
		want   string
	}{
		{"the first of several lines", "/a/bash\n/b/bash\n", "/a/bash"},
		{"a carriage return line ending", "/a/bash\r\n", "/a/bash"},
		{"empty output", " \n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := FirstMatch(tc.output); got != tc.want {
				t.Fatalf("FirstMatch = %q, want %q", got, tc.want)
			}
		})
	}
}
