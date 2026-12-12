package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

type editorScrollProbe struct {
	Rows     int `json:"rows"`
	Ups      int `json:"ups"`
	PaddingX int `json:"paddingX"`
	Width    int `json:"width"`
}

func editorScrollProbes(t testing.TB) []editorScrollProbe {
	t.Helper()
	data, err := os.ReadFile("testdata/editor_scroll_probes.json")
	if err != nil {
		t.Fatal(err)
	}
	var probes []editorScrollProbe
	if err := json.Unmarshal(data, &probes); err != nil {
		t.Fatal(err)
	}
	return probes
}

func renderEditorScrollProbe(probe editorScrollProbe) []string {
	rows := make([]string, probe.Rows)
	for i := range rows {
		rows[i] = fmt.Sprintf("row %d", i)
	}
	e := NewEditor()
	e.BorderColor = func(s string) string { return s }
	e.SetFocused(true)
	e.SetPaddingX(probe.PaddingX)
	e.HandleInput("\x1b[200~" + strings.Join(rows, "\n") + "\x1b[201~")
	for range probe.Ups {
		e.HandleInput("\x1b[A")
	}
	return e.Render(probe.Width)
}

// TestEditorScrollBordersParity prints Pig's renders of the corpus, one JSON line per probe, for the editor-scroll-borders parity scenario.
func TestEditorScrollBordersParity(t *testing.T) {
	for _, probe := range editorScrollProbes(t) {
		line, err := json.Marshal(renderEditorScrollProbe(probe))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("editor-scroll-observation:%s\n", line)
	}
}
