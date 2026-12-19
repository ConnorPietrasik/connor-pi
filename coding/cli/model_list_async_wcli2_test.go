package cli

// pi: packages/coding-agent/src/cli/list-models.ts

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding"
)

func listModelsServices(t *testing.T, agentDir string) *coding.AgentSessionServices {
	t.Helper()
	t.Setenv("PIG_HOME", t.TempDir())
	services, err := coding.CreateAgentSessionServices(coding.CreateAgentSessionServicesOptions{CWD: t.TempDir(), AgentDir: agentDir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(services.Close)
	return services
}

// main.ts:951 bounds listModels by AbortSignal.timeout(15_000) and list-models.ts:39 passes it to getAvailable: a pass the signal ends rejects
// (model-runtime.ts:381-386), so the call ends with the signal's error and no table line is printed.
func TestListModelsEndsAtItsSignalWithoutATable(t *testing.T) {
	filterAllProviderEnv(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("OPENCODE_API_KEY", "x")
	services := listModelsServices(t, t.TempDir())
	fired, cancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer cancel()
	var err error
	out := captureStdout(func() {
		err = listModels(fired, services.ModelRuntime(), services.Registry().ModelRegistry, "")
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("listModels = %v, want the fired bound", err)
	}
	if out != "" {
		t.Fatalf("stdout = %q, want no table after the bound fired", out)
	}
	if got := uncaughtListModelsError(err); got != "DOMException [TimeoutError]: The operation was aborted due to timeout" {
		t.Fatalf("uncaughtListModelsError = %q, want AbortSignal.timeout's error", got)
	}
}
