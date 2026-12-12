package tui

import (
	"fmt"
	"math/rand"
)

type selectListProbe struct {
	Items      []selectListOracleItem `json:"items"`
	MaxVisible int                    `json:"maxVisible"`
	Width      int                    `json:"width"`
	Filter     string                 `json:"filter,omitempty"`
	// Layout holds the SelectListLayoutOptions widths; zero is unset in Go, so the probes only use positive widths or leave one out.
	Layout selectListOracleLayout `json:"layout"`
	//portlint:allow emptydrop the oracle input treats an absent map and an empty map alike, so nothing observable depends on the difference
	Bindings map[string][]string `json:"bindings,omitempty"`
	Keys     []string            `json:"keys"`
	Kitty    bool                `json:"kitty,omitempty"`
}

type selectListOracleLayout struct {
	Min int `json:"minPrimaryColumnWidth,omitempty"`
	Max int `json:"maxPrimaryColumnWidth,omitempty"`
}

type selectListOracleItem struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

type selectListResult struct {
	Steps  [][]string `json:"steps"`
	Frames [][]string `json:"frames"`
	// Selected is getSelectedItem()?.value after the initial state and after each key; null is "no item" (select-list.ts:269-272).
	Selected []*string `json:"selected"`
}

// randomSelectListProbes draws lists of random items (wide, combining and ANSI text, multi-line and padded descriptions, empty labels, repeated values), widths from 1 to 90, windows of 1 to 8 rows, layout bounds, filters and key scripts.
func randomSelectListProbes(bindings []map[string][]string) []selectListProbe {
	rng := rand.New(rand.NewSource(20261015))
	texts := []string{"", "a", "alpha", "Beta gamma", "日本語", "全角のテキスト", "e\u0301", "😀 emoji", "\x1b[31mred\x1b[0m", "tab\there", "line\nbreak", "  padded  ", "a very long label that will not fit in a narrow column at all", "İstanbul", "ΑΣ", "ς", "x"}
	keys := []string{"\x1b[A", "\x1b[B", "\x1b[A", "\x1b[B", "\r", "\n", "\x1b", "\x03", "\x1b[H", "\x1b[F", "j", "k", "\x0e", "\x10", "x", "\t"}
	filters := []string{"", "", "", "a", "al", "e", "日", "i", "i\u0307", "ασ", "zz", "LINE"}
	var probes []selectListProbe
	for range 400 {
		items := make([]selectListOracleItem, rng.Intn(14))
		for i := range items {
			items[i] = selectListOracleItem{Value: texts[rng.Intn(len(texts))] + fmt.Sprint(rng.Intn(3)), Label: texts[rng.Intn(len(texts))]}
			if rng.Intn(2) == 0 {
				items[i].Description = texts[rng.Intn(len(texts))]
			}
		}
		layout := selectListOracleLayout{}
		if rng.Intn(3) == 0 {
			layout = selectListOracleLayout{Min: 1 + rng.Intn(30), Max: 1 + rng.Intn(30)}
		}
		script := make([]string, rng.Intn(14))
		for i := range script {
			script[i] = keys[rng.Intn(len(keys))]
		}
		probes = append(probes, selectListProbe{Items: items, MaxVisible: 1 + rng.Intn(8), Width: 1 + rng.Intn(90), Filter: filters[rng.Intn(len(filters))], Layout: layout, Bindings: bindings[rng.Intn(len(bindings))], Keys: script})
	}
	return probes
}

func selectListFrameDifference(got, want [][]string) string {
	for f := range min(len(got), len(want)) {
		for l := range max(len(got[f]), len(want[f])) {
			var g, w string
			if l < len(got[f]) {
				g = got[f][l]
			}
			if l < len(want[f]) {
				w = want[f][l]
			}
			if g != w {
				return fmt.Sprintf("frame %d line %d:\n  pig %q\n  Pi  %q", f, l, g, w)
			}
		}
	}
	return fmt.Sprintf("frames equal (%d vs %d)", len(got), len(want))
}
