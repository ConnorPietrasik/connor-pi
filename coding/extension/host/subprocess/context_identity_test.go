//go:build !pig_strip_node_extensions

package subprocess

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/inproc"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

const nodeContextIdentityExtension = `export default function (pi) {
  pi.on("context", (event) => {
    if (event.messages[0].content === "replace") return { messages: [{ ...event.messages[0], content: "edited" }, event.messages[1]] };
    event.messages[0].content = "edited";
    if (event.messages[0].timestamp === 1) return { messages: event.messages };
  });
}
`

// Source: runner.ts emitContext/sameMessages. An SDK handler's in-place edit
// (returning nothing or the same list) crosses the wire as an unchanged
// conversation, so the Session keeps every system message in place; a new
// list is a replacement. REFNL-003.
func TestContextIdentityCrossesSDKTransports(t *testing.T) {
	loaders := map[string]func(t *testing.T) extension.Extension{
		"fused-go": func(t *testing.T) extension.Extension {
			ext := sdk.New("context-identity")
			ext.OnEvent("context", func(_ sdk.Context, data map[string]any) (any, error) {
				messages := data["messages"].([]any)
				first := messages[0].(map[string]any)
				if first["content"] == "replace" {
					copied := map[string]any{"role": first["role"], "content": "edited", "timestamp": first["timestamp"]}
					return map[string]any{"messages": []any{copied, messages[1]}}, nil
				}
				first["content"] = "edited"
				if first["timestamp"] == float64(1) {
					return map[string]any{"messages": messages}, nil
				}
				return nil, nil
			})
			host := NewHost(t.TempDir())
			t.Cleanup(func() { host.Shutdown("test complete") })
			loaded, err := host.LoadInProcess(t.Context(), ExtConfig{Name: "context-identity", Enabled: true}, ext.RunWithConn)
			if err != nil {
				t.Fatal(err)
			}
			return *loaded
		},
		"node": func(t *testing.T) extension.Extension {
			if _, err := exec.LookPath("node"); err != nil {
				t.Fatalf("node is required: %v", err)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "index.mjs"), []byte(nodeContextIdentityExtension), 0o644); err != nil {
				t.Fatal(err)
			}
			host := NewHost(t.TempDir())
			t.Cleanup(func() { host.Shutdown("test complete") })
			loaded, err := host.Load(testbudget.Context(t), ExtConfig{Name: "context-identity", Source: filepath.Join(dir, "index.mjs"), Enabled: true})
			if err != nil {
				t.Fatal(err)
			}
			return *loaded
		},
	}
	for name, load := range loaders {
		t.Run(name, func(t *testing.T) {
			runner := inproc.NewRunner([]extension.Extension{load(t)}, t.TempDir())
			defer runner.Invalidate("test complete")
			for _, tc := range []struct {
				name         string
				content      string
				timestamp    int
				wantReplaced bool
			}{
				{name: "in place", content: "original", timestamp: 0},
				{name: "same list", content: "original", timestamp: 1},
				{name: "replacement", content: "replace", timestamp: 0, wantReplaced: true},
			} {
				messages := []extension.AgentMessage{
					wireMessage(map[string]any{"role": "user", "content": tc.content, "timestamp": tc.timestamp}),
					wireMessage(map[string]any{"role": "user", "content": "two", "timestamp": 0}),
				}
				got, replaced, err := runner.EmitContextTracked(t.Context(), messages)
				if err != nil {
					t.Fatalf("%s: %v", tc.name, err)
				}
				if replaced != tc.wantReplaced {
					t.Fatalf("%s: replaced = %t, want %t", tc.name, replaced, tc.wantReplaced)
				}
				if len(got) != 2 || wireContent(got[0]) != "edited" || wireContent(got[1]) != "two" {
					t.Fatalf("%s: context = %#v", tc.name, got)
				}
				if wireContent(messages[0]) != tc.content {
					t.Fatalf("%s: context transform mutated its input", tc.name)
				}
			}
		})
	}
}

