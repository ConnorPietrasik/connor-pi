package codingagent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/tui"
)

// Upstream handleClipboardPaste inserts clipboard text when the clipboard
// holds no image, and shows nothing: no preview, no status. Interactive mode
// showed "no image in clipboard" and never pasted text (GUARD-08).
func TestClipboardPasteWithoutAnImageInsertsText(t *testing.T) {
	withEnv(t, map[string]string{})
	useClipboardTextTestSeams(t, "darwin", map[string]string{},
		func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("no image") },
		func() *tui.NativeClipboard {
			return &tui.NativeClipboard{
				GetImage: func(context.Context) ([]byte, bool, error) { return nil, true, nil },
				GetText:  func(context.Context) (*string, bool, error) { return new("pasted text"), true, nil },
			}
		},
	)
	m := newSwitchTuiProbe(t)
	m.tuiInst.CancelPendingRender()
	t.Cleanup(m.teardownCurrentTui)

	m.handleClipboardImagePaste()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for m.editor.Text() != "pasted text" {
		select {
		case task := <-m.uiTaskCh:
			task()
		case <-deadline.C:
			t.Fatalf("editor = %q, want the clipboard text", m.editor.Text())
		}
	}
	m.clipboardReads.Wait()

	if lines := m.chatContainer.Render(80); len(lines) != 0 {
		t.Fatalf("paste added to the transcript: %q", strings.Join(lines, "\n"))
	}
}
