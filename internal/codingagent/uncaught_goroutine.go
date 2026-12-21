package codingagent

// uncaught_goroutine.go gives a goroutine that no caller awaits the fate Pi gives an unawaited promise that rejects: the
// process's uncaughtException handler runs, which restores the terminal, prints the error, records the crash and exits 1.
// Go has no such handler. A panic in a goroutine that does not recover ends the process with the Go runtime's stderr dump
// and no crash record.
//
// pig additive (D102).

import (
	"fmt"
	"os"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/Pi-in-Go/PiG/tui"
)

var uncaughtGoroutineHandler atomic.Pointer[func(value any, stack []byte)]

// uncaughtErrorReporter receives a failure nobody handled. The default prints it to standard error and exits with
// status 1, as Node does for an uncaught exception, from its own goroutine so the reporting call is not interrupted.
var uncaughtErrorReporter atomic.Pointer[func(error)]

func init() {
	report := func(err error) {
		go func() {
			fmt.Fprintf(os.Stderr, "%s\n", err)
			tui.RestoreTerminalOnExit()
			os.Exit(1)
		}()
	}
	uncaughtErrorReporter.Store(&report)
}

// setUncaughtErrorReporter replaces the receiver of failures nobody handled and returns the previous receiver. It is
// safe to call concurrently.
func setUncaughtErrorReporter(report func(error)) (previous func(error)) {
	return *uncaughtErrorReporter.Swap(&report)
}

// SetUncaughtGoroutineHandler installs the handler that RecoverUncaught calls and returns a function that removes it.
func SetUncaughtGoroutineHandler(handler func(value any, stack []byte)) (restore func()) {
	uncaughtGoroutineHandler.Store(&handler)
	previous := setUncaughtErrorReporter(func(err error) {
		go handler(err, nil)
	})
	return func() {
		uncaughtGoroutineHandler.CompareAndSwap(&handler, nil)
		setUncaughtErrorReporter(previous)
	}
}

// RecoverUncaught is deferred first in a goroutine that nothing awaits. Without a handler it panics again, so the Go
// runtime reports the original panic as it does for an unguarded goroutine.
func RecoverUncaught() {
	value := recover()
	if value == nil {
		return
	}
	handler := uncaughtGoroutineHandler.Load()
	if handler == nil {
		panic(value)
	}
	(*handler)(value, debug.Stack())
}

// backgroundGroup joins goroutines the interactive session starts. A panic in one reaches the uncaught handler.
type backgroundGroup struct{ sync.WaitGroup }

// Go runs task in a new goroutine that the group's Wait joins.
func (g *backgroundGroup) Go(task func()) {
	g.WaitGroup.Go(func() {
		defer RecoverUncaught()
		task()
	})
}
