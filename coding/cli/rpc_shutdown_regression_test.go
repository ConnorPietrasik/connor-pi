package cli

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
)

// A resources_discover path failure occurs before the RPC event forwarder starts. Disposal cannot wait for an event acknowledgment that no consumer can produce.
func TestRPCStartupResourceErrorDoesNotWaitForEventForwarder(t *testing.T) {
	p, _ := startRPCShutdownFixture(t, "RPC_SHUTDOWN_BAD_RESOURCE=1")
	drainRPCOutput(p)
	err := p.cmd.Wait()
	p.exited = true
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 1 {
		t.Fatalf("startup exit = %v, stderr=%s", err, p.stderr.String())
	}
}

func TestRPCPendingDialogIsPublishedBeforeShutdownCanObserveIt(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	u := newRPCUIContext(func(any) { close(entered); <-release })
	defer u.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = u.Select(ctx, "dialog", []string{"yes"}, extension.ExtensionUIDialogOptions{})
	}()
	<-entered
	pending := u.PendingRequest()
	select {
	case <-pending:
		t.Error("shutdown observed a dialog before its request reached stdout")
	default:
	}
	close(release)
	<-pending
	cancel()
	<-done
}
