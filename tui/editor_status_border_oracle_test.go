package tui

import (
	"encoding/json"
	"fmt"
	"testing"
)

type editorStatusProbe struct {
	Theme    string   `json:"theme"`
	Level    string   `json:"level"`
	Message  string   `json:"message"`
	Frames   []string `json:"frames"`
	Ticks    int      `json:"ticks"`
	Rows     int      `json:"rows"`
	Ups      int      `json:"ups"`
	PaddingX int      `json:"paddingX"`
	Width    int      `json:"width"`
}

func editorStatusProbes() []editorStatusProbe {
	var probes []editorStatusProbe
	frames := [][]string{nil, {"x"}, {"⠋", "⠙", "⠹"}, {"🚀", "🌕"}}
	for _, theme := range []string{"dark", "light"} {
		for _, level := range []string{"off", "high"} {
			for _, message := range []string{"Working", "", "A considerably longer working message than most"} {
				for _, fr := range frames {
					for _, ticks := range []int{0, 1, 2} {
						for _, shape := range [][2]int{{0, 0}, {6, 0}, {30, 4}} {
							for _, width := range []int{2, 4, 8, 12, 20, 30, 40, 80} {
								probes = append(probes, editorStatusProbe{Theme: theme, Level: level, Message: message, Frames: fr, Ticks: ticks, Rows: shape[0], Ups: shape[1], PaddingX: ticks, Width: width})
							}
						}
					}
				}
			}
		}
	}
	// Every width around the points where the overflow label and the status stop fitting.
	for _, message := range []string{"Working", "Hi", "A considerably longer working message than most"} {
		for _, fr := range [][]string{nil, {"🚀", "🌕"}} {
			for _, shape := range [][2]int{{0, 0}, {30, 0}, {30, 4}} {
				for width := 2; width <= 64; width++ {
					probes = append(probes, editorStatusProbe{Theme: "dark", Level: "high", Message: message, Frames: fr, Rows: shape[0], Ups: shape[1], Width: width})
				}
			}
		}
	}
	return probes
}

// renderEditorStatusProbe renders one probe's editor with Pig, in the probe's theme.
func renderEditorStatusProbe(probe editorStatusProbe) []string {
	SetCapabilities(TerminalCapabilities{TrueColor: true})
	SetTheme(probe.Theme)
	e := NewEditor()
	e.EmbedWorkingStatus = true
	e.ThinkingLevel = probe.Level
	e.SetFocused(true)
	e.SetPaddingX(probe.PaddingX)
	for j := range probe.Rows {
		if j > 0 {
			e.HandleInput("\n")
		}
		for _, ch := range fmt.Sprintf("row %d", j) {
			e.HandleInput(string(ch))
		}
	}
	for range probe.Ups {
		e.HandleInput("\x1b[A")
	}
	var options *LoaderIndicatorOptions
	if probe.Frames != nil {
		options = &LoaderIndicatorOptions{Frames: probe.Frames}
	}
	indicator := &StatusIndicator{Kind: "working", Loader: NewLoader(nil, ThemeFg("accent"), ThemeFg("muted"), probe.Message, options)}
	for range probe.Ticks {
		indicator.Tick()
	}
	e.SetWorkingStatusIndicator(indicator)
	return e.Render(probe.Width)
}

// TestEditorStatusBorderProbeDump prints the corpus for the Pi side of the editor-status-border parity scenario.
func TestEditorStatusBorderProbeDump(t *testing.T) {
	line, err := json.Marshal(editorStatusProbes())
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("editorstatus-probes:%s\n", line)
}

// TestEditorStatusBorderParity prints Pig's renders of the corpus, one JSON line per probe, for the editor-status-border parity scenario.
func TestEditorStatusBorderParity(t *testing.T) {
	previousCaps, previousTheme := GetCapabilities(), ActiveTheme()
	t.Cleanup(func() {
		SetCapabilities(previousCaps)
		storeActiveTheme(previousTheme)
	})
	for _, probe := range editorStatusProbes() {
		line, err := json.Marshal(renderEditorStatusProbe(probe))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("editorstatus-observation:%s\n", line)
	}
}
