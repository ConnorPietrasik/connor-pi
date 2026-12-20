package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

)

// Pi v1.5.1 463b8f89 (#11972, fixes #9262) 3302-find-path-glob.test.ts: the cases beyond the shared fixture that run on every platform.
func TestFindPathPatternsPi151(t *testing.T) {
	root := findRegressionTree(t, map[string]string{
		"some/parent/child/file.ext":     "",
		"some/parent/child/test.spec.ts": "",
		"src/foo/bar/example.spec.ts":    "",
		"src/direct.spec.ts":             "",
	})
	t.Run("directory-prefixed ** tail does not return the directory itself", func(t *testing.T) {
		got := outputLines(runFind(t, root, map[string]any{"pattern": "some/parent/child/**"}).Text())
		if slices.Contains(got, "some/parent/child/") {
			t.Fatalf("find returned the directory itself: %q", got)
		}
	})
	t.Run("path patterns support braces, classes, and literal regex characters", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(root, "src", "a&b (1).ts"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		assertFindRegressionPaths(t, root, "{src,some}/**/[et]*.spec.ts", []string{"some/parent/child/test.spec.ts", "src/foo/bar/example.spec.ts"})
		assertFindRegressionPaths(t, root, "src/[!x]&b (1).ts", []string{"src/a&b (1).ts"})
	})
	t.Run("path patterns stop at the result limit", func(t *testing.T) {
		result := runFind(t, root, map[string]any{"pattern": "src/**/*.spec.ts", "limit": 1})
		if got := limitDetails(t, result); got != `{"resultLimitReached":1}` {
			t.Fatalf("details = %s", got)
		}
		first, _, _ := strings.Cut(result.Text(), "\n")
		if first != "src/direct.spec.ts" && first != "src/foo/bar/example.spec.ts" {
			t.Fatalf("first line = %q", first)
		}
	})
	t.Run("backslash still escapes glob characters on POSIX", func(t *testing.T) {
		for _, name := range []string{"*.ts", "other.ts"} {
			if err := os.WriteFile(filepath.Join(root, "src", name), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		assertFindRegressionPaths(t, root, `src/\*.ts`, []string{"src/*.ts"})
	})
}

// Basename patterns on Windows and every pattern on POSIX still go to fd's glob matching; a backslash stays a glob escape on POSIX and a
// separator on Windows.
func TestFindFdInvocationFdGlobArguments(t *testing.T) {
	const search = "/work/proj"
	for _, tc := range []struct {
		name      string
		pattern   string
		insideGit bool
		want      []string
	}{
		{"basename on POSIX", "*.ts", true, []string{"--color=never", "--hidden", "--glob", "--max-results", "1001", "--", "*.ts", search}},
		{"outside a repo", "*.ts", false, []string{"--color=never", "--hidden", "--no-require-git", "--glob", "--max-results", "1001", "--", "*.ts", search}},
		{"path pattern on POSIX", "src/**/*.ts", true, []string{"--color=never", "--hidden", "--glob", "--max-results", "1001", "--full-path", "--ignore-case", "--", "/work/proj/src/**/*.ts", search}},
		{"path pattern with a leading **/ on POSIX", "**/src/*.ts", true, []string{"--color=never", "--hidden", "--glob", "--max-results", "1001", "--full-path", "--ignore-case", "--", "/work/proj/**/src/*.ts", search}},
		{"path pattern with a capital on POSIX", "Src/a.ts", true, []string{"--color=never", "--hidden", "--glob", "--max-results", "1001", "--full-path", "--", "/work/proj/Src/a.ts", search}},
		{"absolute path pattern on POSIX", "/abs/*.ts", true, []string{"--color=never", "--hidden", "--glob", "--max-results", "1001", "--full-path", "--", "/abs/*.ts", search}},
		{"backslash escape on POSIX", `src/\*.ts`, true, []string{"--color=never", "--hidden", "--glob", "--max-results", "1001", "--full-path", "--ignore-case", "--", `/work/proj/src/\*.ts`, search}},
		{"backslash basename on POSIX", `a\*b`, true, []string{"--color=never", "--hidden", "--glob", "--max-results", "1001", "--", `a\*b`, search}},
	} {
		inv, err := newFindFdInvocation(tc.pattern, search, findDefaultLimit, tc.insideGit)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(inv.args, tc.want) {
			t.Errorf("%s: args = %q, want %q", tc.name, inv.args, tc.want)
		}
	}
	// Pi 282b01c80: the search path is literal text of the glob (\ * ? [ ] { } escaped) without its trailing slashes.
	const odd = `/w*?[1]{x,y}\z//`
	inv, err := newFindFdInvocation("src/*.ts", odd, findDefaultLimit, true)
	if want := []string{"--color=never", "--hidden", "--glob", "--max-results", "1001", "--full-path", "--ignore-case", "--", `/w\*\?\[1\]\{x,y\}\\z/src/*.ts`, odd}; err != nil || !slices.Equal(inv.args, want) {
		t.Fatalf("glob characters in the search path: args = %q, %v, want %q", inv.args, err, want)
	}
}

// Pi v1.5.1 a07f2512 (#11974) find-abort-before-spawn.test.ts: an abort during the .git lookup above the search path rejects the call and fd is never
// started. The fake fd records every start in a file.
func TestFindDoesNotStartFdAfterAbortDuringGitLookup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake fd is a shell script")
	}
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	fd := filepath.Join(dir, "fd")
	if err := os.WriteFile(fd, []byte("#!/bin/sh\necho started >> '"+started+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	tool := &FindTool{CWD: dir, FdPath: fd, gitRepoLookup: func(string) bool {
		cancel()
		return false
	}}
	params, err := json.Marshal(map[string]any{"pattern": "*.ts"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := tool.Execute(ctx, "call-1", params, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || result.Text() != "Operation aborted" {
		t.Fatalf("result = %q (error %v), want the aborted rejection", result.Text(), result.IsError)
	}
	if _, err := os.Stat(started); err == nil {
		t.Fatal("fd was started after the abort")
	}
}
