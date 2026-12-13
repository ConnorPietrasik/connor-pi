//go:build !pig_strip_node_extensions

package coding

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// The same identity rules hold through every SDK transport this build carries
// (runner.ts sameMessages, restoreSystemMessages): a list of the same messages, or
// messages edited in place, keeps every system message where it was, while a
// reordered list or a list of fresh messages that equal the old ones in value
// collapses them into one leading system message. Each SDK writes a row in its own
// idiom: a fused Go extension mutates Pi's objects, and the Node runtime returns
// the messages it wants kept.
func TestContextPhaseIdentityThroughSDKTransports(t *testing.T) {
	collapsedReordered := []string{"system:first\n\nsecond", "user:two", "user:one"}
	collapsed := []string{"system:first\n\nsecond", "user:one", "user:two"}
	kept := []string{"system:first", "user:edited", "system:second", "user:two"}
	untouched := []string{"system:first", "user:one", "system:second", "user:two"}
	want := map[string][]string{"reorder": collapsedReordered, "equal": collapsed, "edit": kept, "same": untouched}
	goHandlers := map[string]func(sdk.Context, map[string]any) (any, error){
		"reorder": func(_ sdk.Context, data map[string]any) (any, error) {
			messages := data["messages"].([]any)
			messages[0], messages[1] = messages[1], messages[0]
			return nil, nil
		},
		"equal": func(_ sdk.Context, data map[string]any) (any, error) {
			messages := data["messages"].([]any)
			replacement := maps.Clone(messages[0].(map[string]any))
			return map[string]any{"messages": []any{replacement, messages[1]}}, nil
		},
		"edit": func(_ sdk.Context, data map[string]any) (any, error) {
			data["messages"].([]any)[0].(map[string]any)["content"] = "edited"
			return nil, nil
		},
		"same": func(_ sdk.Context, data map[string]any) (any, error) {
			return map[string]any{"messages": slices.Clone(data["messages"].([]any))}, nil
		},
	}
	nodeHandlers := map[string]string{
		"reorder": `event.messages.reverse();`,
		"equal":   `return { messages: [{ ...event.messages[0] }, event.messages[1]] };`,
		"edit":    `event.messages[0].content = "edited";`,
		"same":    `return { messages: [...event.messages] };`,
	}
	load := func(t *testing.T, config subprocess.ExtConfig) extension.Extension {
		t.Helper()
		host := subprocess.NewHost(t.TempDir())
		t.Cleanup(func() { host.Shutdown("test complete") })
		loaded, err := host.Load(t.Context(), config)
		if err != nil {
			t.Fatal(err)
		}
		return *loaded
	}
	for name, handler := range goHandlers {
		t.Run("fused-go/"+name, func(t *testing.T) {
			ext := sdk.New("context-" + name)
			ext.OnEvent("context", handler)
			host := subprocess.NewHost(t.TempDir())
			defer host.Shutdown("test complete")
			loaded, err := host.LoadInProcess(t.Context(), subprocess.ExtConfig{Name: "context-" + name, Enabled: true}, ext.RunWithConn)
			if err != nil {
				t.Fatal(err)
			}
			contextBoundaryThroughRunner(t, *loaded, want[name])
		})
	}
	for name, body := range nodeHandlers {
		t.Run("node/"+name, func(t *testing.T) {
			if _, err := exec.LookPath("node"); err != nil {
				t.Fatalf("node is required: %v", err)
			}
			source := filepath.Join(t.TempDir(), "index.mjs")
			if err := os.WriteFile(source, []byte(`export default function (pi) { pi.on("context", (event) => { `+body+` }); }`+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			contextBoundaryThroughRunner(t, load(t, subprocess.ExtConfig{Name: "context-" + name, Source: source, Enabled: true}), want[name])
		})
	}
}
