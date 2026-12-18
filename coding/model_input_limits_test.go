package coding

import (
	"os"
	"path/filepath"
	"testing"
)

func TestModelRuntimeInputLimitsGeneratedOverrideAndIsolation(t *testing.T) {
	dir := t.TempDir()
	config := `{"providers":{"openai":{"modelOverrides":{"chat-latest":{"inputLimits":{"images":{"resize":{"maxWidth":1000}}}}}}}}`
	if err := os.WriteFile(filepath.Join(dir, "models.json"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: t.TempDir(), AgentDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	model := services.ModelRuntime().GetModel("openai", "chat-latest")
	if model == nil || model.InputLimits == nil || model.InputLimits.Images == nil || model.InputLimits.Images.Resize == nil {
		t.Fatal("model input limits were dropped")
	}
	if model.InputLimits.MaxRequestBytes != 536870912 || model.InputLimits.Images.MaxPerRequest != 1500 || model.InputLimits.Images.Resize.MaxWidth != 1000 {
		t.Fatalf("input limits = %+v, images = %+v", model.InputLimits, model.InputLimits.Images)
	}
	model.InputLimits.Images.Resize.MaxWidth = 1
	again := services.ModelRuntime().GetModel("openai", "chat-latest")
	if again.InputLimits.Images.Resize.MaxWidth != 1000 {
		t.Fatal("runtime model aliases configuration")
	}
}
