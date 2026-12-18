package subprocess

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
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

func waitRecovered(t *testing.T, h *Host, names []string, oldPID int) {
	t.Helper()
	recovered := func() (bool, []string) {
		h.mu.Lock()
		defer h.mu.Unlock()
		ok := true
		var state []string
		for _, name := range names {
			me := h.exts[name]
			switch {
			case me == nil:
				ok = false
				state = append(state, name+": not registered")
			case pidOf(me) == 0:
				ok = false
				state = append(state, name+": no process")
			case pidOf(me) == oldPID:
				ok = false
				state = append(state, fmt.Sprintf("%s: still pid %d", name, oldPID))
			case me.connection().closed.Load():
				ok = false
				state = append(state, fmt.Sprintf("%s: pid %d, connection closed", name, pidOf(me)))
			default:
				state = append(state, fmt.Sprintf("%s: pid %d", name, pidOf(me)))
			}
		}
		return ok, state
	}
	// Recovery restarts Node processes, so a wait that a loaded machine stretches past a fixed bound is still recovering; the test budget bounds a real hang below the package deadline.
	wait := testbudget.Wait(t)
	deadline := time.Now().Add(wait)
	for sleep := 10 * time.Millisecond; ; sleep = min(sleep*2, 200*time.Millisecond) {
		ok, state := recovered()
		if ok {
			return
		}
		if time.Now().After(deadline) {
			var notices []string
			if log, found := crashNoticeLogs.Load(h); found {
				log := log.(*crashNotices)
				log.mu.Lock()
				notices = append(notices, log.notices...)
				log.mu.Unlock()
			}
			t.Fatalf("Node members did not recover within %s:\n  %s\ncrash notices:\n  %s\nhost goroutines:\n%s",
				wait, strings.Join(state, "\n  "), strings.Join(notices, "\n  "), hostGoroutines())
		}
		time.Sleep(sleep)
	}
}

// hostGoroutines returns the stacks of goroutines inside this package's
// non-test code, which shows where a recovery that never finished is waiting.
func hostGoroutines() string {
	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]
	var out []string
	for stack := range strings.SplitSeq(string(buf), "\n\n") {
		if strings.Contains(stack, "coding/extension/host/subprocess.(") && !strings.Contains(stack, "subprocess.waitRecovered") {
			out = append(out, stack)
		}
	}
	return strings.Join(out, "\n\n")
}

// recoveryBus emits on the shared bus from name and returns every listener that heard it, in dispatch order, and the members grouped by the process that hosts them. Every Node realm shares one bus, so all members hear; the process groups show the recovery placement.
func recoveryBus(t *testing.T, h *Host, name string) string {
	t.Helper()
	h.mu.Lock()
	me := h.exts[name]
	h.mu.Unlock()
	if me == nil || me.ext == nil {
		t.Fatalf("%s is not registered", name)
	}
	result, err := me.ext.Tools[name].Definition.Execute(t.Context(), "probe", json.RawMessage(`{}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	return recoveryBusPlacement(t, result.Text())
}

// recoveryBusPlacement renders a ping result as the listeners in dispatch order and the members grouped by hosting process.
func recoveryBusPlacement(t *testing.T, text string) string {
	t.Helper()
	var heard []string
	if err := json.Unmarshal([]byte(text), &heard); err != nil {
		t.Fatal(err)
	}
	var names []string
	groups := map[string][]string{}
	var order []string
	for _, entry := range heard {
		member, pid, _ := strings.Cut(entry, "@")
		names = append(names, member)
		if groups[pid] == nil {
			order = append(order, pid)
		}
		groups[pid] = append(groups[pid], member)
	}
	var placement []string
	for _, pid := range order {
		placement = append(placement, strings.Join(groups[pid], "+"))
	}
	return strings.Join(names, ",") + " | " + strings.Join(placement, " ")
}

// pidOf returns the extension's current process id, or 0 when it has none, through the same lock the host restarts a process under.
func pidOf(me *managedExt) int {
	if proc, _ := me.processHandle(); proc != nil {
		return proc.Pid
	}
	return 0
}
