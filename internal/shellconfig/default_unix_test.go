package shellconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnixShellConfigResolutionOrder(t *testing.T) {
	none := func(string) bool { return false }
	notFound := func(string) string { return "" }
	onPath := func(name string) string { return "/opt/tools/" + name }

	if got := unixDefault(func(p string) bool { return p == "/bin/bash" }, onPath); got.Path != "/bin/bash" {
		t.Fatalf("with /bin/bash: %+v", got)
	}
	if got := unixDefault(none, onPath); got.Path != "/opt/tools/bash" || got.Args[0] != "-c" {
		t.Fatalf("bash on PATH: %+v", got)
	}
	if got := unixDefault(none, notFound); got.Path != "sh" || got.Args[0] != "-c" {
		t.Fatalf("sh fallback: %+v", got)
	}
}

// A bash outside /bin is found through PATH, as upstream's `which bash` finds it.
func TestUnixShellConfigFindsBashOutsideBin(t *testing.T) {
	const remoteBash = "/opt/tools/bin/bash"
	exists := func(path string) bool { return path == remoteBash }
	lookPath := func(name string) string {
		if name == "bash" {
			return remoteBash
		}
		return ""
	}
	got := unixDefault(exists, lookPath)
	if got.Path != remoteBash || len(got.Args) != 1 || got.Args[0] != "-c" {
		t.Fatalf("shell outside /bin: %+v", got)
	}
}

// Upstream's findExecutableOnPath runs `which` and trusts its first line, so a path that exec.LookPath rejects (here a
// file without the execute bit, as on special file systems) is still the shell. A silent or failing
// `which` finds nothing.
func TestFindExecutableOnPathTrustsTheFirstLineOfWhich(t *testing.T) {
	dir := t.TempDir()
	write := func(script string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "which"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	write("#!/bin/sh\nprintf '/not/executable/bash\\n/second/bash\\n'\n")
	if got := FindExecutableOnPath("bash"); got != "/not/executable/bash" {
		t.Fatalf("which output: got %q, want its first line", got)
	}
	write("#!/bin/sh\nexit 1\n")
	if got := FindExecutableOnPath("bash"); got != "" {
		t.Fatalf("failing which: got %q, want none", got)
	}
	// The command receives the executable name as its only argument.
	write("#!/bin/sh\nprintf '%s:%s' \"$#\" \"$1\"\n")
	if got := FindExecutableOnPath("rg"); got != "1:rg" {
		t.Fatalf("which argv: got %q, want 1:rg", got)
	}
}

// Ports the "Unix shell existence checks" of packages/coding-agent/test/shell-path-exists.test.ts: /bin/bash is accepted when
// access(F_OK) succeeds, and bash on PATH is the fallback when it fails (the explicit-path case is in internal/codingagent/tools).
func TestUpstreamUnixShellExistenceChecks(t *testing.T) {
	t.Run("accepts /bin/bash when access(F_OK) succeeds", func(t *testing.T) {
		if got := unixDefault(func(string) bool { return true }, func(string) string { return "" }); got.Path != "/bin/bash" {
			t.Fatalf("shell = %+v", got)
		}
	})
	t.Run("falls back to bash on PATH when /bin/bash fails access(F_OK)", func(t *testing.T) {
		got := unixDefault(func(path string) bool { return path != "/bin/bash" }, func(string) string { return "/usr/local/bin/bash" })
		if got.Path != "/usr/local/bin/bash" {
			t.Fatalf("shell = %+v", got)
		}
	})
}
