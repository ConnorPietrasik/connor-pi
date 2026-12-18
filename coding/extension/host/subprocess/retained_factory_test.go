package subprocess

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Pi 0.87.1 reload() clears the extension factory cache and invokes every factory again inside one Node process (resource-loader.ts, extensions/loader.ts). jiti (moduleCache: false) re-evaluates a .ts module; a .mjs module stays in Node's ESM cache, so its module-level state survives. PiG re-invokes the factory in the retained runtime process and applies the same loader rules.
const retainedStateSource = `import {appendFileSync} from "node:fs";
let moduleFactoryCalls%[1]s = 0;
appendFileSync(%[2]q, "module\n");
export default function (pi%[3]s) {
  moduleFactoryCalls++;
  appendFileSync(%[2]q, "factory\n");
  pi.registerTool({
    name: "probe",
    label: "probe",
    description: "module state probe",
    parameters: {type: "object", properties: {}},
    async execute() { return {content: [{type: "text", text: JSON.stringify({calls: moduleFactoryCalls, pid: process.pid})}]}; },
  });
}
`

type retainedProbe struct {
	Calls int `json:"calls"`
	Pid   int `json:"pid"`
}

func retainedProbeOf(t *testing.T, h *Host, name string) retainedProbe {
	t.Helper()
	for _, ext := range h.Extensions() {
		if ext.Name != name {
			continue
		}
		result, err := ext.Tools["probe"].Definition.Execute(t.Context(), "probe-call", json.RawMessage(`{}`), nil)
		if err != nil {
			t.Fatalf("probe %s: %v", name, err)
		}
		var probe retainedProbe
		if err := json.Unmarshal([]byte(result.Text()), &probe); err != nil {
			t.Fatal(err)
		}
		return probe
	}
	t.Fatalf("extension %s is not loaded", name)
	return retainedProbe{}
}

// startupGate stops an extension's next start at one startup checkpoint, so a test holds the start in a known phase without a sleep. A closed release lets the start through; the label is the host's startup-trace label.
type startupGate struct {
	mu      sync.Mutex
	label   string
	reached chan struct{}
	release chan struct{}
}

func newStartupGate(h *Host) *startupGate {
	gate := &startupGate{reached: make(chan struct{}), release: make(chan struct{})}
	h.SetStartupTrace(func(got string) {
		gate.mu.Lock()
		hit := got == gate.label
		if hit {
			gate.label = ""
		}
		gate.mu.Unlock()
		if hit {
			close(gate.reached)
			<-gate.release
		}
	})
	return gate
}

// arm stops the next start that reaches label.
func (g *startupGate) arm(label string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.label = label
}

// isolatedCrashFixture loads a strictly isolated Node extension, retains its process through one reload, and returns the host, its config and the generation that holds the process. Calling its probe tool with {crash: true} ends the process with status 23.
func isolatedCrashFixture(t *testing.T) (*Host, ExtConfig, *managedExt, *startupGate) {
	t.Helper()
	nodeCellRequireNode(t)
	root := t.TempDir()
	entry := filepath.Join(root, "isolated-crash.mjs")
	source := `export default function (pi) {
  pi.registerTool({name: "probe", label: "probe", description: "crash probe", parameters: {type: "object", properties: {}},
    async execute(_id, args) { if (args.crash) process.exit(23); return {content: [{type: "text", text: JSON.stringify({calls: 1, pid: process.pid})}]}; }});
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	config := ExtConfig{Name: "isolated-crash", Source: entry, Enabled: true, Isolation: "isolated", RuntimeKind: "subprocess", RuntimeLanguage: "node", EntrypointKind: "factory", SDKName: "pi-node"}
	h := NewHost(t.TempDir())
	t.Cleanup(func() { h.Shutdown("test done") })
	recordCrashNotices(t, h)
	gate := newStartupGate(h)
	h.SetConfigLoader(func() ([]ExtConfig, error) { return []ExtConfig{config}, nil })
	if _, errs := h.LoadAll(t.Context(), []ExtConfig{config}); len(errs) > 0 {
		t.Fatal(errs)
	}
	first := retainedProbeOf(t, h, config.Name).Pid
	if _, err := h.Reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	crashing := h.exts[config.Name]
	h.mu.Unlock()
	if pidOf(crashing) != first {
		t.Fatalf("reload replaced the isolated process %d with %d", first, pidOf(crashing))
	}
	return h, config, crashing, gate
}

// crashIsolatedProbe ends the extension's process through its probe tool.
func crashIsolatedProbe(t *testing.T, me *managedExt) {
	t.Helper()
	if _, err := me.ext.Tools["probe"].Definition.Execute(t.Context(), "crash", json.RawMessage(`{"crash":true}`), nil); err == nil {
		t.Fatal("interrupted callback succeeded")
	}
}

// retainedShareOf returns the process share the named extension runs in.
func retainedShareOf(h *Host, name string) *processShare {
	h.mu.Lock()
	defer h.mu.Unlock()
	me := h.exts[name]
	if me.packedProcess != nil {
		return me.packedProcess.share
	}
	return me.share
}