const nodeContextResultShapeExtension = `export default function (pi) {
  pi.on("context", (event) => {
    const [first, second] = event.messages;
    if (first.content === "typed") return { messages: [second] };
    if (first.content === "same") return { messages: [first, second] };
    if (first.content === "malformed") return { messages: "not-a-list" };
    if (first.content === "inplace" || first.content === "null") {
      first.content = "edited";
      if (second.content === "two-null") return { messages: null };
    }
  });
}
`

const pythonContextResultShapeExtension = `import sys
sys.path.insert(0, %q)
import pig_sdk


def handle(ctx, data):
    first, second = data["messages"][0], data["messages"][1]
    content = first["content"]
    if content == "typed":
        return {"messages": [second]}
    if content == "same":
        return {"messages": [first, second]}
    if content == "malformed":
        return {"messages": "not-a-list"}
    if content in ("inplace", "null"):
        first["content"] = "edited"
        if second["content"] == "two-null":
            return {"messages": None}
    return None


ext = pig_sdk.Extension("context-result-shape")
ext.on_event("context", handle)

if __name__ == "__main__":
    ext.run()
`

const rustContextResultShapeExtension = `use pig_sdk::Extension;
use serde_json::{json, Value};

fn main() {
    let mut ext = Extension::new("context-result-shape");
    ext.on_event("context", |_ctx, data| {
        let first = data["messages"][0].clone();
        let second = data["messages"][1].clone();
        match first["content"].as_str().unwrap_or_default() {
            "typed" => Some(json!({"messages": [second]})),
            "same" => pig_sdk::context_unchanged(),
            "malformed" => Some(json!({"messages": "not-a-list"})),
            "inplace" | "null" => {
                data["messages"][0]["content"] = json!("edited");
                if second["content"] == "two-null" { Some(json!({"messages": Value::Null, "_pigContextUnchanged": true})) } else { pig_sdk::context_unchanged() }
            }
            _ => None,
        }
    });
    ext.run().unwrap();
}
`

func TestContextEditReachesTheNextExtensionsHandler(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatalf("node is required: %v", err)
	}
	host := NewHost(t.TempDir())
	t.Cleanup(func() { host.Shutdown("test complete") })
	var exts []extension.Extension
	for i, body := range []string{
		`pi.on("context", () => {});`,
		`pi.on("context", (event) => { event.messages[0].content = "edited"; });`,
		`pi.on("context", () => {});`,
		`pi.on("context", (event) => ({ messages: [{ ...event.messages[0], content: event.messages[0].content + "+replaced" }, event.messages[1]] }));`,
		`pi.on("context", () => {});`,
		`pi.on("context", (event) => ({ messages: [{ ...event.messages[0], content: event.messages[0].content + "+seen" }, event.messages[1]] }));`,
	} {
		source := filepath.Join(t.TempDir(), "index.mjs")
		if err := os.WriteFile(source, []byte("export default function (pi) { "+body+" }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		loaded, err := host.Load(testbudget.Context(t), ExtConfig{Name: fmt.Sprintf("chain-%d", i), Source: source, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		exts = append(exts, *loaded)
	}
	runner := inproc.NewRunner(exts, t.TempDir())
	defer runner.Invalidate("test complete")
	messages := []extension.AgentMessage{
		wireMessage(map[string]any{"role": "user", "content": "original", "timestamp": 0}),
		wireMessage(map[string]any{"role": "user", "content": "two", "timestamp": 0}),
	}
	got, replaced, err := runner.EmitContextTracked(t.Context(), messages)
	if err != nil {
		t.Fatal(err)
	}
	if !replaced || len(got) != 2 || wireContent(got[0]) != "edited+replaced+seen" || wireContent(got[1]) != "two" {
		t.Fatalf("replaced = %t, context = %q, %q", replaced, wireContent(got[0]), wireContent(got[1]))
	}
	if wireContent(messages[0]) != "original" {
		t.Fatal("the dispatch changed the caller's messages")
	}
}
