// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"github.com/Pi-in-Go/PiG/automation/release/modulehash"
)

const fixtureModule = "example.com/product"

func put(t *testing.T, root, path, text string) {
	t.Helper()
	path = filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, root, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, key := range []string{"HOME", "PIG_CODING_AGENT_DIR", "PI_CODING_AGENT_DIR"} {
		t.Setenv(key, t.TempDir())
	}
	for path, text := range map[string]string{
		"internal/coding/pigversion/pigversion.go": "package pigversion\n\nconst PigVersion = \"0.2.1\"\nconst UpstreamVersion = \"0.87.1\"\n",
		"piglets/standard/pig-standard.yaml":       "name: standard\nrelease:\n  version: 0.2.1\n",
		"CHANGELOG.md":                             "# Changelog\n\n## [Unreleased]\n\n### Fixed\n\n- Pending fix.\n\n## [0.2.1] - 2026-09-26\n\n- Candidate fix.\n\n## [0.2.0] - 2026-09-25\n\n- Published fix.\n",
		"go.mod":                                   "module " + fixtureModule + "\n\ngo 1.26.0\n\nrequire (\n " + fixtureModule + "/sdk v0.2.1\n " + fixtureModule + "/app v0.2.1\n example.com/external v0.2.1\n)\n",
		"go.sum":                                   fixtureModule + "/sdk v0.2.1 h1:stale\n" + fixtureModule + "/sdk v0.2.1/go.mod h1:stale\nexample.com/external v0.2.1 h1:external\n",
		"sdk/go.mod":                               "module " + fixtureModule + "/sdk\n\ngo 1.26.0\n",
		"sdk/sdk.go":                               "package sdk\nconst Answer = 42\n",
		"app/go.mod":                               "module " + fixtureModule + "/app\n\ngo 1.26.0\n\nrequire " + fixtureModule + "/sdk v0.2.1\n",
		"app/go.sum":                               fixtureModule + "/sdk v0.2.1 h1:stale\n",
		"testdata/consumer/go.mod":                 "module consumer\n\ngo 1.26.0\nrequire " + fixtureModule + "/sdk v0.0.0\nreplace " + fixtureModule + "/sdk => ../../sdk\n",
	} {
		put(t, root, path, text)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "--", "internal", "piglets", "CHANGELOG.md", "go.mod", "go.sum", "sdk", "app", "testdata"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	// Neither untracked manifests nor untracked SDK files can enter a tag.
	put(t, root, "sdk/ignored.go", "not valid Go and not tracked\n")
	put(t, root, "untracked/go.mod", "malformed module\n")
	return root
}

func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	paths, err := modulehash.TrackedFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, path := range paths {
		out[path] = get(t, root, path)
	}
	return out
}

func assertSnapshot(t *testing.T, root string, want map[string]string) {
	t.Helper()
	for path, before := range want {
		if got := get(t, root, path); got != before {
			t.Errorf("%s changed unexpectedly", path)
		}
	}
}

