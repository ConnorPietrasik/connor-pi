package source

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

func TestResolveConventionalForms(t *testing.T) {
	tests := []struct {
		name     string
		prepare  func(*testing.T, string) string
		language string
		form     Form
		packable bool
	}{
		{
			name: "go factory", language: "go", form: Factory, packable: true,
			prepare: func(t *testing.T, root string) string {
				writeSourceTestFile(t, filepath.Join(root, "go.mod"), "module example.com/review\n\ngo 1.26\n")
				writeSourceTestFile(t, filepath.Join(root, "extension.go"), "package review\nimport sdk \"github.com/Pi-in-Go/PiG/extensions/sdk\"\nfunc Extension() *sdk.Extension { return nil }\n")
				return root
			},
		},
		{
			name: "go standalone", language: "go", form: Standalone,
			prepare: func(t *testing.T, root string) string {
				writeSourceTestFile(t, filepath.Join(root, "go.mod"), "module example.com/review\n\ngo 1.26\n")
				writeSourceTestFile(t, filepath.Join(root, "main.go"), "package main\nfunc main() {}\n")
				return root
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			definition, err := Resolve(tc.prepare(t, t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}
			if definition.Language != tc.language || definition.Form != tc.form || definition.Packable != tc.packable {
				t.Fatalf("definition = %#v", definition)
			}
		})
	}
}

func TestResolveGoMultiFactoryModuleRequiresExactPackageSelection(t *testing.T) {
	root := t.TempDir()
	writeSourceTestFile(t, filepath.Join(root, "go.mod"), "module example.com/multi\n\ngo 1.26\n")
	for _, name := range []string{"alpha", "beta"} {
		writeSourceTestFile(t, filepath.Join(root, name, "extension.go"), "package "+name+"\nimport sdk \"github.com/Pi-in-Go/PiG/extensions/sdk\"\nfunc Extension() *sdk.Extension { return nil }\n")
	}

	if _, err := Resolve(root); err == nil || !strings.Contains(err.Error(), "example.com/multi/alpha") || !strings.Contains(err.Error(), "example.com/multi/beta") {
		t.Fatalf("module-root ambiguity error = %v, want both exact candidates", err)
	}
	for _, name := range []string{"alpha", "beta"} {
		definition, err := Resolve(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("Resolve(%s): %v", name, err)
		}
		if definition.Root != root || definition.ModulePath != "example.com/multi" || definition.Package != "example.com/multi/"+name || definition.Form != Factory {
			t.Fatalf("Resolve(%s) = %#v", name, definition)
		}
	}
}

func TestResolveRejectsAmbiguousAndNonstandardFactories(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*testing.T, string)
		want    string
	}{
		{
			name: "go nonstandard", want: "func Extension() *sdk.Extension",
			prepare: func(t *testing.T, root string) {
				writeSourceTestFile(t, filepath.Join(root, "go.mod"), "module example.com/x\n")
				writeSourceTestFile(t, filepath.Join(root, "extension.go"), "package x\nimport sdk \"github.com/Pi-in-Go/PiG/extensions/sdk\"\nfunc NewExtension() *sdk.Extension { return nil }\n")
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tc.prepare(t, root)
			_, err := Resolve(root)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Resolve error = %v, want %q", err, tc.want)
			}
		})
	}
}

func writeSourceTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestResolveGoFactoryRecordsSDKModulePath pins AK-001: a factory importing
// the Pig 0.84 SDK module path is the same conventional factory as one
// importing the current path, differing only in the recorded SDK identity.
func TestResolveGoFactoryRecordsSDKModulePath(t *testing.T) {
	tests := []struct {
		name, imports, sdkModulePath string
	}{
		{name: "current", imports: `import sdk "github.com/Pi-in-Go/PiG/extensions/sdk"`, sdkModulePath: GoSDKModulePath},
		{name: "legacy", imports: `import sdk "github.com/mainstai/pig/extensions/sdk"`, sdkModulePath: LegacyGoSDKModulePath},
		{name: "legacy implicit name", imports: `import "github.com/mainstai/pig/extensions/sdk"`, sdkModulePath: LegacyGoSDKModulePath},
		{name: "legacy alias", imports: "import (\n\t\"os\"\n\tpig \"github.com/mainstai/pig/extensions/sdk\"\n)\nvar _ = os.Getenv", sdkModulePath: LegacyGoSDKModulePath},
		{name: "legacy michaelkinsy", imports: `import sdk "github.com/MichaelKinsy/PiG/extensions/sdk"`, sdkModulePath: LegacyMichaelKinsyGoSDKModulePath},
		{name: "legacy michaelkinsy implicit name", imports: `import "github.com/MichaelKinsy/PiG/extensions/sdk"`, sdkModulePath: LegacyMichaelKinsyGoSDKModulePath},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeSourceTestFile(t, filepath.Join(root, "go.mod"), "module example.com/ask\n\ngo 1.26\n\nrequire "+test.sdkModulePath+" v0.0.0\n")
			result := "*sdk.Extension"
			if strings.Contains(test.imports, "pig \"") {
				result = "*pig.Extension"
			}
			writeSourceTestFile(t, filepath.Join(root, "main.go"), "package ask\n"+test.imports+"\nfunc Extension() "+result+" { return nil }\n")
			definition, err := Resolve(root)
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			if definition.Language != "go" || definition.Form != Factory || definition.Factory != "Extension" || definition.Package != "example.com/ask" || !definition.Packable {
				t.Fatalf("definition = %+v", definition)
			}
			if definition.SDKModulePath != test.sdkModulePath {
				t.Fatalf("SDKModulePath = %q, want %q", definition.SDKModulePath, test.sdkModulePath)
			}
		})
	}
}

func TestResolveGoFactoryRejectsUnrelatedExtensionType(t *testing.T) {
	root := t.TempDir()
	writeSourceTestFile(t, filepath.Join(root, "go.mod"), "module example.com/other\n\ngo 1.26\n")
	writeSourceTestFile(t, filepath.Join(root, "main.go"), "package other\nimport sdk \"example.com/not/the/pig/sdk\"\nfunc Extension() *sdk.Extension { return nil }\n")
	if _, err := Resolve(root); err == nil || !strings.Contains(err.Error(), "has no func Extension() *sdk.Extension factory") {
		t.Fatalf("Resolve error = %v", err)
	}
}

func TestResolveGoModuleThroughDirectoryLink(t *testing.T) {
	for _, tc := range []struct {
		name, file, source string
		form               Form
	}{
		{name: "factory", file: "extension.go", source: "package x\nimport sdk \"github.com/Pi-in-Go/PiG/extensions/sdk\"\nfunc Extension() *sdk.Extension { return nil }\n", form: Factory},
		{name: "standalone", file: "main.go", source: "package main\nfunc main() {}\n", form: Standalone},
		{name: "nested factory", file: filepath.Join("ext", "extension.go"), source: "package ext\nimport sdk \"github.com/Pi-in-Go/PiG/extensions/sdk\"\nfunc Extension() *sdk.Extension { return nil }\n", form: Factory},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := t.TempDir()
			target := filepath.Join(parent, "x", "extension")
			writeSourceTestFile(t, filepath.Join(target, "go.mod"), "module example.com/x\n\ngo 1.26\n")
			writeSourceTestFile(t, filepath.Join(target, tc.file), tc.source)
			link := filepath.Join(parent, "extensions", "x")
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			testenv.RequireDirectoryLink(t, target, link)

			direct, err := Resolve(target)
			if err != nil {
				t.Fatalf("Resolve(target): %v", err)
			}
			linked, err := Resolve(link)
			if err != nil {
				t.Fatalf("Resolve(link): %v", err)
			}
			if linked.Language != "go" || linked.Form != tc.form || linked.Root != link {
				t.Fatalf("linked definition = %#v, want go %s rooted at the selected link %s", linked, tc.form, link)
			}
			// The selected link stands in for the target as root and workspace member.
			direct.Root = link
			for i, module := range direct.GoWorkspaceModules {
				if module == target {
					direct.GoWorkspaceModules[i] = link
				}
			}
			if !reflect.DeepEqual(direct, linked) {
				t.Fatalf("linked definition = %#v, want the target's %#v", linked, direct)
			}
		})
	}
}

