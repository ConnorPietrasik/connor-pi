//go:build !pig_strip_node_extensions

package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

func TestSharedSubprocessModelOperationsAcrossModes(t *testing.T) {
	for _, mode := range []extension.ExtensionMode{extension.ModePrint, extension.ModeJSON, extension.ModeRPC} {
		t.Run(string(mode), func(t *testing.T) {
			t.Setenv("PIG_TEST_FAUX", "1")
			t.Setenv("PIG_TEST_FAUX_SCENARIO", "parity-basic")
			agentDir := t.TempDir()
			config := `{"providers":{"test-faux":{"baseUrl":"http://localhost:0","api":"test-faux","authHeader":false,"models":[{"id":"faux-1","name":"Test Faux","api":"test-faux","input":["text"],"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0},"contextWindow":128000,"maxTokens":4096}]}}}`
			if err := os.WriteFile(filepath.Join(agentDir, "models.json"), []byte(config), 0o644); err != nil {
				t.Fatal(err)
			}
			services, err := coding.CreateAgentSessionServices(coding.CreateAgentSessionServicesOptions{CWD: t.TempDir(), AgentDir: agentDir})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(services.Close)
			model, err := coding.BuildModel("test-faux/faux-1", services)
			if err != nil {
				t.Fatal(err)
			}
			runtime, err := coding.NewRuntime(coding.RuntimeOptions{Services: services})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = runtime.Close() }()
			session, err := runtime.New(coding.SessionStartOptions{Model: model, NoSession: true})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = session.Close() }()
			bridge := subprocess.NewUIBridge(func() {})
			host := subprocess.NewHost(t.TempDir())
			host.SetMode(string(mode))
			host.SetUIBridge(bridge)
			defer host.Shutdown("test done")
			detach := coding.BindSessionModelOperations(bridge, session, services)
			defer detach()
			fixture, err := filepath.Abs(filepath.Join("testdata", "model-operations.mjs"))
			if err != nil {
				t.Fatal(err)
			}
			ctx := testbudget.Context(t)
			ext, err := host.Load(ctx, subprocess.ExtConfig{Name: "model-operations", Source: fixture, Enabled: true})
			if err != nil {
				t.Fatal(err)
			}
			command, ok := ext.Commands["model_operations"]
			if !ok {
				t.Fatal("model_operations command not registered")
			}
			if err := command.Handler(ctx, ""); err != nil {
				t.Fatal(err)
			}
		})
	}
}
