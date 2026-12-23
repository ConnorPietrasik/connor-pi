package codingagent

import (
	"io"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/tui"
	"github.com/Pi-in-Go/PiG/tui/widthx"
)

func TestEditorSlotTreeSelectorTakesAndReturnsFocus(t *testing.T) {
	input := make(chan []byte)
	m := &InteractiveMode{editor: tui.NewEditor(), editorContainer: tui.NewContainer(), layout: tui.NewContainer(), modalInputCh: input}
	m.tuiInst = tui.NewWithOutput(io.Discard, 120, 40)
	m.tuiInst.SetFocus(m.editor)
	ts := newTestTree()

	done := make(chan bool)
	go func() { _, ok := m.runEditorSlotTreeSelector(ts); done <- ok }()
	input <- []byte("x")
	input <- []byte("\x1b[1;1:3A") // a key release is dropped: the previous chunk is fully handled and rendered when this one is received
	if m.tuiInst.GetFocusedComponent() != ts {
		t.Errorf("focus = %T, want the tree selector", m.tuiInst.GetFocusedComponent())
	}
	// pi main 2cfab7c26 (#9157): the focus the mode gives the selector shows the search cursor.
	if !strings.Contains(strings.Join(ts.Render(80), "\n"), widthx.CursorMarker+"\x1b[7m \x1b[27m") {
		t.Error("the focused /tree selector draws no search cursor")
	}
	input <- []byte("\x1b") // clears the search query
	input <- []byte("\x1b")
	<-done
	if m.tuiInst.GetFocusedComponent() != m.editor {
		t.Errorf("focus after close = %T, want the editor", m.tuiInst.GetFocusedComponent())
	}
	if strings.Contains(strings.Join(ts.Render(80), "\n"), widthx.CursorMarker) {
		t.Error("the closed /tree selector still draws the search cursor")
	}
}

