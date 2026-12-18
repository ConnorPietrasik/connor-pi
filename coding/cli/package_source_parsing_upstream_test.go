package cli

import (
	"testing"

	"github.com/Pi-in-Go/PiG/internal/packagemanager"

	"github.com/Pi-in-Go/PiG/coding/source"
)

func TestPackageSourceDocsExamplesOriginal(t *testing.T) {
	// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:1231
	t.Run("should parse package source types from docs examples", func(t *testing.T) {
		for _, tc := range []struct {
			source string
			pinned bool
		}{{"npm:@scope/pkg@1.2.3", true}, {"npm:@scope/pkg@^1.2.3", false}, {"npm:pkg", false}} {
			if got := packagemanager.DetectSourceKind(tc.source); got != "npm" {
				t.Fatalf("kind(%q)=%q", tc.source, got)
			}
			if got := packagemanager.IsPinnedNpm(tc.source); got != tc.pinned {
				t.Fatalf("pinned(%q)=%t", tc.source, got)
			}
		}
		for _, source := range []string{"git:github.com/user/repo@v1", "https://github.com/user/repo@v1", "git:git@github.com:user/repo@v1", "ssh://git@github.com/user/repo@v1"} {
			if got := packagemanager.DetectSourceKind(source); got != "git" {
				t.Fatalf("kind(%q)=%q", source, got)
			}
		}
		for _, source := range []string{"/absolute/path/to/package", "./relative/path/to/package", "../relative/path/to/package"} {
			if got := packagemanager.DetectSourceKind(source); got != "local" {
				t.Fatalf("kind(%q)=%q", source, got)
			}
		}
	})
	// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:1254
	t.Run("should never parse dot-relative paths as git", func(t *testing.T) {
		for _, input := range []string{"./packages/agent-timers", "../packages/agent-timers"} {
			if got := packagemanager.DetectSourceKind(input); got != "local" {
				t.Fatalf("kind(%q)=%q", input, got)
			}
			// The CLI keeps local source spelling until resolving it against the selected settings scope.
			parsed, err := source.Parse(input, source.Options{Bare: source.BareLocal, AllowContributed: true})
			if err != nil {
				t.Fatal(err)
			}
			if parsed.Locator != input {
				t.Fatalf("path=%q, want %q", parsed.Locator, input)
			}
		}
	})
}
