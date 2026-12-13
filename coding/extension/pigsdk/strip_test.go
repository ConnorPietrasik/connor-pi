//go:build !pig_strip_extension_sdk_go

package pigsdk

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/contentdirs"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// D92: a stripped extension SDK is neither staged nor reported as an unknown
// language: `pig reload --sdk-path <lang>`, `pig extension init --lang <lang>`
// (EnsureSyncedLang, SDKDirFor) and `--sdk-version` name the strip. Go is the
// one SDK a Piglet Binary can compile out with a build tag, so it is the one
// language this test strips at run time.
func TestStripExtensionSDKRuntimeReportsStrip(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PIG_HOME", root)
	if _, err := SDKDirFor(root, "go"); err != nil {
		t.Fatalf("stock SDKDirFor(go): %v", err)
	}

	undo := pigstrip.Strip(pigstrip.ListFeatures, pigstrip.ExtensionSDKGo)
	defer undo()
	want := pigstrip.Error("The Go extension SDK", pigstrip.ListFeatures, pigstrip.ExtensionSDKGo).Error()
	if _, err := SDKDirFor(root, "go"); err == nil || err.Error() != want {
		t.Fatalf("stripped SDKDirFor = %v, want %q", err, want)
	}
	if err := EnsureSyncedLang(root, "go"); err == nil || err.Error() != want {
		t.Fatalf("stripped EnsureSyncedLang = %v, want %q", err, want)
	}
	for _, flag := range []string{"--sdk-path", "--sdk-version"} {
		var stdout, stderr bytes.Buffer
		if code := RunCommand([]string{"reload", flag, "go"}, &stdout, &stderr); code != 1 || stderr.String() != "pig reload: "+want+"\n" {
			t.Fatalf("pig reload %s go = %d, stderr %q, want %q", flag, code, stderr.String(), "pig reload: "+want)
		}
	}
	if err := EnsureSynced(root); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(root, "state", "pigsdk")
	if dirs, err := contentdirs.Dirs(stateDir, "sdk"); err != nil || len(dirs) != 0 {
		t.Fatalf("stripped go SDK was staged: %v, %v", dirs, err)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "sdk")); !os.IsNotExist(err) {
		t.Fatalf("stripped go SDK was staged unhashed: %v", err)
	}
	statuses, err := Status(root)
	if err != nil {
		t.Fatal(err)
	}
	// Go is the only SDK this build carries, so stripping it leaves nothing staged.
	if len(statuses) != 0 {
		t.Fatalf("Status = %+v, want nothing staged beside the stripped Go SDK", statuses)
	}
}

// The Python, Rust and Lisp SDKs are not part of this build at all: each reports
// the strip like a Piglet that names it, and no start stages one.
func TestOnlyTheGoSDKIsStaged(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PIG_HOME", root)
	if err := EnsureSynced(root); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ lang, id, what, dir string }{
		{"python", pigstrip.ExtensionSDKPython, "The Python extension SDK", "sdk-py"},
		{"rust", pigstrip.ExtensionSDKRust, "The Rust extension SDK", "sdk-rs"},
		{"lisp", pigstrip.ExtensionSDKLisp, "The Lisp extension SDK", "sdk-lisp"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			want := pigstrip.Error(tc.what, pigstrip.ListFeatures, tc.id).Error()
			if _, err := SDKDirFor(root, tc.lang); err == nil || err.Error() != want {
				t.Fatalf("SDKDirFor(%s) = %v, want %q", tc.lang, err, want)
			}
			if err := EnsureSyncedLang(root, tc.lang); err == nil || err.Error() != want {
				t.Fatalf("EnsureSyncedLang(%s) = %v, want %q", tc.lang, err, want)
			}
			stateDir := filepath.Join(root, "state", "pigsdk")
			if dirs, err := contentdirs.Dirs(stateDir, tc.dir); err != nil || len(dirs) != 0 {
				t.Fatalf("the %s SDK was staged: %v, %v", tc.lang, dirs, err)
			}
		})
	}
}
