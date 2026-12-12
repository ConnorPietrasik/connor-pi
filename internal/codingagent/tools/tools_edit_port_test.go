package tools

// pi: packages/coding-agent/src/core/tools/edit-diff.ts

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
)

func assertApplicablePatch(t *testing.T, original, patch, want string) {
	t.Helper()
	// Use Pi's unchanged diff dependency as the upstream tests do, rather than
	// validate GenerateUnifiedPatch with another implementation of itself.
	root, err := filepath.EvalSymlinks("../../../extensions/sdk-ts/node_modules/@earendil-works/pi-coding-agent")
	if err != nil {
		t.Fatal(err)
	}
	input, err := json.Marshal([]string{original, patch})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", "-e", `const fs=require("node:fs"); const {applyPatch}=require(require.resolve("diff",{paths:[process.argv[1]]})); const [original,patch]=JSON.parse(fs.readFileSync(0,"utf8")); process.stdout.write(JSON.stringify(applyPatch(original,patch)));`, root)
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("applyPatch: %v: %s", err, out)
	}
	var got string
	if err := json.Unmarshal(out, &got); err != nil || got != want {
		t.Fatalf("applyPatch = %s, %v; want %q", out, err, want)
	}
}

func TestToolsWritePort(t *testing.T) {
	// .upstream/v0.87.1/packages/coding-agent/test/tools.test.ts:253
	t.Run("should write file contents", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "write-test.txt")
		result := runFileTool(t, &WriteTool{CWD: dir, Queue: NewFileMutationQueue()}, t.Context(), map[string]any{"path": path, "content": "Test content"})
		if result.IsError || result.Text() != "Successfully wrote to "+path || extension.ToolResultDetailsFor(result.Details) != nil {
			t.Fatalf("result = %+v", result)
		}
		assertMutationFile(t, path, "Test content")
	})
	// .upstream/v0.87.1/packages/coding-agent/test/tools.test.ts:263
	t.Run("should create parent directories", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "nested", "dir", "test.txt")
		result := runFileTool(t, &WriteTool{CWD: dir, Queue: NewFileMutationQueue()}, t.Context(), map[string]any{"path": path, "content": "Nested content"})
		requireTextParts(t, result, []string{"Successfully wrote"}, nil)
		assertMutationFile(t, path, "Nested content")
	})
}

func TestToolsEditCRLFPort(t *testing.T) {
	for _, tc := range []struct {
		name, original string
		edits          []editEntry
		want           string
		errorPart      string
	}{
		// .upstream/v0.87.1/packages/coding-agent/test/tools.test.ts:1299
		{"should match LF oldText against CRLF file content", "line one\r\nline two\r\nline three\r\n", []editEntry{{"line two\n", "replaced line\n"}}, "line one\r\nreplaced line\r\nline three\r\n", ""},
		// .upstream/v0.87.1/packages/coding-agent/test/tools.test.ts:1312
		{"should preserve CRLF line endings after edit", "first\r\nsecond\r\nthird\r\n", []editEntry{{"second\n", "REPLACED\n"}}, "first\r\nREPLACED\r\nthird\r\n", ""},
		// .upstream/v0.87.1/packages/coding-agent/test/tools.test.ts:1325
		{"should preserve LF line endings for LF files", "first\nsecond\nthird\n", []editEntry{{"second\n", "REPLACED\n"}}, "first\nREPLACED\nthird\n", ""},
		// .upstream/v0.87.1/packages/coding-agent/test/tools.test.ts:1338
		{"should detect duplicates across CRLF/LF variants", "hello\r\nworld\r\n---\r\nhello\nworld\n", []editEntry{{"hello\nworld\n", "replaced\n"}}, "", "Found 2 occurrences"},
		// .upstream/v0.87.1/packages/coding-agent/test/tools.test.ts:1351
		{"should preserve UTF-8 BOM after edit", "\uFEFFfirst\r\nsecond\r\nthird\r\n", []editEntry{{"second\n", "REPLACED\n"}}, "\uFEFFfirst\r\nREPLACED\r\nthird\r\n", ""},
		// .upstream/v0.87.1/packages/coding-agent/test/tools.test.ts:1364
		{"should preserve CRLF line endings and BOM in multi-edit mode", "\uFEFFfirst\r\nsecond\r\nthird\r\nfourth\r\n", []editEntry{{"second\n", "SECOND\n"}, {"fourth\n", "FOURTH\n"}}, "\uFEFFfirst\r\nSECOND\r\nthird\r\nFOURTH\r\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, _, after, failed := runEdit(t, tc.original, tc.edits)
			if tc.errorPart != "" {
				if !failed || !strings.Contains(text, tc.errorPart) {
					t.Fatalf("result = %q", text)
				}
				return
			}
			if failed || !strings.Contains(text, "Successfully replaced") || after != tc.want {
				t.Fatalf("result %q, after %q, want %q", text, after, tc.want)
			}
		})
	}
}

// edit-diff.ts:501-509: computeEditsDiff returns an EditDiffResult or an EditDiffError, never both, and the result carries the first changed line.
func TestComputeEditsDiffReturnsEitherAResultOrAnError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "preview.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, ok := ComputeEditsDiff(path, []EditReplacement{{"two", "2"}}, dir).(EditDiffResult)
	if !ok || result.Diff == "" || result.FirstChangedLine != 2 {
		t.Fatalf("result = %+v (%v), want a diff whose first changed line is 2", result, ok)
	}
	if failure, ok := ComputeEditsDiff(path, []EditReplacement{{"absent", "x"}}, dir).(EditDiffError); !ok || failure.Error == "" {
		t.Fatalf("a replacement that does not match must be an EditDiffError, got %+v", failure)
	}
}
