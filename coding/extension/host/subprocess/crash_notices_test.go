package subprocess

import (
	"fmt"
	"os"
	"regexp"
	"sync"
	"testing"
	"time"
)

var crashNoticeLogs sync.Map // *Host -> *crashNotices

type crashNotices struct {
	mu      sync.Mutex
	notices []string
}

var stderrLogInNotice = regexp.MustCompile(`\(stderr: (.+)\)$`)

// recordCrashNotices keeps the host's crash notices, the only surface that
// reports a failed automatic recovery, for waitRecovered's failure report.
// Reported notices retain their stderr logs; the test removes them.
func recordCrashNotices(t *testing.T, h *Host) {
	t.Helper()
	log := &crashNotices{}
	crashNoticeLogs.Store(h, log)
	h.SetCrashHandler(func(name string, delay time.Duration, disabled bool, reason string) {
		log.mu.Lock()
		defer log.mu.Unlock()
		log.notices = append(log.notices, fmt.Sprintf("%s delay=%v disabled=%t: %s", name, delay, disabled, reason))
	})
	t.Cleanup(func() {
		crashNoticeLogs.Delete(h)
		log.mu.Lock()
		defer log.mu.Unlock()
		for _, notice := range log.notices {
			if match := stderrLogInNotice.FindStringSubmatch(notice); match != nil {
				_ = os.Remove(match[1])
			}
		}
	})
}
