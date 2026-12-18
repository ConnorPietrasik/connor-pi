package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// The rejection observer runs after the prompt's input await and after synchronous replies already queued by the same data callback (rpc-mode.ts:393-415).
func TestRPCPreflightRejectionYieldsToStateResponse(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "agent")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	models := `{"providers":{"fake-provider":{"baseUrl":"https://example.invalid","api":"openai-completions","models":[{"id":"fake-model","name":"Fake","contextWindow":128000,"maxTokens":4096}]}}}`
	if err := os.WriteFile(filepath.Join(dir, "models.json"), []byte(models), 0600); err != nil {
		t.Fatal(err)
	}
	p := startRPCProcessAt(t, t.TempDir(), []string{"HOME=" + home, "PIG_HOME=" + home, "PIG_CODING_AGENT_DIR=" + dir}, "--offline", "--no-extensions", "--no-session", "--model", "fake-provider/fake-model")
	p.send("{\"id\":\"prompt\",\"type\":\"prompt\",\"message\":\"Hello\"}\n{\"id\":\"state\",\"type\":\"get_state\"}")
	var records []rpcRecord
	p.await("state and preflight failure", func(r rpcRecord) bool { records = append(records, r); return len(records) == 2 })
	if records[0]["id"] != "state" || records[0]["success"] != true || records[1]["id"] != "prompt" || records[1]["success"] != false {
		t.Fatalf("records=%v", records)
	}
	p.closeAndWait("after preflight rejection")
}

// errAgentAlreadyProcessingMessage is prompt()'s rejection while a run is active without streamingBehavior (agent-session.ts:2100-2102).
const errAgentAlreadyProcessingMessage = "Agent is already processing. Specify streamingBehavior ('steer' or 'followUp') to queue the message."
