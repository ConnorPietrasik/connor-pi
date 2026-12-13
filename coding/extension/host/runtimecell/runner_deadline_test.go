package runtimecell_test

import "os/exec"

// runnerDeadline is a Cmd.Cancel that records what the runner was doing, then
// kills it. killed reports whether the kill succeeded: a runner that exited on
// its own as the deadline passed keeps its own exit error.
type runnerDeadline struct {
	beforeKill string
	killed     bool
}

func (d *runnerDeadline) cancel(cmd *exec.Cmd) func() error {
	return func() error {
		d.beforeKill = describeProcess(cmd.Process.Pid)
		err := cmd.Process.Kill()
		d.killed = err == nil
		return err
	}
}
