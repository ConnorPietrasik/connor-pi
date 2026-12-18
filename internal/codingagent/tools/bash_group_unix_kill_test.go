//go:build linux

package tools

import (
	"errors"
	"slices"
	"syscall"
	"testing"
)

type killCall struct {
	pid int
	sig syscall.Signal
}

// Ports packages/coding-agent/test/shell-kill-process-tree.test.ts with the same pids, signals and call order.
func TestKillProcessTree(t *testing.T) {
	killGroup := killCall{-1234, syscall.SIGKILL}
	killShell := killCall{1234, syscall.SIGKILL}
	for _, tc := range []struct {
		name string
		fail func(killCall) bool
		want []killCall
	}{
		{"kills the process group", func(killCall) bool { return false }, []killCall{killGroup}},
		{"falls back to killing the shell when the group kill fails", func(c killCall) bool { return c == killGroup }, []killCall{killGroup, killShell}},
		{"tolerates failure of both the group kill and the fallback", func(killCall) bool { return true }, []killCall{killGroup, killShell}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []killCall
			kill := func(pid int, sig syscall.Signal) error {
				c := killCall{pid, sig}
				calls = append(calls, c)
				if tc.fail(c) {
					return errors.New("signal failed")
				}
				return nil
			}
			_ = killProcessTree(kill, 1234)
			if !slices.Equal(calls, tc.want) {
				t.Fatalf("calls %v, want %v", calls, tc.want)
			}
		})
	}
}
