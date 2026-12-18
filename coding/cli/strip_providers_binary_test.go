package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// apiStripTag is the build tag that compiles api out of a Piglet Binary.
func apiStripTag(t *testing.T, api ai.API) string {
	t.Helper()
	if !slices.Contains(ai.StrippableAPIs(), api) {
		t.Fatalf("%s is not a strippable API", api)
	}
	return pigstrip.Tag(string(api))
}

// countLinkedWithPrefix counts the packages in deps whose import path starts with one of prefixes.
func countLinkedWithPrefix(deps []string, prefixes ...string) int {
	n := 0
	for _, dep := range deps {
		for _, prefix := range prefixes {
			if strings.HasPrefix(dep, prefix) {
				n++
				break
			}
		}
	}
	return n
}

// The stripped Binary reports a stripped API when a print-mode run selects one of its catalog models, and exits
// non-zero before any request. Its --list-models lists none of those models, though their provider is authenticated.
func TestStrippedBinaryReportsStrippedAPIs(t *testing.T) {
	for _, tc := range []struct {
		model, provider string
		api             ai.API
		env             map[string]string
	}{
		{"mistral/codestral-latest", "mistral", ai.APIMistralConversations, map[string]string{"MISTRAL_API_KEY": "x"}},
	} {
		t.Run(string(tc.api), func(t *testing.T) {
			for name, value := range tc.env {
				t.Setenv(name, value)
			}
			stdout, stderr, code := runStrippedPig(t, "", "-p", "--model", tc.model, "hi")
			want := "Provider " + tc.provider + ": API " + string(tc.api) + " is stripped from this Piglet (strip.apis: " + string(tc.api) + ")"
			if code == 0 || !strings.Contains(stdout+stderr, want) {
				t.Fatalf("exit %d, stdout %q, stderr %q; want non-zero exit reporting %q", code, stdout, stderr, want)
			}
			stdout, stderr, code = runStrippedPig(t, "", "--list-models")
			if code != 0 {
				t.Fatalf("--list-models: exit %d, stderr %q", code, stderr)
			}
			for line := range strings.SplitSeq(stdout, "\n") {
				if provider, _, _ := strings.Cut(line, " "); provider == tc.provider {
					t.Fatalf("--list-models lists a model of stripped %s: %q", tc.api, line)
				}
			}
		})
	}
}
