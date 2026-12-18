package cli

import (
	"context"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
)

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
