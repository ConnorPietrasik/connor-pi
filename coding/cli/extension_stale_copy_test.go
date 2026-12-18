package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func writeCopy(t *testing.T, dir string, files map[string]string, modified time.Time) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		writeStartupFixtureFile(t, path, content)
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatal(err)
		}
	}
}

func conflictBetween(owner, path string) codingagent.ToolConflict {
	return codingagent.ToolConflict{Path: path, Owner: owner, Tool: "ask"}
}

// Two copies of one install that register the same tool: the diagnostic names
// both directories and the one that is older.
func TestStaleCopyDiagnosticNamesBothPathsAndTheOlderCopy(t *testing.T) {
	root := t.TempDir()
	current, stale := filepath.Join(root, "kinsy-utils", "ask"), filepath.Join(root, "kinsy-utils-spec-pig-revision", "ask")
	files := map[string]string{"extension.go": "package ask\n", "go.mod": "module example.com/ask\n", "README.md": "ask\n"}
	writeCopy(t, current, files, time.Date(2026, 10, 8, 0, 0, 0, 0, time.UTC))
	writeCopy(t, stale, files, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC))
	configs := []subprocess.ExtConfig{{Name: "ask", Source: current}, {Name: "ask", Source: stale}}

	for name, conflict := range map[string]codingagent.ToolConflict{
		"the stale copy loads second": conflictBetween(current, stale),
		"the stale copy loads first":  conflictBetween(stale, current),
	} {
		t.Run(name, func(t *testing.T) {
			diagnostics := staleCopyDiagnostics([]codingagent.ToolConflict{conflict}, configs)
			if len(diagnostics) != 1 || diagnostics[0].Type != "warning" {
				t.Fatalf("diagnostics = %+v", diagnostics)
			}
			message := diagnostics[0].Message
			for _, want := range []string{current, stale, `register the tool "ask"`, "Remove the stale copy, " + stale + ", and keep " + current + "."} {
				if !strings.Contains(message, want) {
					t.Errorf("message lacks %q:\n%s", want, message)
				}
			}
		})
	}
}

// Different extensions that happen to register one tool name are Pi's plain conflict.
func TestStaleCopyDiagnosticIgnoresDifferentExtensions(t *testing.T) {
	root := t.TempDir()
	first, second := filepath.Join(root, "a"), filepath.Join(root, "b")
	now := time.Now()
	writeCopy(t, first, map[string]string{"extension.go": "package a\n// one\n", "go.mod": "module example.com/a\n"}, now)
	writeCopy(t, second, map[string]string{"main.go": "package b\n// two\n", "go.mod": "module example.com/b\n"}, now)
	configs := []subprocess.ExtConfig{{Name: "a", Source: first}, {Name: "b", Source: second}}
	if got := staleCopyDiagnostics([]codingagent.ToolConflict{conflictBetween(first, second)}, configs); len(got) != 0 {
		t.Fatalf("diagnostics = %+v", got)
	}
	// A conflict inside one directory is not a pair of copies.
	if got := staleCopyDiagnostics([]codingagent.ToolConflict{conflictBetween(first, first)}, configs); len(got) != 0 {
		t.Fatalf("diagnostics = %+v", got)
	}
}

// An install edited after it was copied shares few files with the copy, so file similarity does not find it. Two Go extensions that declare one module path are
// copies of one extension all the same: the warning names both install paths, as for an identical copy. Two with different module paths are different extensions.
func TestStaleCopyDiagnosticFindsAnEditedCopyByItsModulePath(t *testing.T) {
	root := t.TempDir()
	user, pkg, other := filepath.Join(root, "user", "ask"), filepath.Join(root, "package", "ask"), filepath.Join(root, "other", "ask")
	writeCopy(t, user, map[string]string{"main.go": "package main\n// old\n", "go.mod": "module example.com/ask\n"}, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC))
	writeCopy(t, pkg, map[string]string{"extension.go": "package ask\n// new\n", "util.go": "package ask\n"}, time.Date(2026, 10, 8, 0, 0, 0, 0, time.UTC))
	writeCopy(t, other, map[string]string{"main.go": "package main\n// unrelated\n"}, time.Now())
	configs := []subprocess.ExtConfig{
		{Name: "ask", Source: user, ModulePath: "example.com/ask"},
		{Name: "ask", Source: pkg, ModulePath: "example.com/ask"},
		{Name: "ask", Source: other, ModulePath: "example.com/other"},
	}
	got := staleCopyDiagnostics([]codingagent.ToolConflict{conflictBetween(user, pkg)}, configs)
	if len(got) != 1 || !strings.Contains(got[0].Message, user) || !strings.Contains(got[0].Message, pkg) || !strings.Contains(got[0].Message, "Remove the stale copy, "+user+", and keep "+pkg) {
		t.Fatalf("diagnostics = %+v", got)
	}
	if got := staleCopyDiagnostics([]codingagent.ToolConflict{conflictBetween(user, other)}, configs); len(got) != 0 {
		t.Fatalf("different module paths are different extensions: %+v", got)
	}
}