func assertPins(t *testing.T, root string) {
	t.Helper()
	for _, path := range []string{"go.mod", "app/go.mod", "testdata/consumer/go.mod"} {
		file, err := modfile.Parse(path, []byte(get(t, root, path)), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, req := range file.Require {
			want := "v0.3.0"
			if req.Mod.Path == "example.com/external" {
				want = "v0.2.1"
			}
			if req.Mod.Version != want {
				t.Errorf("%s: %s = %s, want %s", path, req.Mod.Path, req.Mod.Version, want)
			}
		}
	}
	// This is exactly the shared computation used by test/gomodule, now
	// reading the applied tree rather than the command's planned overlay.
	for _, dir := range []string{"sdk", "app"} {
		mod := module.Version{Path: fixtureModule + "/" + dir, Version: "v0.3.0"}
		zipHash, modHash, err := modulehash.Hashes(root, dir, mod, nil)
		if err != nil {
			t.Fatal(err)
		}
		paths := []string{"go.sum"}
		if dir == "sdk" {
			paths = append(paths, "app/go.sum")
		}
		for _, path := range paths {
			sum := get(t, root, path)
			for _, want := range []string{mod.Path + " " + mod.Version + " " + zipHash + "\n", mod.Path + " " + mod.Version + "/go.mod " + modHash + "\n"} {
				if !strings.Contains(sum, want) {
					t.Errorf("%s missing %s", path, want)
				}
			}
			if strings.Contains(sum, fixtureModule+"/sdk v0.2.1") {
				t.Errorf("%s retains obsolete checksum", path)
			}
		}
	}
}

func TestSetVersionRejectsInvalidAndLowerWithoutWrites(t *testing.T) {
	for _, version := range []string{"", "v0.3.0", "0.3", "0.03.0", "0.3.0-dev", "0.3.0+meta", "0.2.0", "-1.0.0", "0.3.0\n"} {
		t.Run(fmt.Sprintf("%q", version), func(t *testing.T) {
			root := fixture(t)
			before := snapshot(t, root)
			if err := run(root, options{version: version}, io.Discard, func(string, io.Writer) error { t.Fatal("checks ran on invalid input"); return nil }); err == nil {
				t.Fatal("accepted invalid or lower version")
			}
			assertSnapshot(t, root, before)
		})
	}
}

func TestSetVersionMalformedChangelogDoesNotPartiallyWrite(t *testing.T) {
	root := fixture(t)
	put(t, root, "CHANGELOG.md", "# No release sections\n")
	before := snapshot(t, root)
	if err := run(root, options{version: "0.3.0"}, io.Discard, func(string, io.Writer) error { return nil }); err == nil {
		t.Fatal("accepted malformed changelog")
	}
	assertSnapshot(t, root, before)
}

// Re-encoding CHANGELOG.md.zst needs the pinned zstd command. Without it the command returns an error that names PIG_ZSTD and the provisioner and writes nothing; it does not panic.
func TestSetVersionWithoutThePinnedZstdIsAnActionableError(t *testing.T) {
	root := fixture(t)
	t.Setenv("PIG_ZSTD", filepath.Join(t.TempDir(), "no-such-zstd"))
	before := snapshot(t, root)
	err := run(root, options{version: "0.3.0", date: "2026-09-27"}, io.Discard, func(string, io.Writer) error { t.Fatal("checks ran without the pinned zstd"); return nil })
	if err == nil || !strings.Contains(err.Error(), "PIG_ZSTD") || !strings.Contains(err.Error(), "install-zstd.sh") {
		t.Fatalf("want an error that names PIG_ZSTD and install-zstd.sh, got %v", err)
	}
	assertSnapshot(t, root, before)
}

// A present SDK manifest without the version line set-version writes fails the whole run before any file changes, instead of leaving a manifest the
// drift check rejects.
func TestSetVersionRejectsAnSDKManifestWithoutAVersion(t *testing.T) {
	root := fixture(t)
	put(t, root, "extensions/sdk-py/pyproject.toml", "[project]\nname = \"pig-sdk\"\nrequires-python = \">=3.11\"\n")
	cmd := exec.Command("git", "add", "--", "extensions")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	before := snapshot(t, root)
	err := run(root, options{version: "0.3.0", date: "2026-10-11"}, io.Discard, func(string, io.Writer) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "extensions/sdk-py/pyproject.toml: no SDK version to replace") {
		t.Fatalf("err = %v, want the missing SDK version reported", err)
	}
	assertSnapshot(t, root, before)
}

// A README without the example fails the whole run before any file changes.
func TestSetVersionRejectsAREADMEWithoutTheVersionExample(t *testing.T) {
	root := fixture(t)
	put(t, root, "README.md", "# PiG\n")
	cmd := exec.Command("git", "add", "--", "README.md")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	before := snapshot(t, root)
	err := run(root, options{version: "0.3.0", date: "2026-10-11"}, io.Discard, func(string, io.Writer) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "README.md: expected one composite version example to update") {
		t.Fatalf("err = %v, want the missing example reported", err)
	}
	assertSnapshot(t, root, before)
}
