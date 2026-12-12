package tui

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"os/exec"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/coding/pigversion"
)

type dialogProbe struct {
	Kind      string              `json:"kind"`
	Title     string              `json:"title,omitempty"`
	Timeout   int                 `json:"timeout,omitempty"`
	Theme     string              `json:"theme"`
	TrueColor bool                `json:"trueColor"`
	Width     int                 `json:"width"`
	Bindings  map[string][]string `json:"bindings"`
	Options   []string            `json:"options"`
	Keys      []string            `json:"keys"`
	//portlint:allow emptydrop the oracle input treats an absent provider list and an empty one alike
	Providers     []map[string]any `json:"providers,omitempty"`
	InitialSearch string           `json:"initialSearch,omitempty"`
	// Description and InitialValue are ExtensionInputOptions (extension-input.ts:12-17); Unfocused leaves the component without focus.
	Description  string `json:"description,omitempty"`
	InitialValue string `json:"initialValue,omitempty"`
	Unfocused    bool   `json:"unfocused,omitempty"`
}

type dialogProbeState struct {
	Done      bool   `json:"done"`
	Cancelled bool   `json:"cancelled"`
	Value     string `json:"value"`
	Toggles   int    `json:"toggles"`
}

type dialogProbeResult struct {
	States []dialogProbeState `json:"states"`
	Frames [][]string         `json:"frames"`
}

// randomDialogProbes draws select options (empty, blank, wide, combining, long) and input descriptions and initial values, widths from 10 to 100,
// bindings over the select, input and expand actions, and key scripts of list keys, page keys, text, cursor and word editing, and paste.
func randomDialogProbes() []dialogProbe {
	rng := rand.New(rand.NewSource(20261029))
	words := []string{"first", "second", "Yes", "No", "日本語", "e\u0301", "😀", "a very long option label that wraps or truncates at narrow widths 0123456789", "", " ", "tab\there", "x"}
	keys := []string{"j", "k", "\x1b[A", "\x1b[B", "\r", "\n", "\x1b", "\x03", "\x0f", "\x05", "\x13", "\x7f", "\x1b[3~", "\x1b[D", "\x1b[C", "\x01", "\x17", "\x15", "\x0b", "a", "é", "日", " ", "hello", "\x1b[200~pasted text\x1b[201~", "\x1b[1;5D", "\x1b[H", "\x1b[F", "\t", "\x1b[5~", "\x1b[6~"}
	bindingSets := []map[string][]string{nil, {"app.tools.expand": {"ctrl+e"}}, {KBSelectConfirm: {"ctrl+s", "alt+s"}, KBSelectCancel: {"ctrl+q"}}, {KBInputSubmit: {"ctrl+s"}}, {KBSelectDown: {"ctrl+x"}, KBSelectCancel: {"ctrl+x"}}, {KBSelectConfirm: {}}, {"app.tools.expand": {}}}
	var probes []dialogProbe
	for range 400 {
		probe := dialogProbe{Kind: []string{"select", "input"}[rng.Intn(2)], Theme: []string{"dark", "light"}[rng.Intn(2)], TrueColor: rng.Intn(2) == 0, Width: 10 + rng.Intn(91), Bindings: bindingSets[rng.Intn(len(bindingSets))]}
		probe.Options = []string{}
		for range rng.Intn(8) {
			probe.Options = append(probe.Options, words[rng.Intn(len(words))])
		}
		if probe.Kind == "input" {
			if rng.Intn(2) == 0 {
				probe.Description = words[rng.Intn(len(words))] + "\n" + words[rng.Intn(len(words))]
			}
			if rng.Intn(2) == 0 {
				probe.InitialValue = words[rng.Intn(len(words))]
			}
			probe.Unfocused = rng.Intn(5) == 0
		}
		probe.Keys = make([]string, 1+rng.Intn(14))
		for i := range probe.Keys {
			probe.Keys[i] = keys[rng.Intn(len(keys))]
		}
		probes = append(probes, probe)
	}
	return probes
}

// piDialogOracle runs probes through Pi's own dialog components.
func piDialogOracle(t *testing.T, probes []dialogProbe) []dialogProbeResult {
	t.Helper()
	input, err := json.Marshal(probes)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", "testdata/extension_dialogs.mjs", pigversion.PigVersion)
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("Pi oracle: %v\n%s", err, &stderr)
	}
	var expected []dialogProbeResult
	if err := json.Unmarshal(output, &expected); err != nil {
		t.Fatal(err)
	}
	if len(expected) != len(probes) {
		t.Fatalf("oracle returned %d results for %d inputs", len(expected), len(probes))
	}
	return expected
}

func BenchmarkExtensionDialogRemapping(b *testing.B) {
	previous := GetKeybindings()
	SetKeybindings(NewTUIKeybindingsManager(map[string][]string{KBSelectConfirm: {"ctrl+s"}}))
	b.Cleanup(func() { SetKeybindings(previous) })
	options := []string{"first", "second", "third"}
	b.ReportAllocs()
	for b.Loop() {
		selector := NewExtensionSelectorComponent("Pick a task", options, nil, nil)
		selector.HandleInput("j")
		selector.Render(100)
		selector.HandleInput("\x13")
		input := NewExtensionInputComponent("Task name", "", nil, nil)
		input.HandleInput("first")
		input.HandleInput("\r")
		input.HandleInput("-second")
		input.Render(100)
		input.HandleInput("\x13")
	}
}
