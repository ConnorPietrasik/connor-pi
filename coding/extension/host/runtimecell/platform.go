package runtimecell

import "strings"

// packedRunnerName is the file name of a packed cell runner: a Python source runner, or a compiled one.
func packedRunnerName(language string) string {
	if strings.EqualFold(language, "python") {
		return "runner.py"
	}
	return "runner"
}
