package codingagent

import (
	"fmt"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/tui"
)

// TestEditorSlotSelectorPageKeyMovesSelection: model-selector.ts is shown in the editor slot, not as an overlay. A focused
// selection that captures the selection page keys keeps them, so PageDown moves the selection a page.
func TestEditorSlotSelectorPageKeyMovesSelection(t *testing.T) {
	{
		t.Run("regular", func(t *testing.T) {
			m := newSwitchTuiProbe(t)
			items := make([]tui.ModelSelectorItem, 14)
			for i := range items {
				items[i] = tui.ModelSelectorItem{Provider: "fixture", ID: fmt.Sprintf("model-%02d", i)}
			}
			selector := tui.NewStaticModelSelectorComponent("Select model", nil, items, "fixture/model-00")
			selector.SetFilter("model")

			result := make(chan string, 1)
			go func() {
				done := m.showModelSelector(selector)
				spec, _ := m.runModelSelectorInput(m.runCtx, selector)
				done()
				result <- spec
			}()
			input := waitForModalRoute(t, m)
			input <- []byte("\x1b[6~")
			input <- []byte("\r")
			select {
			case got := <-result:
				if got != "fixture/model-10" {
					t.Fatalf("selected %q after PageDown, want fixture/model-10", got)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("model selector did not return")
			}
		})
	}
}

func waitForModalRoute(t *testing.T, m *InteractiveMode) chan []byte {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if input, _ := m.modalRoute(); input != nil {
			return input
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("modal input route was not armed")
	return nil
}
