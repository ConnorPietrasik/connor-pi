package cli

import (
	"strings"
)

// toolExecutionLines keeps the tool_execution_* lines of a JSONL stream.
func toolExecutionLines(text string) string {
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(line, `{"type":"tool_execution_`) {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
