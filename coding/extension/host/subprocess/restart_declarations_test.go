package subprocess

import (
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// waitDeclarationGeneration waits until the recovered member holds the Extension the runner held and its command reports want.
func waitDeclarationGeneration(t *testing.T, h *Host, name string, held *extension.Extension, want string) {
	t.Helper()
	deadline := time.Now().Add(testbudget.Wait(t))
	for sleep := 10 * time.Millisecond; ; sleep = min(sleep*2, 200*time.Millisecond) {
		h.mu.Lock()
		me := h.exts[name]
		h.mu.Unlock()
		if me != nil && me.ext == held {
			if command, ok := held.Command("probe"); ok && command.Description == want {
				return
			}
		}
		if time.Now().After(deadline) {
			command, _ := held.Command("probe")
			var notices []string
			if log, found := crashNoticeLogs.Load(h); found {
				log := log.(*crashNotices)
				log.mu.Lock()
				notices = append(notices, log.notices...)
				log.mu.Unlock()
			}
			t.Fatalf("%s: restarted command description = %q, want %q (same Extension: %t; crash notices: %q)", name, command.Description, want, me != nil && me.ext == held, notices)
		}
		time.Sleep(sleep)
	}
}
