package shellconfig

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/internal/nodespawn"
)

// findTimeout is the time `which` or `where` gets, upstream's spawnSync timeout.
const findTimeout = 5 * time.Second

// FindExecutableOnPath asks `which` for the first match of executable, whose output is trusted so Termux and special
// file systems work. It returns "" when the command fails, times out, or finds nothing.
//
// Ports packages/coding-agent/src/utils/shell.ts (findExecutableOnPath).
func FindExecutableOnPath(executable string) string {
	name := "which"
	ctx, cancel := context.WithTimeout(context.Background(), findTimeout)
	defer cancel()
	//nolint:gosec // G204 (class a): program is the literal which; the one argument is a fixed executable name such as bash that PiG looks up.
	command := exec.CommandContext(ctx, name, executable)
	// Upstream's spawnSync pipes stdout and stderr, keeps stdin closed, and hides the Windows console window.
	nodespawn.HideWindow(command, nodespawn.Ignore, nodespawn.Pipe, nodespawn.Pipe)
	nodespawn.SetProgram(command)
	output, err := command.Output()
	if err != nil || len(output) == 0 {
		return ""
	}
	return FirstMatch(string(output))
}

// FirstMatch is the first line of the lookup command's output.
func FirstMatch(output string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(strings.ReplaceAll(output, "\r\n", "\n")), "\n")
	return first
}
