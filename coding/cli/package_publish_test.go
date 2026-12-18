package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

const goodPackageJSON = `{
  "name": "@acme/review",
  "version": "1.2.0",
  "description": "Review helpers for PiG",
  "keywords": ["pig-package", "review"],
  "repository": {"type": "git", "url": "git+https://github.com/acme/review.git"},
  "pi": {"extensions": ["extensions/*"]}
}`

func runPackagePublishForTest(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runPackagePublish(context.Background(), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestPackagePublishArgumentErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"no destination": {[]string{"."}, "--to is required"},
		"git":            {[]string{".", "--to", "git"}, "use --to npm"},
		"two dirs":       {[]string{"a", "b", "--to", "npm"}, `unexpected argument "b"`},
		"unknown":        {[]string{".", "--to", "npm", "--bogus"}, `unknown option "--bogus"`},
		"modes":          {[]string{".", "--to", "npm", "--yes", "--dry-run"}, "cannot be combined"},
		"access":         {[]string{".", "--to", "npm", "--access", "x"}, "--access must be"},
	} {
		t.Run(name, func(t *testing.T) {
			code, _, stderr := runPackagePublishForTest(t, tc.args...)
			if code != 2 || !strings.Contains(stderr, tc.want) || !strings.Contains(stderr, "pig package publish [<dir>] --to npm") {
				t.Fatalf("code=%d stderr=%s\nwant %q", code, stderr, tc.want)
			}
		})
	}
	if code, stdout, _ := runPackagePublishForTest(t, "--help"); code != 0 || !strings.Contains(stdout, "plain `npm publish`") {
		t.Fatalf("help: code=%d stdout=%s", code, stdout)
	}
}
