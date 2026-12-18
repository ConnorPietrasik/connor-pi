package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// replaceLogLines returns the fixture's log with the per-process random instance
// identities replaced by first-seen ordinals (A, B, ...), so a test asserts which
// events shared an extension instance without depending on the random values.
func replaceLogLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read replace log: %v", err)
	}
	ordinals := map[string]string{}
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		fields := strings.Fields(line)
		for i, field := range fields {
			if id, ok := strings.CutPrefix(field, "instance="); ok {
				if _, seen := ordinals[id]; !seen {
					ordinals[id] = string(rune('A' + len(ordinals)))
				}
				fields[i] = "instance=" + ordinals[id]
			}
		}
		lines = append(lines, strings.Join(fields, " "))
	}
	return lines
}

// rpcResponseData returns the data object of the successful response to id.
func rpcResponseData(t *testing.T, p *rpcProcess, id string) map[string]any {
	t.Helper()
	var data map[string]any
	p.await("response "+id, func(record rpcRecord) bool {
		if record["type"] != "response" || record["id"] != id {
			return false
		}
		if record["success"] != true {
			t.Fatalf("response %s = %v\n%s", id, record, p.stderr.String())
		}
		data, _ = record["data"].(map[string]any)
		return true
	})
	return data
}

const piStaleMessage = "This extension ctx is stale after session replacement or reload. Do not use a captured pi or command ctx after ctx.newSession(), ctx.fork(), ctx.switchSession(), or ctx.reload(). For newSession, fork, and switchSession, move post-replacement work into withSession and use the ctx passed to withSession. For reload, do not use the old ctx after await ctx.reload()."

// Pi's switchSession calls createRuntime for the destination cwd, and createRuntime loads the destination's settings and resolves its packages, so fileURLToPath's error for an invalid local file: URL in the destination project fails the switch (package-manager.ts:912-926). The startup project is valid, so only the replacement build can raise it.
func TestRPCSwitchSessionFailsForADestinationWithAnInvalidFileURLPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the pig binary")
	}
	home := t.TempDir()
	startup, destination := filepath.Join(home, "startup"), filepath.Join(home, "destination")
	for _, dir := range []string{startup, filepath.Join(destination, codingagent.ConfigDirName())} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(destination, codingagent.ConfigDirName(), "settings.json"), []byte(`{"packages":["file:///%2Fbad","./missing-package"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	destination, err := filepath.EvalSymlinks(destination)
	if err != nil {
		t.Fatal(err)
	}
	sessionDir := filepath.Join(home, "sessions")
	other, err := codingagent.NewSessionManagerWithDir(destination, sessionDir).Create("destination-session", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.AppendMessage(agent.AgentMessage{User: &agent.UserMessage{Role: agent.RoleUser, Content: ai.UserContentBlocks{ai.TextContent{Text: "from elsewhere"}}, Timestamp: 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := other.AppendMessage(agent.AgentMessage{Assistant: &agent.AssistantMessage{Role: agent.RoleAssistant, Content: []ai.AssistantContentBlock{ai.TextContent{Text: "reply"}}, Usage: &ai.Usage{Input: 1, Output: 1}, StopReason: "stop", Timestamp: 2}}); err != nil {
		t.Fatal(err)
	}
	p := startRPCProcessAt(t, startup, []string{
		"PIG_HOME=" + home, "PIG_CODING_AGENT_DIR=" + filepath.Join(home, "agent"), "PIG_TEST_FAUX=1",
	}, "--model", "test-faux/faux-1", "--session-dir", sessionDir, "--approve")
	p.sendJSON(map[string]any{"id": "switch", "type": "switch_session", "sessionPath": other.Path()})
	var failure string
	p.await("failed switch_session response", func(record rpcRecord) bool {
		if record["type"] != "response" || record["id"] != "switch" {
			return false
		}
		if record["success"] == true {
			t.Fatalf("switch_session into a project with an invalid file: package succeeded: %v", record)
		}
		failure, _ = record["error"].(string)
		return true
	})
	if !strings.Contains(failure, strings.TrimPrefix(invalidFileURLMessage(), "File URL path ")) {
		t.Fatalf("switch_session error = %q, want fileURLToPath's invalid file: URL error", failure)
	}
	p.closeAndWait("after the failed switch")
	// package-manager.ts:912-926 computes every identity before installing any package, so ./missing-package is never install-attempted. Only validateConfiguredPackageSources ahead of the install step (installPackagesForLoad) keeps stderr free of the install report.
	if stderr := p.stderr.String(); strings.Contains(stderr, "Could not install") || strings.Contains(stderr, "Reinstalled") {
		t.Fatalf("the replacement build attempted an install before validating package identities:\n%s", stderr)
	}
}
