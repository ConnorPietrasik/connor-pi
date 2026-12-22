package tui

import "testing"

// No word dictionaries: word movement over a CJK run moves over the whole run.
// Cursor columns are UTF-16 units.
func TestEditor_WordBoundaryDictionary(t *testing.T) {
	e := NewEditor()
	if got := e.prevWordStart("学生です", 4); got != 0 {
		t.Fatalf("prevWordStart(学生です, 4) = %d, want 0", got)
	}
	if got := e.nextWordEnd("学生です", 0); got != 4 {
		t.Fatalf("nextWordEnd(学生です, 0) = %d, want 4", got)
	}
}
