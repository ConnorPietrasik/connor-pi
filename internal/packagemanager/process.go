package packagemanager

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/crossspawn"
)

// Ports packages/coding-agent/src/core/package-manager.ts (spawnCommand, runCommand).
// RunPackageProcess runs a package command in dir. With [CommandOutputInherit] (and for the zero value) the child's output goes to the terminal without being retained; when the host owns stdout, both streams go to stderr and stdin is ignored. With [CommandOutputCapture] it goes nowhere and git and ssh cannot prompt (runPackageProcessCaptured). The caller waits for completion before reporting an error or persisting settings.
func RunPackageProcess(output CommandOutput, dir, name string, args ...string) error {
	if output == CommandOutputCapture {
		return runPackageProcessCaptured(dir, name, args...)
	}
	cmd := packageCommand(context.Background(), dir, name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if codingagent.IsStdoutTakenOver() {
		cmd.Stdin, cmd.Stdout = nil, os.Stderr
	}
	if err := cmd.Run(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			code := fmt.Sprint(exit.ExitCode())
			if exit.ExitCode() < 0 {
				code = "null"
			}
			return fmt.Errorf("%s %s failed with code %s", name, strings.Join(args, " "), code)
		}
		return err
	}
	return nil
}

// RunPackageCapture bounds metadata queries by Pi's network timeout and keeps their output off the command's inherited streams.
func RunPackageCapture(dir, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), UpdateCheckNetworkTimeout)
	defer cancel()
	cmd := packageCommand(ctx, dir, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("%s %s timed out after %dms", name, strings.Join(args, " "), UpdateCheckNetworkTimeout.Milliseconds())
		}
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			output := stderr.String()
			if output == "" {
				output = stdout.String()
			}
			return "", fmt.Errorf("%s %s failed with code %d: %s", name, strings.Join(args, " "), exit.ExitCode(), output)
		}
		return "", err
	}
	return strings.TrimSpace(stdout.String()), nil
}

// packageCommand starts name as upstream's spawnProcess does.
func packageCommand(ctx context.Context, dir, name string, args ...string) *exec.Cmd {
	return crossspawn.Command(ctx, dir, name, args...)
}

