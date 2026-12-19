package codingagent

import (
	"errors"
	"github.com/Pi-in-Go/PiG/tui"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// H2 regression: userBashResultOverride must preserve fullOutputError so interactive
// mode passes it to both SetCompleteWithOutputAndError and RecordUserBashResult.
func TestUserBashResultOverridePreservesFullOutputError(t *testing.T) {
	exit := 0
	override := map[string]any{
		"output":          "tail\n",
		"exitCode":        exit,
		"cancelled":       false,
		"truncated":       true,
		"fullOutputError": "ENOSPC: no space left on device, write",
	}
	res := userBashResultOverride(override)
	if !res.Truncated || res.FullOutputPath != "" || res.FullOutputError != "ENOSPC: no space left on device, write" {
		t.Fatalf("userBashResultOverride = %+v, want FullOutputError preserved", res)
	}

	// Verify the interactive block renders the error when completed with SetCompleteWithOutputAndError.
	block := tui.NewBashExecutionComponent("seq 3000", nil, false, 1)
	block.SetCompleteWithOutputAndError(res.ExitCode, res.Cancelled, res.Truncated, res.Output, res.FullOutputPath, res.FullOutputError)
	rendered := strings.Join(strings.Fields(strings.Join(block.Render(120), " ")), " ")
	if !strings.Contains(rendered, "Output truncated. Could not save the full output: ENOSPC: no space left on device, write") {
		t.Fatalf("rendered block missing fullOutputError warning: %q", rendered)
	}
}

// M1 (Pi 943a99e3c external-editor.test.ts:65): opening external editor against an unwritable/missing
// temp dir returns *ExternalEditorFailure with Node-style ENOENT message instead of panicking.
func TestOpenExternalEditorReportsMissingTempDirUpstream(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-editor-tmp", "tmp")
	t.Setenv("TMPDIR", missing)
	t.Setenv("TEMP", missing)
	t.Setenv("TMP", missing)

	got, err := OpenExternalEditor(t.Context(), "original", "true")
	if got != "original" {
		t.Fatalf("content = %q, want %q", got, "original")
	}
	var failure *ExternalEditorFailure
	if !errors.As(err, &failure) {
		t.Fatalf("err = %T (%v), want *ExternalEditorFailure", err, err)
	}
	pattern := regexp.MustCompile(`^External editor failed: ENOENT.*; prompt unchanged$`)
	if !pattern.MatchString(failure.Message) {
		t.Fatalf("failure.Message = %q, want match %s", failure.Message, pattern)
	}
}
