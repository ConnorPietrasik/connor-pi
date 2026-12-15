
package codingagent

import (
	"sync/atomic"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
	"github.com/Pi-in-Go/PiG/tui"
)

// This build does not link a mermaid renderer, so mermaid code blocks stay raw, as in mermaid mode "off". It still reports itself stripped, so `pig` does not advertise diagram rendering.

func init() { pigstrip.Strip(pigstrip.ListFeatures, pigstrip.Mermaid) }

func createMermaidMarkdownTransformer(func() string, *tui.Theme) extension.MarkdownTransformer {
	return rawMermaidMarkdown
}

func createCountedMermaidMarkdownTransformer(func() string, *tui.Theme, *atomic.Int64) extension.MarkdownTransformer {
	return rawMermaidMarkdown
}
