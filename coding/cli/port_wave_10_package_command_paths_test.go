package cli

// pi: packages/coding-agent/src/package-manager-cli.ts

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
)

// Constructor ownership supporting package-command-paths.test.ts:460 and model-runtime.ts:173-226.
func TestPortWave10ModelRuntimeCreation(t *testing.T) {
	t.Run("explicit model path is loaded and retained across refresh", func(t *testing.T) {
		f := newPackageCommandPathsFixture(t)
		path := filepath.Join(f.root, "configuration", "custom.json")
		authPath := filepath.Join(f.root, "credentials", "selected.json")
		writeStartupFixtureFile(t, authPath, `{"custom":{"type":"api_key","key":"selected-key"}}`)
		writeStartupFixtureFile(t, path, `{"providers":{"custom":{"api":"openai-completions","baseUrl":"https://custom.invalid","models":[{"id":"first"}]}}}`)
		writeStartupFixtureFile(t, filepath.Join(f.agentDir, "models.json"), `{"providers":{"wrong":{"api":"openai-completions","baseUrl":"https://wrong.invalid","models":[{"id":"wrong"}]}}}`)
		runtime, err := coding.CreateModelRuntime(t.Context(), coding.CreateModelRuntimeOptions{AuthPath: authPath, ModelsPath: new(&path)})
		require.NoError(t, err)
		require.NotNil(t, runtime.GetModel("custom", "first"))
		assert.Nil(t, runtime.GetModel("wrong", "wrong"))
		check, err := runtime.CheckAuth(t.Context(), "custom")
		require.NoError(t, err)
		require.NotNil(t, check)
		assert.Equal(t, ai.CredentialAPIKey, check.Type)
		writeStartupFixtureFile(t, path, `{"providers":{"custom":{"api":"openai-completions","baseUrl":"https://custom.invalid","models":[{"id":"second"}]}}}`)
		result := runtime.Refresh(t.Context(), ai.ModelsRefreshOptions{AllowNetwork: new(false)})
		assert.False(t, result.Aborted)
		assert.Empty(t, result.Errors)
		assert.Nil(t, runtime.GetModel("custom", "first"))
		assert.NotNil(t, runtime.GetModel("custom", "second"))
	})

	t.Run("null model path disables the default file and refreshOnCreate false does not read the store", func(t *testing.T) {
		f := newPackageCommandPathsFixture(t)
		writeStartupFixtureFile(t, filepath.Join(f.agentDir, "models.json"), `{"providers":{"wrong":{"api":"openai-completions","baseUrl":"https://wrong.invalid","models":[{"id":"wrong"}]}}}`)
		var reads atomic.Int32
		store := initialCatalogStore{InMemoryModelsStore: ai.NewInMemoryModelsStore(), read: func(context.Context, string) (*ai.ModelsStoreEntry, error) {
			reads.Add(1)
			return nil, nil
		}}
		runtime, err := coding.CreateModelRuntime(t.Context(), coding.CreateModelRuntimeOptions{ModelsPath: new((*string)(nil)), ModelsStore: store, RefreshOnCreate: new(false)})
		require.NoError(t, err)
		assert.Nil(t, runtime.GetModel("wrong", "wrong"))
		assert.Zero(t, reads.Load())
	})

	t.Run("Close joins the remote catalog reads of a cancelled initial refresh", func(t *testing.T) {
		if !hasRemoteCatalogProvider() {
			t.Skip("no built-in provider besides radius: refreshRemoteCatalogs reads nothing, so Close has no remote read to join")
		}
		newPackageCommandPathsFixture(t)
		synctest.Test(t, func(t *testing.T) {
			// Pi's create returns once the caller aborts while the raced reads finish on their own (models.ts:586,605). The Go runtime owns that remaining work, so Close must not return while a remote catalog read it started is still running: work that outlives Close can recreate auth.json in a directory its owner is removing.
			unwind := make(chan struct{})
			var unwound sync.Once
			defer unwound.Do(func() { close(unwind) })
			var remoteReads, startedAfterClose atomic.Int32
			var closeReturned atomic.Bool
			store := initialCatalogStore{InMemoryModelsStore: ai.NewInMemoryModelsStore(), read: func(ctx context.Context, provider string) (*ai.ModelsStoreEntry, error) {
				if closeReturned.Load() {
					if provider != "radius" {
						startedAfterClose.Add(1)
					}
					return nil, nil
				}
				<-ctx.Done()
				if provider != "radius" {
					remoteReads.Add(1)
					defer remoteReads.Add(-1)
					// A store read that is slow to unwind after cancellation.
					<-unwind
				}
				return nil, context.Cause(ctx)
			}}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			type created struct {
				modelRuntime *coding.ModelRuntime
				err          error
			}
			result := make(chan created, 1)
			go func() {
				modelRuntime, err := coding.CreateModelRuntime(ctx, coding.CreateModelRuntimeOptions{ModelsStore: store})
				result <- created{modelRuntime, err}
			}()
			// Every provider read is now waiting for the caller's signal.
			synctest.Wait()
			cancel()
			outcome := <-result
			require.NoError(t, outcome.err)
			synctest.Wait()
			require.Positive(t, remoteReads.Load(), "no remote catalog read was running after the cancellation")
			closed := make(chan struct{})
			go func() {
				outcome.modelRuntime.Close()
				close(closed)
			}()
			synctest.Wait()
			select {
			case <-closed:
				t.Errorf("Close returned while %d remote catalog reads were still running", remoteReads.Load())
			default:
			}
			unwound.Do(func() { close(unwind) })
			<-closed
			closeReturned.Store(true)
			assert.Zero(t, remoteReads.Load())
			// A closed runtime starts no remote catalog work.
			outcome.modelRuntime.Refresh(t.Context(), ai.ModelsRefreshOptions{AllowNetwork: new(false)})
			synctest.Wait()
			assert.Zero(t, startedAfterClose.Load())
		})
	})
}

// hasRemoteCatalogProvider reports whether refreshRemoteCatalogs has a built-in provider to read. It returns false once the built-in
// catalog is empty: remoteCatalogProviderIDs then yields nothing, the refresh returns without touching the catalog store, and no test can
// observe a remote read running.
func hasRemoteCatalogProvider() bool {
	for _, id := range ai.ListProviders() {
		if id != "radius" {
			return true
		}
	}
	return false
}
