package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/coding/pigversion"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// piModelRegistryObjects runs a model registry program through the installed Pi 1.2.0's ModelRuntime, the runtime behind an
// extension's ctx.modelRegistry (testdata/model-registry-oracle.mjs), and returns, for each find step, JSON.stringify of each
// model object Pi holds: what an extension reads from ctx.modelRegistry.find after the same steps. A model Pi does not have is nil.
func piModelRegistryObjects(t *testing.T, program ...map[string]any) []map[string]*string {
	t.Helper()
	root, err := filepath.EvalSymlinks("../../extensions/sdk-ts/node_modules/@earendil-works/pi-coding-agent")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Version string `json:"version"`
	}
	raw, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &manifest); err != nil || manifest.Version != pigversion.PigVersion {
		t.Fatalf("installed Pi %q (%v), want %s", manifest.Version, err, pigversion.PigVersion)
	}
	encoded, err := json.Marshal(program)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	command := exec.CommandContext(testbudget.Context(t), "node", filepath.Join("testdata", "model-registry-oracle.mjs"), root, string(encoded))
	command.Env = append(os.Environ(), "HOME="+home, "PI_OFFLINE=1", "PI_CODING_AGENT_DIR="+filepath.Join(home, "agent"))
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		t.Fatalf("Pi model registry oracle: %v\n%s", err, stderr.String())
	}
	var finds []map[string]*string
	if err := json.Unmarshal(output, &finds); err != nil {
		t.Fatalf("Pi model registry oracle output %q: %v", output, err)
	}
	return finds
}

// modelRegistryCheck is the model_registry_refresh argument (testdata/model-registry-refresh.mjs): the model objects Pi holds for
// provider ("" is registry-refresh) and, when auth is not nil, the auth every present model resolves.
func modelRegistryCheck(t *testing.T, provider string, objects map[string]*string, auth any) string {
	t.Helper()
	check := map[string]any{"objects": objects}
	if provider != "" {
		check["provider"] = provider
	}
	if auth != nil {
		check["auth"] = auth
	}
	data, err := json.Marshal(check)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
