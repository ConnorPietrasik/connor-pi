package cli

import (
	"testing"
)

func TestBuildModelParsesMaxThinkingSuffix(t *testing.T) {
	dir := t.TempDir()
	agentDirForModelOverride = dir
	t.Cleanup(func() { agentDirForModelOverride = "" })

	model, thinking, _, err := buildModel("github-copilot/gpt-6.1-sol:max", testServices(t, dir))
	if err != nil {
		t.Fatalf("buildModel: %v", err)
	}
	if model.ID != "gpt-6.1-sol" || thinking != "max" {
		t.Fatalf("model/thinking = %q/%q, want gpt-6.1-sol/max", model.ID, thinking)
	}
}
