package codingagent

// pi: packages/coding-agent/src/modes/interactive/components/model-selector.ts (`void this.refreshModels()`) and model-catalog-refresh.ts

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
)

// lingeringCatalogStore ends a read when its context ends, after the time a store takes to finish the write it had started: the work a catalog refresh
// leaves behind in the agent directory when its callers cancel it.
type lingeringCatalogStore struct {
	ai.ModelsStore
	started chan struct{}
	settled atomic.Bool
	// flush is the write the store finishes after the cancel, when it has a file to write to.
	flush func()
}

func (s *lingeringCatalogStore) Read(ctx context.Context, providerID string) (*ai.ModelsStoreEntry, error) {
	if providerID == "radius" {
		select {
		case s.started <- struct{}{}:
		default:
		}
		<-ctx.Done()
		time.Sleep(time.Second)
		if s.flush != nil {
			s.flush()
		}
		s.settled.Store(true)
		return nil, ctx.Err()
	}
	return s.ModelsStore.Read(ctx, providerID)
}

// Pi's refreshModelCatalogs lets the runtime's refresh run on after its last waiter aborted (model-catalog-refresh.ts), and nothing joins it. PiG's
// refresh is a task of the registry: closing the registry's model tasks waits for it, so the agent directory is not written after Close returns.
func TestModelCatalogRefreshAfterRegistryCloseIsAborted(t *testing.T) {
	t.Setenv("PI_OFFLINE", "1")
	registry, _, _ := modelsJSONTestRegistry(t, "", nil)
	registry.CloseModelTasks()

	result, err := RefreshModelCatalogs(t.Context(), registry)

	if err != nil || !result.Aborted {
		t.Errorf("refresh after Close = %+v, %v; want an aborted result", result, err)
	}
}

// Opening the model selector starts a catalog refresh that nothing awaited. Quitting after the selector closes must leave neither the selector's refresh
// task nor the registry's operation running: with a file-backed registry the operation writes auth.json and models-store.json in the agent directory.
func selectorTaskMode(t *testing.T, caller context.Context) (*InteractiveMode, modelSelectorRuntime) {
	t.Helper()
	registry, _, _ := modelsJSONTestRegistry(t, "", nil)
	m := NewInteractiveMode(nil, InteractiveModeOptions{AgentDir: t.TempDir(), ModelRegistry: registry})
	m.backgroundCtx, m.backgroundCancel = context.WithCancel(t.Context())
	return m, modelSelectorRuntime{m: m, registry: registry, ctx: caller}
}

// Run's teardown cancels the background context and then joins m.backgroundTasks: the selector's refresh is one of them, so the join waits for it.
func TestModelSelectorTaskIsJoinedByTheModesBackgroundTasks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, runtime := selectorTaskMode(t, t.Context())
		started := make(chan struct{})
		var finished atomic.Bool
		if !runtime.StartModelSelectorTask(func(ctx context.Context) {
			close(started)
			<-ctx.Done()
			time.Sleep(time.Second) // the refresh call is still returning
			finished.Store(true)
		}) {
			t.Fatal("a live mode refused the selector's refresh")
		}
		<-started

		m.backgroundCancel()
		m.backgroundTasks.Wait()
		finishedAtJoin := finished.Load()
		time.Sleep(2 * time.Second) // lets a task the join did not wait for end, so the failure reports instead of deadlocking the bubble

		if !finishedAtJoin {
			t.Error("the mode's background-task join returned while the selector's refresh was still running")
		}
	})
}

// The mode's background context, which Run cancels at teardown, ends the selector's refresh while its caller is still alive.
func TestModelSelectorTaskEndsWithTheModesBackgroundContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		caller, cancelCaller := context.WithCancel(t.Context())
		m, runtime := selectorTaskMode(t, caller)
		taskCtx := make(chan context.Context, 1)
		runtime.StartModelSelectorTask(func(ctx context.Context) { taskCtx <- ctx; <-ctx.Done() })
		ctx := <-taskCtx

		m.backgroundCancel()
		synctest.Wait()
		ended := ctx.Err() != nil
		cancelCaller() // lets a task that ignored the background context end
		m.backgroundTasks.Wait()

		if !ended {
			t.Error("cancelling the mode's background context did not end the selector's refresh")
		}
	})
}

// The selector's caller ends the refresh too (the picker's context), while the mode is still running.
func TestModelSelectorTaskEndsWithItsCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		caller, cancelCaller := context.WithCancel(t.Context())
		m, runtime := selectorTaskMode(t, caller)
		taskCtx := make(chan context.Context, 1)
		runtime.StartModelSelectorTask(func(ctx context.Context) { taskCtx <- ctx; <-ctx.Done() })
		ctx := <-taskCtx

		cancelCaller()
		synctest.Wait()
		ended := ctx.Err() != nil
		m.backgroundCancel() // lets a task that ignored its caller end
		m.backgroundTasks.Wait()

		if !ended {
			t.Error("cancelling the selector's caller did not end its refresh")
		}
	})
}

// A mode that is already shutting down admits no refresh.
func TestModelSelectorTaskIsRefusedAfterTheModeShutsDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, runtime := selectorTaskMode(t, t.Context())
		m.backgroundCancel()
		ran := false
		if runtime.StartModelSelectorTask(func(context.Context) { ran = true }) {
			t.Error("a shut-down mode admitted the selector's refresh")
		}
		m.backgroundTasks.Wait()
		if ran {
			t.Error("a shut-down mode ran the selector's refresh")
		}
	})
}

// The production path: opening the selector through PickModel, the mode's background cancellation (Run's teardown) ends the catalog operation the
// selector's refresh started, although the picker is still open and its caller alive.
func TestPanickingCatalogRefreshIsReportedAndSettlesItsWaiters(t *testing.T) {
	t.Setenv("PI_OFFLINE", "1")
	registry, _, _ := modelsJSONTestRegistry(t, "", nil)
	synctest.Test(t, func(t *testing.T) {
		var reported atomic.Value
		defer SetUncaughtGoroutineHandler(func(value any, _ []byte) { reported.Store(value) })()
		detach := registry.ObserveChanges(func() { panic("observer failed") })
		defer detach()
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		result, err := RefreshModelCatalogs(ctx, registry)

		if err != nil || !result.Aborted {
			t.Errorf("waiter of a panicking refresh = %+v, %v; want the aborted result", result, err)
		}
		if got := reported.Load(); got != "observer failed" {
			t.Errorf("uncaught handler received %v, want the panic value", got)
		}
	})
}
