//go:build linux

package tools

import (
	"os"
	"os/exec"
	"syscall"
)

// setProcessGroup starts the command as the leader of a new session, as Pi's bash tool spawns the shell with `detached: true`, which libuv starts with
// setsid(2). A session leader also leads a process group of its own, so a group-kill reaps grandchildren, and the session has no controlling terminal:
// an interactive shell the command starts (`zsh -i`) cannot open /dev/tty and make its own process group the terminal's foreground group, which would
// leave PiG in the background of its own terminal.
// Ports packages/coding-agent/src/utils/shell.ts
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// attachProcessGroup and releaseProcessGroup are no-ops: the process group is
// set before the start and needs no handle.
func attachProcessGroup(*os.Process)  {}
func releaseProcessGroup(*os.Process) {}

// killProcessGroup ends the whole process group (negative pid).
// Ports packages/coding-agent/src/utils/shell.ts:killProcessTree (Unix branch).
func killProcessGroup(p *os.Process) error {
	return killProcessTree(syscall.Kill, p.Pid)
}

// killTrackedProcessGroups ends every tracked process group on the exit path.
// Ports packages/coding-agent/src/utils/shell.ts:killTrackedDetachedChildren (POSIX branch).
func killTrackedProcessGroups(processes []*os.Process) {
	for _, p := range processes {
		_ = killProcessGroup(p)
	}
}

// killProcessTree SIGKILLs the process group and falls back to the shell alone when the group kill fails. Linux holds
// the group lock across group signalling, which child exit notification needs, so one group SIGKILL is enough.
func killProcessTree(kill func(pid int, sig syscall.Signal) error, pid int) error {
	err := kill(-pid, syscall.SIGKILL)
	if err == nil {
		return nil
	}
	return kill(pid, syscall.SIGKILL)
}

// processGroupMayHoldOutput reports true: a detached descendant can leave the
// process group (setsid) and still hold the pipe, so upstream's grace applies.
// Whether a descendant does is what the pipe itself tells childwait.Wait
// (poll(2): no write end left, or bytes still unread); the process group does not.
func processGroupMayHoldOutput(*os.Process) bool { return true }

// shellExitCode mirrors upstream createLocalShellOperations: a shell killed by
// a signal has no exit code, so it reports 128 + the signal number rather
// than a value callers could mistake for success.
func shellExitCode(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return state.ExitCode()
}
