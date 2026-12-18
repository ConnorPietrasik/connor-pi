package cli

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// D92: a Binary without the extension SDKs answers `pig reload --sdk-path
// <lang>` and `pig extension init --lang <lang>` with the strip, not an
// unknown language or a missing stage.
func TestStrippedBinaryReportsExtensionSDKsStripped(t *testing.T) {
	for _, tc := range []struct{ lang, what, id string }{
		{"go", "The Go extension SDK", pigstrip.ExtensionSDKGo},
	} {
		want := pigstrip.Error(tc.what, pigstrip.ListFeatures, tc.id).Error()
		stdout, stderr, code := runStrippedPig(t, "", "reload", "--sdk-path", tc.lang)
		if code != 1 || strings.TrimSpace(stderr) != "pig reload: "+want || stdout != "" {
			t.Fatalf("pig reload --sdk-path %s: exit %d\nstdout: %q\nstderr: %q", tc.lang, code, stdout, stderr)
		}
		project := filepath.Join(t.TempDir(), "hello")
		stdout, stderr, code = runStrippedPig(t, "", "extension", "init", "--lang", tc.lang, project)
		if code != 1 || !strings.Contains(stdout+stderr, "stage "+tc.lang+" SDK: "+want) {
			t.Fatalf("pig extension init --lang %s: exit %d\nstdout: %q\nstderr: %q", tc.lang, code, stdout, stderr)
		}
	}
}

// D92: the stripped Binary links none of the embedded SDK sources. The Go SDK
// package stays (fused extensions build on it), so the check is by symbol.
func TestStrippedBinaryOmitsExtensionSDKSources(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a stripped cmd/pig")
	}
	binary, err := strippedTestBinary()
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("go", "tool", "nm", binary).Output()
	if err != nil {
		t.Fatalf("go tool nm: %v", err)
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		for _, symbol := range []string{"/extensions/sdk.Source", "/internal/gosdkbundle.Source", "/extensions/sdk-py.Source", "/extensions/sdk-rs.Source", "klauspost/compress/zstd."} {
			if strings.Contains(line, symbol) {
				t.Errorf("stripped pig links %s", strings.TrimSpace(line))
			}
		}
	}
}
