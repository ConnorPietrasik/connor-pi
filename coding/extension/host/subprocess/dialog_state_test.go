package subprocess

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/Pi-in-Go/PiG/coding/extension"
)

type dialogExpansionUI struct {
	extension.UIContext
	expanded atomic.Bool
}

func (u *dialogExpansionUI) GetToolsExpanded() bool { return u.expanded.Load() }
func (u *dialogExpansionUI) Select(_ context.Context, title string, _ []string, _ extension.ExtensionUIDialogOptions) (string, error) {
	u.expanded.Store(title == "expand")
	if title == "cancel" {
		return "", context.Canceled
	}
	if title == "error" {
		return "", fmt.Errorf("dialog failed")
	}
	return title, nil
}
