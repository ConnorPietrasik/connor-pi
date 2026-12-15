package subprocess

import (
	"context"
	"errors"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigsdklock"
)

func TestGoStageCellDoesNotHoldSDKLeaseThroughStartup(t *testing.T) {
	configRoot := t.TempDir()
	release, err := pigsdklock.AcquireStage(context.Background(), configRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()

	host := NewHostWithConfigRoot(t.TempDir(), configRoot)
	_, err = host.stageCell(context.Background(), CellSpec{Language: "go", Strategy: "invalid"}, nil)
	if err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stage cell error = %v, want immediate strategy error", err)
	}
}
