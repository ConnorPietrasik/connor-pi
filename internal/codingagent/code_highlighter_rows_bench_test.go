package codingagent

import (
	"encoding/json"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
)

// BenchmarkCompleteRowRedraw is one redraw of a finished write call (a 1500-line Go file): the redraw an expand toggle
// causes.
func BenchmarkCompleteRowRedraw(b *testing.B) {
	writeArgs, err := json.Marshal(map[string]string{"path": "sample.go", "content": writeSource(1500)})
	if err != nil {
		b.Fatal(err)
	}
	b.Run("write", func(b *testing.B) {
		context := extension.ToolRenderContext{State: map[string]any{}, Cwd: "/work", ArgsComplete: true}
		writeRenderCall(writeArgs, nil, context).Render(120)
		b.ReportAllocs()
		for b.Loop() {
			context.LastComponent = writeRenderCall(writeArgs, nil, context)
			context.LastComponent.Render(120)
		}
	})
}
