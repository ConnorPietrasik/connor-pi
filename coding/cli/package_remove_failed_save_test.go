package cli

// pi: packages/coding-agent/src/package-manager-cli.ts

import (
	"runtime"
	"strings"
)

// blockedInPrint reports whether some goroutine is inside runPackageCommand, blocked in a write of fmt.Print.
func blockedInPrint() bool {
	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]
	for stack := range strings.SplitSeq(string(buf), "\n\n") {
		if strings.Contains(stack, "runPackageCommand") && strings.Contains(stack, "fmt.Print(") && strings.Contains(stack, "internal/poll.(*FD).Write") {
			return true
		}
	}
	return false
}
