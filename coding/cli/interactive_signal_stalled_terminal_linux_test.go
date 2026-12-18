//go:build linux

package cli

import (
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// threadBlockedInWrite reports whether a thread of the process is inside write(2) on descriptor 1 (/proc/<pid>/task/<tid>/syscall: the syscall number and
// its first argument): the owner loop writing to a terminal that takes no output.
func threadBlockedInWrite(pid int) bool {
	tasks, err := os.ReadDir("/proc/" + strconv.Itoa(pid) + "/task")
	if err != nil {
		return false
	}
	for _, task := range tasks {
		raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/task/" + task.Name() + "/syscall")
		if err != nil {
			continue
		}
		fields := strings.Fields(string(raw))
		if len(fields) > 1 && fields[0] == strconv.Itoa(unix.SYS_WRITE) && fields[1] == "0x1" {
			return true
		}
	}
	return false
}
