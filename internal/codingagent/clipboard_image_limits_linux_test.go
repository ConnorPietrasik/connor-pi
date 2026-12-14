package codingagent

// pi: packages/coding-agent/src/utils/clipboard.ts

// pi: packages/coding-agent/src/utils/clipboard-image.ts

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/tui"
)

// Upstream bounds every clipboard command: DEFAULT_LIST_TIMEOUT_MS (1 s) for type listings and
// runClipboardCommand's own 3 s for every data read (clipboard-image.ts, clipboard-command.ts).
// A longer bound would let a hung compositor stall a paste.
func TestClipboardImageCommandsKeepUpstreamTimeouts(t *testing.T) {
	budgets := map[string]time.Duration{}
	record := func(ctx context.Context, name string, args ...string) ([]byte, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Errorf("%s %v has no deadline", name, args)
		}
		budgets[name+" "+strings.Join(args, " ")] = time.Until(deadline)
		switch name {
		case "wl-paste":
			if args[0] == "--list-types" {
				return []byte("text/plain\n"), nil
			}
		case "xclip":
			if slices.Contains(args, "TARGETS") {
				return []byte("image/png\n"), nil
			}
			return linuxClipboardPNG, nil
		}
		return nil, os.ErrNotExist
	}
	withEnv(t, map[string]string{"WAYLAND_DISPLAY": "wayland-0"})
	previous := clipboardRun
	clipboardRun = record
	t.Cleanup(func() { clipboardRun = previous })

	// Wayland that lists no image: nothing falls through to xclip.
	if _, _, err := readClipboardImageLinux(); err != nil {
		t.Fatal(err)
	}
	// Wayland that fails: xclip lists, then reads the data.
	clipboardRun = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == "wl-paste" {
			return nil, os.ErrNotExist
		}
		return record(ctx, name, args...)
	}
	if _, _, err := readClipboardImageLinux(); err != nil {
		t.Fatal(err)
	}
	// Wayland with an image: the listing, then the data read.
	clipboardRun = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == "wl-paste" && args[0] == "--list-types" {
			deadline, _ := ctx.Deadline()
			budgets["wl-paste --list-types"] = time.Until(deadline)
			return []byte("image/png\n"), nil
		}
		return record(ctx, name, args...)
	}
	if _, _, err := readClipboardImageLinux(); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]time.Duration{
		"wl-paste --type image/png --no-newline":     3 * time.Second,
		"xclip -selection clipboard -t image/png -o": 3 * time.Second,
		"wl-paste --list-types":                      time.Second,
		"xclip -selection clipboard -t TARGETS -o":   time.Second,
	} {
		got, ok := budgets[key]
		if !ok || got > want || got < want-500*time.Millisecond {
			t.Errorf("%s budget = %v (seen %v), want %v", key, got, ok, want)
		}
	}
}

// Upstream readClipboardImageViaNativeClipboard labels bytes that no supported format matches "application/octet-stream", and
// readClipboardImage then tries to convert them to PNG and returns null when they do not decode. The bytes never reach the
// caller labelled as an image.
func TestClipboardImageNativeBytesOfUnknownFormatAreNotReturnedAsAnImage(t *testing.T) {
	oldPlatform, oldNative := clipboardGOOS, getNativeClipboard
	t.Cleanup(func() { clipboardGOOS, getNativeClipboard = oldPlatform, oldNative })
	clipboardGOOS = "darwin"
	getNativeClipboard = func() *tui.NativeClipboard {
		return &tui.NativeClipboard{GetImage: func(context.Context) ([]byte, bool, error) {
			return []byte("not an image at all"), true, nil
		}}
	}
	data, mime, err := ReadClipboardImage()
	if err != nil || data != nil || mime != "" {
		t.Fatalf("ReadClipboardImage = %q, %q, %v; want nothing", data, mime, err)
	}
}

// Upstream extensionForImageMimeType maps the four supported types to png, jpg, webp and gif after stripping parameters and
// case, and returns null for anything else; the paste caller then names the file ".png" (clipboard-image.ts, interactive-mode.ts).
func TestClipboardImageExtensions(t *testing.T) {
	for mime, want := range map[string]string{
		"image/png": "png", "image/jpeg": "jpg", "IMAGE/WEBP": "webp", "image/gif; q=1": "gif", "image/bmp": "", "text/plain": "", "": "",
	} {
		if got := ExtensionForImageMIME(mime); got != want {
			t.Errorf("ExtensionForImageMIME(%q) = %q, want %q", mime, got, want)
		}
	}
	t.Setenv("TMPDIR", t.TempDir())
	for mime, want := range map[string]string{"image/jpeg": ".jpg", "image/bmp": ".png", "": ".png"} {
		path, err := SaveClipboardImageToTempFile([]byte("x"), mime)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(path, want) {
			t.Errorf("SaveClipboardImageToTempFile(%q) = %s, want suffix %s", mime, path, want)
		}
	}
}
