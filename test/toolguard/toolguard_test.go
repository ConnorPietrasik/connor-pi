// SPDX-License-Identifier: MIT

// Package toolguard fails when a build, test, or release tool disappears. Every
// check here reads the repository as it is: the targets the Makefile names, the
// scripts and packages those targets run, and the commands the pig binary
// registers. Deleting one of them on purpose means editing the list here in the
// same change.
package toolguard

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// requiredTargets are the targets a developer or a release runs. A target that
// moves or is renamed has to be added here, and a target that stops existing
// fails the build until it is.
var requiredTargets = []string{
	"build",
	"clean",
	"dev",
	"docs-bundle",
	"examples-check",
	"generate",
	"install",
	"lint",
	"lint-rust",
	"lint-sdk-py",
	"lint-shell",
	"module-publication",
	"module-size",
	"node-runtime",
	"pig",
	"perf-lint",
	"profile",
	"set-version",
	"smoke",
	"standard-check",
	"test",
	"test-changed",
	"test-fast-unit",
	"test-fixtures",
	"test-go-modules",
	"test-integration",
	"test-mcp-conformance",
	"test-race",
	"test-sdk-conformance",
	"test-sdk-go",
	"test-sdk-lisp",
	"test-sdk-py",
	"test-sdk-rs",
	"vet",
}

// requiredCommands are the pig subcommands a user reaches for. The list is the
// command surface `pig --help` advertises; a command that loses its handler
// fails here even when the rest of the binary still builds.
var requiredCommands = []string{
	"auth",
	"config",
	"diagnose",
	"docs",
	"extension",
	"install",
	"list",
	"login",
	"logout",
	"mcp",
	"package",
	"piglet",
	"reload",
	"remove",
	"setup",
	"status",
	"uninstall",
	"update",
	"verify",
	"version",
}

// requiredPaths are the trees the tools depend on. `cmd/pig` is the binary, the
// piglets and extension SDKs are what it loads at run time, and the docs bundle
// is what `pig docs` reads.
// testFloor is the minimum number of _test.go files each core package keeps. The
// Pi-comparison corpus is gone, so these floors sit well below what the tree held
// before; they exist so that a later cleanup cannot empty a package of tests
// without noticing. A package that legitimately loses tests goes down here too.
var testFloor = map[string]int{
	"agent":                  120,
	"ai":                     900,
	"chord":                  5,
	"codemode":               40,
	"coding":                 500,
	"coding/cli":             600,
	"durable":                30,
	"durable/harness":        140,
	"extensions/sdk":         110,
	"internal/codingagent":   1000,
	"internal/jsonstringify": 5,
	"internal/orderedjson":   5,
	"mcp":                    60,
	"schema":                 15,
	"tui":                    600,
}

var requiredPaths = []string{
	"agent",
	"ai",
	"automation/ci",
	"automation/dev",
	"automation/gen",
	"automation/release",
	"cmd/pig",
	"coding",
	"coding/extension/host/subprocess/runtime-node",
	"docs/site/docs",
	"extensions/sdk",
	"extensions/sdk-ts",
	"internal/codingagent",
	"mcp",
	"piglets/standard",
	"schema",
	"tui",
}

// makeTargetRe matches a target definition line: names before the colon, and
// not an assignment (`name := value`) or a recipe line.
var makeTargetRe = regexp.MustCompile(`(?m)^([A-Za-z0-9._/-]+(?: [A-Za-z0-9._/-]+)*)[ \t]*:(.*)$`)

