package tui

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"reflect"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/coding/pigversion"
)

var selectListHandleInputActions = []string{"tui.select.up", "tui.select.down", "tui.select.pageUp", "tui.select.pageDown", "tui.select.confirm", "tui.select.cancel"}

// compareSelectListProbesWithPi runs each probe through Pi's SelectList and Pig's and requires the callbacks, selected item and rendered rows to agree after every key.
func compareSelectListProbesWithPi(t *testing.T, probes []selectListProbe) {
	t.Helper()
	input, err := json.Marshal(probes)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", "testdata/select_list.mjs", pigversion.PigVersion)
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("Pi oracle: %v\n%s", err, &stderr)
	}
	var expected []selectListResult
	if err := json.Unmarshal(output, &expected); err != nil {
		t.Fatal(err)
	}
	previous, previousKitty := GetKeybindings(), IsKittyProtocolActive()
	SetKittyProtocolActive(false)
	t.Cleanup(func() { SetKeybindings(previous); SetKittyProtocolActive(previousKitty) })
	tag := func(name string) func(string) string {
		return func(text string) string { return "<" + name + ">" + text + "</" + name + ">" }
	}
	theme := SelectListTheme{SelectedPrefix: tag("sp"), SelectedText: tag("st"), Description: tag("d"), ScrollInfo: tag("si"), NoMatch: tag("nm")}
	failures := 0
	for i, probe := range probes {
		SetKeybindings(NewKeybindingsManager(TUIKeybindingDefinitionsFor(HostKeybindingPlatform()), probe.Bindings))
		var items []SelectItem
		for _, it := range probe.Items {
			items = append(items, SelectItem(it))
		}
		list := NewSelectList(items, probe.MaxVisible, theme, SelectListLayoutOptions{})
		var events []string
		list.OnSelect = func(item SelectItem) { events = append(events, "select:"+item.Value) }
		list.OnCancel = func() { events = append(events, "cancel") }
		list.OnSelectionChange = func(item SelectItem) { events = append(events, "change:"+item.Value) }
		selected := func() *string {
			if item, ok := list.SelectedItem(); ok {
				return &item.Value
			}
			return nil
		}
		got := selectListResult{Steps: [][]string{{}}, Frames: [][]string{list.Render(probe.Width)}, Selected: []*string{selected()}}
		for _, key := range probe.Keys {
			list.HandleInput(key)
			got.Steps = append(got.Steps, append([]string{}, events...))
			got.Frames = append(got.Frames, list.Render(probe.Width))
			got.Selected = append(got.Selected, selected())
		}
		if !reflect.DeepEqual(got.Steps, expected[i].Steps) || !reflect.DeepEqual(got.Frames, expected[i].Frames) || !reflect.DeepEqual(got.Selected, expected[i].Selected) {
			failures++
			if failures <= 6 {
				t.Errorf("probe %d keys=%q bindings=%v items=%d:\nsteps = %q\nPi    = %q\n%s", i, probe.Keys, probe.Bindings, len(probe.Items), got.Steps, expected[i].Steps, selectListFrameDifference(got.Frames, expected[i].Frames))
			}
		}
	}
	if failures > 6 {
		t.Errorf("%d of %d probes differ from Pi", failures, len(probes))
	}
	t.Logf("%d probes", len(probes))
}