// A linked module that is a member of a go.work around its target keeps that
// workspace, so it builds against the same sibling modules as the target
// selected directly. The selected link replaces the target among the members.
func TestResolveGoModuleThroughDirectoryLinkKeepsTargetWorkspace(t *testing.T) {
	// A physical parent keeps the member paths comparable where the temporary
	// directory itself sits below a link, as /var does on macOS.
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(parent, "x")
	writeSourceTestFile(t, filepath.Join(workspace, "go.work"), "go 1.26\n\nuse (\n\t./extension\n\t./lib\n)\n")
	writeSourceTestFile(t, filepath.Join(workspace, "lib", "go.mod"), "module example.com/lib\n\ngo 1.26\n")
	target := filepath.Join(workspace, "extension")
	writeSourceTestFile(t, filepath.Join(target, "go.mod"), "module example.com/x\n\ngo 1.26\n")
	writeSourceTestFile(t, filepath.Join(target, "extension.go"), "package x\nimport sdk \"github.com/Pi-in-Go/PiG/extensions/sdk\"\nfunc Extension() *sdk.Extension { return nil }\n")
	link := filepath.Join(parent, "extensions", "x")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	testenv.RequireDirectoryLink(t, target, link)

	direct, err := Resolve(target)
	if err != nil {
		t.Fatalf("Resolve(target): %v", err)
	}
	linked, err := Resolve(link)
	if err != nil {
		t.Fatalf("Resolve(link): %v", err)
	}
	lib := filepath.Join(workspace, "lib")
	if want := []string{target, lib}; !slices.Equal(direct.GoWorkspaceModules, want) {
		t.Fatalf("direct workspace = %q, want %q", direct.GoWorkspaceModules, want)
	}
	want := []string{link, lib}
	slices.Sort(want)
	if linked.Root != link || !slices.Equal(linked.GoWorkspaceModules, want) {
		t.Fatalf("linked root %q workspace %q, want root %q workspace %q", linked.Root, linked.GoWorkspaceModules, link, want)
	}
}

// #212: selecting a go.work member module that is itself an exact factory package resolves that module's factory, with
// the workspace kept as the compiler closure; it does not scan every member and report them all as ambiguous. The
// workspace root stays ambiguous.
func TestResolveGoWorkspaceMemberSelectsItsOwnFactory(t *testing.T) {
	workspace, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeSourceTestFile(t, filepath.Join(workspace, "go.work"), "go 1.26\n\nuse (\n\t./a\n\t./b\n)\n")
	for _, name := range []string{"a", "b"} {
		writeSourceTestFile(t, filepath.Join(workspace, name, "go.mod"), "module example.com/"+name+"\n\ngo 1.26\n")
		writeSourceTestFile(t, filepath.Join(workspace, name, "extension.go"), "package "+name+"\nimport sdk \"github.com/Pi-in-Go/PiG/extensions/sdk\"\nfunc Extension() *sdk.Extension { return nil }\n")
	}
	a, b := filepath.Join(workspace, "a"), filepath.Join(workspace, "b")
	for _, tc := range []struct{ root, module string }{{a, "example.com/a"}, {b, "example.com/b"}} {
		definition, err := Resolve(tc.root)
		if err != nil {
			t.Fatalf("Resolve(%s): %v", tc.root, err)
		}
		if definition.Form != Factory || definition.Root != tc.root || definition.ModulePath != tc.module || definition.Package != tc.module {
			t.Fatalf("Resolve(%s) = %+v, want the factory of %s at its own root", tc.root, definition, tc.module)
		}
		if want := []string{a, b}; !slices.Equal(definition.GoWorkspaceModules, want) {
			t.Fatalf("Resolve(%s) workspace = %q, want %q", tc.root, definition.GoWorkspaceModules, want)
		}
	}
	if _, err := Resolve(workspace); err == nil || !strings.Contains(err.Error(), "contains 2 func Extension() *sdk.Extension factories") {
		t.Fatalf("Resolve(workspace root) error = %v, want the two factories reported as ambiguous", err)
	}
}

// TestResolveFileWithoutLoaderMatchesNode keeps a non-executable file Node has
// no loader for, such as a packed .tgz a user installs, from being run as a
// program: it fails as upstream's import does.
func TestResolveFileWithoutLoaderMatchesNode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pkg-0.1.0.tgz")
	if err := os.WriteFile(path, []byte("\x1f\x8b\x08\x00"), 0o644); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Resolve(path)
	if _, ok := errors.AsType[*UnknownFileExtensionError](err); !ok {
		t.Fatalf("Resolve(%s) error = %v, want UnknownFileExtensionError", path, err)
	}
	if want := `Unknown file extension ".tgz" for ` + real; err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}
