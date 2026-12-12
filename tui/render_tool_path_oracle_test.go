package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"
)

type toolPathProbe struct {
	Path          *string `json:"path"`
	Cwd           string  `json:"cwd"`
	Home          string  `json:"home"`
	Hyperlinks    bool    `json:"hyperlinks"`
	Theme         string  `json:"theme"`
	EmptyFallback *string `json:"emptyFallback"`
}

type toolPathResult struct {
	Out   *string `json:"out,omitempty"`
	Error string  `json:"error,omitempty"`
}

// renderToolPathProbe renders one probe with Pig in the probe's home directory, capabilities and theme.
func renderToolPathProbe(t testing.TB, probe toolPathProbe) string {
	t.Setenv("HOME", probe.Home)
	SetCapabilities(TerminalCapabilities{TrueColor: true, Hyperlinks: probe.Hyperlinks})
	SetTheme(probe.Theme)
	fallback := ""
	if probe.EmptyFallback != nil {
		fallback = *probe.EmptyFallback
	}
	path := ""
	if probe.Path != nil {
		path = *probe.Path
	}
	return renderToolPathArg(path, probe.Path != nil, probe.Cwd, fallback)
}

// The corpus leaves out "/home/probex/f.go" and "/home/probe/"; TestRenderToolPathHonorsPiGeneratedExpectations pins that the home directory is anchored at a path segment and the rest normalized (Pi 1be312b4, #10488).
func toolPathProbes() []toolPathProbe {
	str := func(s string) *string { return &s }
	paths := []*string{nil, str(""), str("a.txt"), str("src/main.go"), str("./x/../y"), str("/abs/file.go"), str("/home/probe/proj/f.go"), str("/home/probe"), str("~"), str("~/notes.md"), str("~user/x"),
		str("with space/ü ñ 日本語.txt"), str("hash#and?query%percent"), str("quote'\"<>|\\back"), str("dir/"), str("//double//slash"), str("C:\\Users\\x\\f.txt"), str("a\tb"), str("\x1b[31mred"), str(".hidden"), str("../up/f"), str("/")}
	var probes []toolPathProbe
	for _, theme := range []string{"dark", "light"} {
		for _, hyperlinks := range []bool{false, true} {
			for _, p := range paths {
				for _, cwd := range []string{"/work/dir", "/home/probe/proj", "/"} {
					for _, fallback := range []*string{nil, str(""), str("fallback.txt")} {
						probes = append(probes, toolPathProbe{Path: p, Cwd: cwd, Home: "/home/probe", Hyperlinks: hyperlinks, Theme: theme, EmptyFallback: fallback})
					}
				}
			}
		}
	}
	return probes
}

// TestRenderToolPathProbeDump prints the corpus for the Pi side of the render-tool-path parity scenario.
func TestRenderToolPathProbeDump(t *testing.T) {
	line, err := json.Marshal(toolPathProbes())
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("toolpath-probes:%s\n", line)
}

// TestRenderToolPathParity prints Pig's rendering of the corpus, one JSON line per probe, for the render-tool-path parity scenario.
func TestRenderToolPathParity(t *testing.T) {
	previousCaps, previousTheme := GetCapabilities(), ActiveTheme()
	t.Cleanup(func() {
		SetCapabilities(previousCaps)
		storeActiveTheme(previousTheme)
	})
	for _, probe := range toolPathProbes() {
		out := renderToolPathProbe(t, probe)
		var line bytes.Buffer
		encoder := json.NewEncoder(&line)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(toolPathResult{Out: &out}); err != nil {
			t.Fatal(err)
		}
		fmt.Printf("toolpath-observation:%s", line.String())
	}
}
