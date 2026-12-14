// Package crossspawn starts a program the way upstream's spawnProcess does
// (coding-agent utils/child-process.ts).
package crossspawn

import (
	"context"
	"os/exec"

	"github.com/Pi-in-Go/PiG/internal/linkerexec"
	"github.com/Pi-in-Go/PiG/internal/nodespawn"
)

// Command returns the command that runs name with args in dir. An empty dir
// inherits the current directory. The child starts in the directory libuv gives
// Node's spawn for dir (nodespawn.SetDirectory).
func Command(ctx context.Context, dir, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	nodespawn.SetDirectory(cmd)
	// Android forbids execve of a file in the app data directory, so a start
	// there goes through the system linker. It does nothing elsewhere.
	linkerexec.Prepare(cmd)
	return cmd
}
