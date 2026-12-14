package codingagent

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// scriptedClipboard answers clipboard commands by their full command line and
// records every call, so a test asserts both the result and which backends ran.
type scriptedClipboard struct {
	responses map[string]fakeCall
	log       []string
}

func (s *scriptedClipboard) run(_ context.Context, name string, args ...string) ([]byte, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	s.log = append(s.log, line)
	if r, ok := s.responses[line]; ok {
		return r.out, r.err
	}
	return nil, errors.New("scriptedClipboard: command failed: " + line)
}

func withScriptedClipboard(t *testing.T, responses map[string]fakeCall) *scriptedClipboard {
	t.Helper()
	s := &scriptedClipboard{responses: responses}
	prev := clipboardRun
	clipboardRun = s.run
	t.Cleanup(func() { clipboardRun = prev })
	return s
}

func (s *scriptedClipboard) ran(prefix string) bool {
	return slices.ContainsFunc(s.log, func(line string) bool { return strings.HasPrefix(line, prefix) })
}

var linuxClipboardPNG = []byte("\x89PNG\r\n\x1a\nbody")

// Upstream readClipboardImageViaWlPaste returns null when the listing has no
// image type, and readClipboardImage only falls through to xclip on undefined:
// an empty Wayland clipboard must not surface stale X11 clipboard contents.
func TestReadClipboardImageEmptyWaylandDoesNotFallThroughToXclip(t *testing.T) {
	withEnv(t, map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"})
	s := withScriptedClipboard(t, map[string]fakeCall{
		"wl-paste --list-types":                      {out: []byte("text/plain\nUTF8_STRING\n")},
		"xclip -selection clipboard -t TARGETS -o":   {out: []byte("TARGETS\nimage/png\n")},
		"xclip -selection clipboard -t image/png -o": {out: linuxClipboardPNG},
	})
	data, mime, err := readClipboardImageLinux()
	if err != nil || data != nil || mime != "" {
		t.Fatalf("read = %q, %q, %v; want no image", data, mime, err)
	}
	if s.ran("xclip") {
		t.Fatalf("empty Wayland clipboard fell through to xclip: %v", s.log)
	}
}

// Upstream returns null when wl-paste reads zero bytes for the listed type.
func TestReadClipboardImageEmptyWaylandDataDoesNotFallThroughToXclip(t *testing.T) {
	withEnv(t, map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"})
	s := withScriptedClipboard(t, map[string]fakeCall{
		"wl-paste --list-types":                      {out: []byte("image/png\n")},
		"wl-paste --type image/png --no-newline":     {out: []byte{}},
		"xclip -selection clipboard -t TARGETS -o":   {out: []byte("image/png\n")},
		"xclip -selection clipboard -t image/png -o": {out: linuxClipboardPNG},
	})
	if data, _, _ := readClipboardImageLinux(); data != nil {
		t.Fatalf("read = %q; want no image", data)
	}
	if s.ran("xclip") {
		t.Fatalf("empty wl-paste read fell through to xclip: %v", s.log)
	}
}

// A failed wl-paste (undefined upstream) still falls through to xclip.
func TestReadClipboardImageFailedWaylandFallsThroughToXclip(t *testing.T) {
	withEnv(t, map[string]string{"WAYLAND_DISPLAY": "wayland-0"})
	withScriptedClipboard(t, map[string]fakeCall{
		"xclip -selection clipboard -t TARGETS -o":   {out: []byte("image/png\n")},
		"xclip -selection clipboard -t image/png -o": {out: linuxClipboardPNG},
	})
	data, mime, err := readClipboardImageLinux()
	if err != nil || mime != "image/png" || !bytes.Equal(data, linuxClipboardPNG) {
		t.Fatalf("read = %q, %q, %v; want xclip PNG", data, mime, err)
	}
}

// Upstream readClipboardImageViaXclip returns null when TARGETS succeeds but
// names no image type, instead of probing each supported type.
func TestReadClipboardImageXclipTargetsWithoutImageIsEmpty(t *testing.T) {
	withEnv(t, map[string]string{"DISPLAY": ":0"})
	s := withScriptedClipboard(t, map[string]fakeCall{
		"xclip -selection clipboard -t TARGETS -o":   {out: []byte("TARGETS\nUTF8_STRING\n")},
		"xclip -selection clipboard -t image/png -o": {out: linuxClipboardPNG},
	})
	if data, _, _ := readClipboardImageLinux(); data != nil {
		t.Fatalf("read = %q; want no image", data)
	}
	if want := []string{"xclip -selection clipboard -t TARGETS -o"}; !slices.Equal(s.log, want) {
		t.Fatalf("calls = %v, want %v", s.log, want)
	}
}

// When TARGETS fails, upstream 0.99.1 probes no image type: an unavailable
// TARGETS query leaves the clipboard unread (clipboard-image.ts:177), so a
// type the clipboard might hold is never requested blind.
func TestReadClipboardImageXclipTargetsFailureProbesNoType(t *testing.T) {
	withEnv(t, map[string]string{"DISPLAY": ":0"})
	s := withScriptedClipboard(t, map[string]fakeCall{
		"xclip -selection clipboard -t image/gif -o": {out: []byte("GIF89a")},
	})
	if data, _, _ := readClipboardImageLinux(); data != nil {
		t.Fatalf("read = %q; want no image", data)
	}
	if want := []string{"xclip -selection clipboard -t TARGETS -o"}; !slices.Equal(s.log, want) {
		t.Fatalf("calls = %v, want %v", s.log, want)
	}
}

// The preferred raw type keeps its advertised spelling, so "image/PNG" is
// requested as advertised and is the only type requested.
func TestReadClipboardImageXclipPreferredRawTypeKeepsSpelling(t *testing.T) {
	withEnv(t, map[string]string{"DISPLAY": ":0"})
	s := withScriptedClipboard(t, map[string]fakeCall{
		"xclip -selection clipboard -t TARGETS -o":   {out: []byte("image/PNG\n")},
		"xclip -selection clipboard -t image/PNG -o": {out: linuxClipboardPNG},
	})
	data, mime, _ := readClipboardImageLinux()
	if mime != "image/png" || !bytes.Equal(data, linuxClipboardPNG) {
		t.Fatalf("read = %q, %q; want png", data, mime)
	}
	want := []string{
		"xclip -selection clipboard -t TARGETS -o",
		"xclip -selection clipboard -t image/PNG -o",
	}
	if !slices.Equal(s.log, want) {
		t.Fatalf("calls = %v, want %v", s.log, want)
	}
}
