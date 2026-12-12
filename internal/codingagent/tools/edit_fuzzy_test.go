package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runEdit writes content to a temp file, runs one edit call, and returns the
// result and the file's new content.
func runEdit(t *testing.T, content string, edits []editEntry) (string, *EditToolDetails, string, bool) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(editParams{Path: file, Edits: edits})
	res, err := (&EditTool{CWD: dir, Queue: NewFileMutationQueue()}).Execute(context.Background(), "", args, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	details, _ := res.Details.(*EditToolDetails)
	return res.Text(), details, string(after), res.IsError
}

// TOOL-03: a fuzzy match must rewrite only the lines it touches. Upstream
// copies every other line byte-for-byte from the original.
func TestEdit_FuzzyMatchPreservesUntouchedLines(t *testing.T) {
	original := "Title — with “quotes”  \nhard break  \nchange ‘me’\nx²\n"
	_, details, after, isErr := runEdit(t, original, []editEntry{{OldText: "change 'me'", NewText: "changed"}})
	if isErr {
		t.Fatal("edit failed")
	}
	want := "Title — with “quotes”  \nhard break  \nchanged\nx²\n"
	if after != want {
		t.Fatalf("file = %q, want %q", after, want)
	}
	if details == nil || !strings.Contains(details.Patch, "\n-change ‘me’\n+changed\n") || strings.Contains(details.Patch, "\n-Title") {
		t.Fatalf("diff/patch must cover only the changed line: %+v", details)
	}
}

// The patch of a fuzzy multi-edit removes only the targeted original lines.
func TestEditFuzzyPatchCoversOnlyTouchedLines(t *testing.T) {
	original := "keep before  \nfirst target  \nfirst after\nkeep middle   \nsecond target  \nsecond after\nkeep after  \n"
	_, details, _, isErr := runEdit(t, original, []editEntry{
		{"first target\nfirst after", "FIRST\nFIRST2"},
		{"second target\nsecond after", "SECOND\nSECOND2"},
	})
	if isErr || details == nil {
		t.Fatal("edit failed")
	}
	var removed []string
	for line := range strings.SplitSeq(details.Patch, "\n") {
		if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
			removed = append(removed, line[1:])
		}
	}
	want := []string{"first target  ", "first after", "second target  ", "second after"}
	if strings.Join(removed, "|") != strings.Join(want, "|") {
		t.Fatalf("removed lines = %q, want %q", removed, want)
	}
}

// CDT-001: untouched lines are copied byte-for-byte, trailing NULs included
// (upstream splitLinesWithEndings is content.match(/[^\n]*\n|[^\n]+/g)).
func TestFuzzyEditKeepsTrailingNULBytes(t *testing.T) {
	got, err := applyEditsToNormalizedContent("target x\nkeep\x00\x00", []editEntry{{OldText: "target x", NewText: "done"}}, "file")
	if err != nil {
		t.Fatal(err)
	}
	if want := "done\nkeep\x00\x00"; got.newContent != want {
		t.Fatalf("content = %q, want %q", got.newContent, want)
	}
	for in, want := range map[string][]string{
		"":           nil,
		"a":          {"a"},
		"a\n":        {"a\n"},
		"a\n\nb\x00": {"a\n", "\n", "b\x00"},
	} {
		if got := splitLinesWithEndings(in); strings.Join(got, "|") != strings.Join(want, "|") || len(got) != len(want) {
			t.Errorf("splitLinesWithEndings(%q) = %q, want %q", in, got, want)
		}
	}
}
