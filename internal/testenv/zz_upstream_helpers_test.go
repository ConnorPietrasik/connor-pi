// SPDX-License-Identifier: MIT

package testenv

import (
	"go/build"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func windowsTestFiles(t *testing.T) (root string, files []string) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("module root %s: %v", root, err)
	}
	windows := build.Default
	windows.GOOS = "windows"
	windows.GOARCH = "amd64"
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path == root {
				return nil
			}
			switch entry.Name() {
			case ".git", ".upstream", "node_modules", "testdata", "target":
				return filepath.SkipDir
			case "tmp":
				// Scratch that git ignores (`tmp/` in .gitignore), not the repository's code.
				return filepath.SkipDir
			}
			// A nested module cannot import this package.
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		match, err := windows.MatchFile(filepath.Dir(path), entry.Name())
		if err != nil || !match {
			return err
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return root, files
}
