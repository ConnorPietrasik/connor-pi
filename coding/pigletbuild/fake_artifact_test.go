package pigletbuild

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// writeFakePigArtifact writes an executable at dir/name that prints a
// version line when the smoke verification runs it: a shell script, or on
// Windows, which starts only files with an executable extension, a small
// program built as name.exe. It returns the artifact's path.
func writeFakePigArtifact(t *testing.T, dir, name string) string {
	t.Helper()
	if runtime.GOOS != "windows" {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\necho pig-test\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module fakepig\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte("package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"pig-test\") }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name+".exe")
	build := exec.Command("go", "build", "-o", path, ".")
	build.Dir = src
	build.Env = append(os.Environ(), "GOWORK=off")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build fake artifact: %v\n%s", err, output)
	}
	return path
}

// A native build's default output is pig-<name>; an explicit output is used as named.
func TestNativeArtifactPath(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ out, want string }{
		{"", "pig-review"},
		{"pig-small", "pig-small"},
	} {
		got, err := nativeArtifactPath(tc.out, "review")
		if err != nil {
			t.Errorf("nativeArtifactPath(%q): %v", tc.out, err)
			continue
		}
		if !filepath.IsAbs(got) || filepath.Base(got) != tc.want {
			t.Errorf("nativeArtifactPath(%q) = %q, want an absolute path to %s", tc.out, got, tc.want)
		}
	}
}
