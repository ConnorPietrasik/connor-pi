package codingagent

import (
	"fmt"
	"math/rand"
	"strings"
)

type bashComplete struct {
	Exit      *int   `json:"exit"`
	Cancelled bool   `json:"cancelled"`
	Truncated bool   `json:"truncated"`
	Path      string `json:"path,omitempty"`
}

type bashProbe struct {
	Command  string              `json:"command"`
	Exclude  bool                `json:"exclude"`
	Pad      int                 `json:"pad"`
	Width    int                 `json:"width"`
	Chunks   []string            `json:"chunks"`
	Complete *bashComplete       `json:"complete,omitempty"`
	Bindings map[string][]string `json:"bindings,omitempty"`
}

// bash-execution.ts:35-60,92-215 against pinned Pi: the running header and loader hint, the collapsed and expanded output,
// the hidden-lines hint, the cancelled / exit / truncation status rows and the context truncation of very long output, at several
// widths, output pads and cancel bindings.

// randomBashProbes draws output chunks that split lines, escape sequences and multi-byte characters anywhere, with CR, backspace, NUL, bell, SGR and cursor sequences, OSC hyperlinks, wide and combining text and very long lines, plus every completion state, output pads from 0 to 3 and widths from 5 to 100.
func randomBashProbes() []bashProbe {
	rng := rand.New(rand.NewSource(20261018))
	pieces := []string{"", "x", "line\n", "alpha beta gamma\n", "日本語のテキスト\n", "e\u0301\n", "😀 ok\n", "\r", "\r\n", "\b", "\x00", "\a", "\x1b[31mred", "\x1b[0m", "\x1b[2K", "\x1b[1;1H", "\x1b]8;;http://x\x1b\\link\x1b]8;;\x1b\\", "\ttab\t", "\x1b[", "\x1b", "\x1b[38;5;", "208m", strings.Repeat("w", 120), strings.Repeat("日", 70), "\u2028", "\u200b", " \n", "\n\n"}
	commands := []string{"make test", "echo hi", "ls -la | grep x", "echo a\necho b\t$HOME", "日本語", "x" + strings.Repeat("y", 150), "", "\x1b[31mred\x1b[0m"}
	var probes []bashProbe
	for range 400 {
		chunks := make([]string, rng.Intn(14))
		for i := range chunks {
			chunks[i] = pieces[rng.Intn(len(pieces))]
		}
		if rng.Intn(6) == 0 {
			var many strings.Builder
			for i := range 20 + rng.Intn(3000) {
				fmt.Fprintf(&many, "row %d %s\n", i, pieces[rng.Intn(len(pieces))])
			}
			chunks = append(chunks, many.String())
		}
		probe := bashProbe{Command: commands[rng.Intn(len(commands))], Exclude: rng.Intn(5) == 0, Pad: rng.Intn(4), Width: 5 + rng.Intn(96), Chunks: chunks}
		if rng.Intn(4) != 0 {
			c := &bashComplete{Cancelled: rng.Intn(4) == 0, Truncated: rng.Intn(3) == 0}
			if rng.Intn(2) == 0 {
				code := rng.Intn(3)
				c.Exit = &code
			}
			if rng.Intn(2) == 0 {
				c.Path = "/tmp/full.log"
			}
			probe.Complete = c
		}
		probes = append(probes, probe)
	}
	return probes
}

func firstBashFrameDifference(got, want [][]string) string {
	for frame := range min(len(got), len(want)) {
		for row := range max(len(got[frame]), len(want[frame])) {
			var g, w string
			if row < len(got[frame]) {
				g = got[frame][row]
			}
			if row < len(want[frame]) {
				w = want[frame][row]
			}
			if g != w {
				return fmt.Sprintf("frame %d row %d: Pig %q, Pi %q (%d vs %d rows)", frame, row, g, w, len(got[frame]), len(want[frame]))
			}
		}
	}
	return "frames equal"
}

func clipBashOutput(s string) string {
	if len(s) > 40 {
		return s[:40] + "..."
	}
	return s
}
