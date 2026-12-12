package cli

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// awaitBatchPromptOrder records the responses and run events up to the first agent_end, and p2's error.
func awaitBatchPromptOrder(p *rpcProcess) (order []string, rejected string) {
	p.await("the run's end", func(record rpcRecord) bool {
		switch record["type"] {
		case "response":
			order = append(order, record["id"].(string))
			if record["id"] == "p2" && record["success"] == false {
				rejected, _ = record["error"].(string)
			}
		case "agent_start", "agent_end":
			order = append(order, record["type"].(string))
		}
		return record["type"] == "agent_end"
	})
	return order, rejected
}

// The prompts of one batch whose compaction check finds a compaction due (a Session whose last response filled 126k of faux-1's 128k window, slow
// summary). The first prompt is busy from BeginRunStart on while its compaction runs (Pi 1.5.2's _startRun, agent-session.ts:1944-1948), so
// PiG rejects the second at once and its error answers first (D629).
func TestRPCPromptsWithDueCompactionsAnswerInRequestOrder(t *testing.T) {
	session := strings.ReplaceAll(largeRPCSession(), `"totalTokens":2,`, `"totalTokens":126000,`)
	for run := range 3 {
		dir := t.TempDir()
		current := filepath.Join(dir, "current.jsonl")
		if err := os.WriteFile(current, []byte(session), 0o600); err != nil {
			t.Fatal(err)
		}
		p := startRPCProcess(t, []string{"PIG_TEST_FAUX=1", "TEST_FAUX_SLOW_COMPACTION=1", "PIG_HOME=" + dir}, "--offline", "--no-extensions", "--model", "test-faux/faux-1", "--session", current, "--session-dir", filepath.Join(dir, "sessions"))
		if _, err := io.WriteString(p.stdin, `{"id":"p","type":"prompt","message":"hi"}`+"\n"+`{"id":"p2","type":"prompt","message":"hi2"}`+"\n"); err != nil {
			t.Fatal(err)
		}
		order, rejected := awaitBatchPromptOrder(p)
		if want := []string{"p2", "p", "agent_start", "agent_end"}; !slices.Equal(order, want) || rejected == "" {
			t.Fatalf("run %d: order = %v (p2 error %q), want %v with p2 rejected", run, order, rejected, want)
		}
		p.closeAndWait("after the run")
	}
}
