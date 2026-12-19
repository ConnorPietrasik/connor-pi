package coding

// pi: packages/coding-agent/src/core/agent-session-services.ts

import (
	"context"
	"errors"
	"testing"
)

// agent-session-services.ts:140-146 hands options.modelRuntimeSignal to ModelRuntime.create and to nothing else: `await resourceLoader.reload(options.resourceLoaderReloadOptions)`
// (:154) takes no signal, so a reload that is still running when the signal fires runs to its end and the services are created.
func TestServicesReloadOutlivesTheModelRuntimeSignal(t *testing.T) {
	t.Setenv("PIG_HOME", t.TempDir())
	bound := errors.New("the model runtime bound fired")
	signal, expire := context.WithCancelCause(t.Context())
	loads := 0
	var afterBound error
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{
		CWD: t.TempDir(), AgentDir: t.TempDir(), ModelRuntimeSignal: signal,
		ResourceLoaderOptions: &DefaultResourceLoaderOptions{LoadExtensions: func(ctx context.Context, _ ExtensionLoadRequest) (LoadExtensionsResult, error) {
			loads++
			// The bound fires while the reload is running.
			expire(bound)
			afterBound = ctx.Err()
			return LoadExtensionsResult{}, ctx.Err()
		}},
	})
	if err != nil {
		t.Fatalf("creation failed with %v: the reload ended at the model runtime bound", err)
	}
	t.Cleanup(services.Close)
	if loads != 1 {
		t.Fatalf("the extension loader ran %d times, want once", loads)
	}
	if !errors.Is(context.Cause(signal), bound) {
		t.Fatalf("the signal ended with %v, want the bound", context.Cause(signal))
	}
	if afterBound != nil {
		t.Fatalf("the reload saw %v after the bound fired, want a live context", afterBound)
	}
}
