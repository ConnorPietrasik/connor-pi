package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"
)

// renderToolPathBoundaryProbes are the renderToolPath boundaries the corpus of TestRenderToolPathMatchesPi leaves out: the home directory itself, with and
// without a trailing separator, the root and a home that is a parent of the working directory, paths that share only a string prefix
// with the home directory or leave it through "..", "~" forms that the hyperlink's resolution expands, file URLs a resolution turns into paths (and the ones
// that make Pi's fileURLToPath throw), and relative paths whose working directory lies inside the home directory.
func renderToolPathBoundaryProbes() []toolPathProbe {
	str := func(s string) *string { return &s }
	paths := []*string{
		str("/home/probe/"), str("/home/probe"), str("/home/probex/f.go"), str("/home/pro"), str("/home/probe/./a"), str("/home/probe/../probe/a"), str("/home/probe/../other/a"),
		str("//home/probe/a"), str("/home/probe//a"), str("/HOME/probe/a"), str("/home/probe/a/../.."), str("/home/probe/a b/日本語.go"),
		str("~/"), str("~//x"), str("~/../x"), str("~/.."), str("~x"), str("a~/b"),
		str("file:///tmp/a%20b"), str("file:///home/probe/x"), str("file://localhost/tmp/x"), str("file://host/x"), str("file:///a%2Fb"), str("file:///a%00b"), str("file://"),
		str("@src/a.go"), str("\u00a0lead"), str("trail "), str("  "), str("."), str(".."), str("a/b/../../.."), str("x/\x00/y"),
	}
	var probes []toolPathProbe
	for _, home := range []string{"/home/probe", "/home/probe/", "/", "/home/probe/sub"} {
		for _, hyperlinks := range []bool{false, true} {
			for _, p := range paths {
				for _, cwd := range []string{"/work/dir", "/home/probe/proj", "/home/probe"} {
					probes = append(probes, toolPathProbe{Path: p, Cwd: cwd, Home: home, Hyperlinks: hyperlinks, Theme: "dark"})
				}
			}
		}
	}
	// A fallback stands in for an empty path only: it is shortened and linked like a path, and a path is never replaced by it.
	for _, fallback := range []string{"/home/probe/fb.txt", "~/fb", "fb space", ""} {
		for _, p := range []*string{str(""), str("a.txt"), nil} {
			for _, hyperlinks := range []bool{false, true} {
				probes = append(probes, toolPathProbe{Path: p, Cwd: "/home/probe/proj", Home: "/home/probe", Hyperlinks: hyperlinks, Theme: "light", EmptyFallback: str(fallback)})
			}
		}
	}
	return probes
}

// boundaryToolPathResult is what renderToolPath yields for a probe: its rendering, or the error it throws where its hyperlink cannot be named. The call
// renderers raise ToolPathLinkError in that case and the card draws its fallback.
func boundaryToolPathResult(t testing.TB, probe toolPathProbe) toolPathResult {
	out := renderToolPathProbe(t, probe)
	if probe.Path != nil && (probe.EmptyFallback == nil || *probe.Path != "") {
		if err := ToolPathLinkError(*probe.Path, probe.Cwd); err != nil {
			return toolPathResult{Error: truncateRunes(err.Error(), 80)}
		}
	}
	return toolPathResult{Out: &out}
}

// TestRenderToolPathBoundaryProbeDump prints the boundary corpus for the Pi side of the render-tool-path-boundaries parity scenario.
func TestRenderToolPathBoundaryProbeDump(t *testing.T) {
	line, err := json.Marshal(renderToolPathBoundaryProbes())
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("toolpath-probes:%s\n", line)
}

// TestRenderToolPathBoundaryParity prints Pig's rendering of the boundary corpus, one JSON line per probe, for the render-tool-path-boundaries parity scenario.
func TestRenderToolPathBoundaryParity(t *testing.T) {
	previousCaps, previousTheme := GetCapabilities(), ActiveTheme()
	t.Cleanup(func() {
		SetCapabilities(previousCaps)
		storeActiveTheme(previousTheme)
	})
	for _, probe := range renderToolPathBoundaryProbes() {
		var line bytes.Buffer
		encoder := json.NewEncoder(&line)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(boundaryToolPathResult(t, probe)); err != nil {
			t.Fatal(err)
		}
		fmt.Printf("toolpath-observation:%s", line.String())
	}
}

// truncateRunes is String(message).slice(0, n) for the ASCII messages Pi's resolution throws.
func truncateRunes(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
