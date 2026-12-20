package codingagent

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Pi-in-Go/PiG/tui"
)

const parityHarnessSamplePngBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aK9sAAAAASUVORK5CYII="

func parityHarnessEnabled() bool {
	return os.Getenv("PIG_PARITY_HARNESS") == "1"
}

func (m *InteractiveMode) probeClipboardRead() (string, error) {
	bytes, mime, err := readClipboardProbe(m.opts.AgentDir)
	if err != nil {
		return "", err
	}
	if len(bytes) == 0 || mime == "" {
		return "clipboard:none", nil
	}
	return "clipboard:" + mime + ":" + strconv.Itoa(len(bytes)), nil
}

func readClipboardProbe(agentDir string) ([]byte, string, error) {
	var (
		bytes []byte
		mime  string
	)
	withParityFixturePath(agentDir, func() {
		if data, kind, result := tryWlPaste(); result == clipboardImageFound {
			bytes, mime = data, kind
			return
		}
		if data, kind, result := tryXclip(); result == clipboardImageFound {
			bytes, mime = data, kind
		}
	})
	return bytes, mime, nil
}

func withParityFixturePath(agentDir string, fn func()) {
	fixtureBin := filepath.Join(agentDir, "bin")
	if _, err := os.Stat(fixtureBin); err != nil {
		fn()
		return
	}
	oldPath := os.Getenv("PATH")
	_ = os.Setenv("PATH", fixtureBin+string(os.PathListSeparator)+oldPath)
	defer func() { _ = os.Setenv("PATH", oldPath) }()
	fn()
}

func (m *InteractiveMode) probeImageFallback() (string, error) {
	img := tui.NewImage(parityHarnessSamplePngBase64, "image/png", tui.DefaultImageTheme(), tui.ImageOptions{Filename: "probe.png"}, nil)
	for _, line := range img.Render(80) {
		if strings.TrimSpace(line) != "" {
			return line, nil
		}
	}
	return "", nil
}

func (m *InteractiveMode) probeCancellableLoader() (string, error) {
	loader := tui.NewCancellableLoader(nil, nil, nil, "Working...", nil)
	aborted := false
	loader.OnAbort = func() { aborted = true }
	rendered := strings.Join(loader.Render(40), "\n")
	renderOK := strings.Contains(rendered, "Working...")
	loader.HandleInput("\x1b")
	ctxAborted := loader.Aborted()
	loader.Dispose()
	return "cancellable-loader:render=" + boolString(renderOK) + ":aborted=" + boolString(ctxAborted) + ":onAbort=" + boolString(aborted), nil
}

func boolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func (m *InteractiveMode) probeSelectList() (string, error) {
	list := tui.NewFilterableList("", []string{"a", "b", "c"})
	list.EnableSearch = false
	list.SetCursor(2)
	list.HandleInput("\x1b[6~")
	pageClamped := list.CursorIndex() == 2
	list.HandleInput("\x1b[B")
	wrapped := ""
	if list.CursorIndex() == 0 {
		wrapped = "a"
	}
	list.HandleInput("\r")
	selected := ""
	if list.SelectedIndex() == 0 {
		selected = "a"
	}
	cancelList := tui.NewFilterableList("", []string{"a"})
	cancelList.EnableSearch = false
	cancelList.HandleInput("\x1b")
	rendered := strings.Contains(strings.Join(list.Render(40), "\n"), "a")
	return fmt.Sprintf("select-list:render=%t:pageClamped=%t:wrap=%s:select=%s:cancel=%t",
		rendered, pageClamped, wrapped, selected, cancelList.Cancelled()), nil
}

