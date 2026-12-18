package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Pi's get_available_models answers the model runtime's availability snapshot and nothing else (rpc-mode.ts:490-493). With no credential, no configured provider and no extension provider the snapshot is empty, so Pi answers []: the no-model placeholder is not a model.
func TestRPCGetAvailableModelsIsTheSnapshotAloneWhenNothingIsAvailable(t *testing.T) {
	home := t.TempDir()
	env := []string{"HOME=" + home, "PIG_HOME=" + filepath.Join(home, "pig"), "PIG_CODING_AGENT_DIR=" + filepath.Join(home, "agent"), "PIG_OFFLINE=1", "FORCE_COLOR=0"}
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasSuffix(name, "_API_KEY") || strings.HasSuffix(name, "_TOKEN") || strings.HasSuffix(name, "_KEY") || name == "ANTHROPIC_FEDERATION_RULE_ID" {
			env = append(env, name+"=")
		}
	}
	p := startRPCProcessAt(t, t.TempDir(), env, "--no-extensions", "--no-session")
	p.send(`{"id":"models","type":"get_available_models"}`)
	var models []any
	p.await("get_available_models", func(record rpcRecord) bool {
		if record["type"] != "response" || record["id"] != "models" {
			return false
		}
		data, _ := record["data"].(map[string]any)
		models, _ = data["models"].([]any)
		return true
	})
	if len(models) != 0 {
		t.Fatalf("get_available_models = %v, want [] as Pi's empty snapshot", models)
	}
	p.closeAndWait("after get_available_models")
}