// scriptRe matches a repository-relative script a recipe invokes: an anchored
// path ending in an interpreter's file extension, so `./env/cmd/pi-env` cannot
// yield a bare `cmd/pi-env` and prose cannot yield a half-path.
var scriptRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9._/-])\.?/?((?:automation|test|docs|examples|extensions|piglets)/[A-Za-z0-9._/-]+\.(?:sh|py|mjs|js|ts)\b)`)

// makeInvokeRe matches `$(MAKE) <target>`: a sub-make of a target that must exist.
var makeInvokeRe = regexp.MustCompile(`\$\(MAKE\)(?:[^)])*?\s([A-Za-z0-9._-]+)`)

func makefile(t *testing.T) (string, map[string]bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	defined := map[string]bool{}
	for _, m := range makeTargetRe.FindAllStringSubmatch(text, -1) {
		if m[1] == ".PHONY" || strings.HasPrefix(strings.TrimSpace(m[2]), "=") {
			continue
		}
		for _, name := range strings.Fields(m[1]) {
			defined[name] = true
		}
	}
	return text, defined
}

func TestRequiredMakeTargetsExist(t *testing.T) {
	t.Parallel()
	_, defined := makefile(t)
	for _, want := range requiredTargets {
		if !defined[want] {
			t.Errorf("make target %q is not defined; restore it or drop it from requiredTargets", want)
		}
	}
}

// TestMakeInvokedTargetsExist catches the failure a deleted target leaves
// behind: an aggregate that still parses and still names its prerequisite, but
// asks make for a target no rule defines.
func TestMakeInvokedTargetsExist(t *testing.T) {
	t.Parallel()
	text, defined := makefile(t)
	for _, m := range makeInvokeRe.FindAllStringSubmatch(text, -1) {
		target := m[1]
		if !defined[target] {
			t.Errorf("the Makefile runs `$(MAKE) %s`, which no rule defines", target)
		}
	}
}

// TestMakefileScriptsExist catches the other half: a target that still runs its
// command, but the script it runs is gone.
func TestMakefileScriptsExist(t *testing.T) {
	t.Parallel()
	text, _ := makefile(t)
	root := repoRoot(t)
	seen := map[string]bool{}
	for _, m := range scriptRe.FindAllStringSubmatch(text, -1) {
		rel := strings.TrimRight(m[1], ".,:;")
		if seen[rel] || strings.Contains(rel, "$") || strings.ContainsAny(rel, "*?") {
			continue
		}
		seen[rel] = true
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("the Makefile runs %s, which does not exist", rel)
		}
	}
	if len(seen) == 0 {
		t.Error("found no script references in the Makefile; scriptRe no longer matches it")
	}
}

// TestCorePackagesKeepTests fails when a core package loses its test files, which
// is how a cleanup campaign quietly deletes the behavior coverage it meant to keep.
func TestCorePackagesKeepTests(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for pkg, floor := range testFloor {
		matches, err := filepath.Glob(filepath.Join(root, pkg, "*_test.go"))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) < floor {
			t.Errorf("%s has %d test files, below the floor of %d; a cleanup deleted coverage it meant to keep", pkg, len(matches), floor)
		}
	}
}

func TestRequiredPathsExist(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, rel := range requiredPaths {
		if info, err := os.Stat(filepath.Join(root, rel)); err != nil || !info.IsDir() {
			t.Errorf("required path %s is missing or not a directory", rel)
		}
	}
}

// TestPigCommandsRegistered builds cmd/pig once and asks it for its command
// surface. A command whose handler is gone disappears from the help text, which
// is the failure this guards. The binary runs in an empty PIG_HOME so the
// machine's own settings, extensions, and credentials cannot change the answer.
func TestPigCommandsRegistered(t *testing.T) {
	if testing.Short() {
		t.Skip("builds cmd/pig; -short skips it")
	}
	t.Parallel()
	root := repoRoot(t)
	bin := filepath.Join(t.TempDir(), "pig")
	build := exec.Command("go", "build", "-o", bin, "./cmd/pig")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/pig: %v\n%s", err, out)
	}

	cmd := exec.Command(bin, "--help")
	cmd.Dir = root
	env := append(os.Environ(),
		"PIG_HOME="+t.TempDir(),
		"HOME="+t.TempDir(),
	)
	cmd.Env = env
	help, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("pig --help: %v\n%s", err, help)
	}
	text := string(help)
	for _, want := range requiredCommands {
		if !strings.Contains(text, want) {
			t.Errorf("pig --help no longer advertises the %q command; restore it or drop it from requiredCommands", want)
		}
	}
}
