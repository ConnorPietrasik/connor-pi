//go:build linux

package cli

import (
	"errors"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// awaitRPCShutdownStarted waits for the notification the fixture's
// session_shutdown handler sends before it waits.
func awaitRPCShutdownStarted(p *rpcProcess) {
	p.t.Helper()
	p.await("session_shutdown notification", func(r rpcRecord) bool {
		return r["type"] == "extension_ui_request" && r["method"] == "notify" && r["message"] == "session_shutdown started"
	})
}

// waitForRPCTermination waits for the process and returns its wait status.
func waitForRPCTermination(t *testing.T, p *rpcProcess) syscall.WaitStatus {
	t.Helper()
	waited := make(chan error, 1)
	go func() { waited <- p.cmd.Wait() }()
	select {
	case err := <-waited:
		p.exited = true
		if err == nil {
			return p.cmd.ProcessState.Sys().(syscall.WaitStatus)
		}
		exit, ok := errors.AsType[*exec.ExitError](err)
		if !ok {
			t.Fatal(err)
		}
		return exit.Sys().(syscall.WaitStatus)
	case <-time.After(p.budget):
		_ = p.cmd.Process.Kill()
		<-waited
		p.exited = true
		t.Fatalf("RPC process did not end within %s\n%s", p.budget, p.stderr.String())
		return 0
	}
}
