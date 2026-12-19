package cli

// pi: packages/coding-agent/src/package-manager-cli.ts

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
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

	t.Run("initial cache restoration passes caller cancellation to every provider read", func(t *testing.T) {
		newPackageCommandPathsFixture(t)
		// Pi restores the cache of every refreshable provider concurrently (models.ts:562-576, read at :540): radius through its own provider and every other built-in through withRemoteCatalog (model-runtime.ts:228-231). PiG reads radius in radius_models.go and the others through the remote catalog collection, so the test cancels only once both paths are reading. Pi's refresh races the reads against the signal (models.ts:586,605), so the constructor need not join them.
		callerCause := errors.New("caller cancelled the initial refresh")
		announced := make(chan string)
		var released sync.WaitGroup
		var causesMu sync.Mutex
		var causes []error
		store := initialCatalogStore{InMemoryModelsStore: ai.NewInMemoryModelsStore(), read: func(ctx context.Context, provider string) (*ai.ModelsStoreEntry, error) {
			select {
			case announced <- provider:
				// The test counted this read before it cancelled and closes the runtime only after the read returned, so only the caller's cancellation can release it.
				defer released.Done()
				<-ctx.Done()
				causesMu.Lock()
				causes = append(causes, context.Cause(ctx))
				causesMu.Unlock()
			case <-ctx.Done():
			}
			return nil, context.Cause(ctx)
		}}
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		type created struct {
			modelRuntime *coding.ModelRuntime
			err          error
		}
		result := make(chan created, 1)
		go func() {
			modelRuntime, err := coding.CreateModelRuntime(ctx, coding.CreateModelRuntimeOptions{ModelsStore: store})
			result <- created{modelRuntime, err}
		}()
		// refreshRemoteCatalogs iterates ai.ListProviders and returns without reading when that is empty, so with no built-in catalog only radius reads and
		// waiting for a second announcement would block on the unbuffered send above forever.
		wantRemote := hasRemoteCatalogProvider()
		var radius, remote bool
		for !radius || (wantRemote && !remote) {
			select {
			case provider := <-announced:
				released.Add(1)
				if provider == codingagent.RadiusProviderID {
					radius = true
				} else {
					remote = true
				}
			case outcome := <-result:
				t.Fatalf("constructor returned before the radius and remote catalog reads started: radius=%v remote=%v wantRemote=%v err=%v", radius, remote, wantRemote, outcome.err)
			}
		}
		cancel(callerCause)
		outcome := <-result
		require.NoError(t, outcome.err)
		t.Cleanup(outcome.modelRuntime.Close)
		released.Wait()
		require.NotEmpty(t, causes)
		for _, cause := range causes {
			assert.ErrorIs(t, cause, callerCause)
		}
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
					if provider != codingagent.RadiusProviderID {
						startedAfterClose.Add(1)
					}
					return nil, nil
				}
				<-ctx.Done()
				if provider != codingagent.RadiusProviderID {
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

	for _, tc := range []struct {
		name                        string
		allowNetwork, offline, skip bool
		requests                    int32
	}{
		{name: "initial refresh is cache-only by default"},
		{name: "initial network refresh is explicit", allowNetwork: true, requests: 1},
		{name: "offline blocks initial network refresh", allowNetwork: true, offline: true},
		{name: "refreshOnCreate false skips network and cache restoration", allowNetwork: true, skip: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPackageCommandPathsFixture(t)
			if !tc.offline {
				require.NoError(t, os.Unsetenv("PI_OFFLINE"))
			}
			t.Setenv("RADIUS_API_KEY", "")
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				assert.Equal(t, "/v1/config", r.URL.Path)
				assert.Equal(t, "Bearer selected-key", r.Header.Get("Authorization"))
				_, _ = w.Write([]byte(`{"baseUrl":"https://gateway.invalid/v1","models":[{"id":"remote","name":"Remote","reasoning":false,"input":["text"],"cost":{"input":1,"output":2,"cacheRead":0,"cacheWrite":0},"contextWindow":128000,"maxTokens":16384}]}`))
			}))
			t.Cleanup(server.Close)
			writePackageCommandSettings(t, filepath.Join(f.agentDir, "models.json"), map[string]any{"providers": map[string]any{"gateway": map[string]any{"oauth": "radius", "baseUrl": server.URL + "/v1"}}})
			writeStartupFixtureFile(t, filepath.Join(f.agentDir, "auth.json"), `{"gateway":{"type":"api_key","key":"selected-key"}}`)
			runtime, err := coding.CreateModelRuntime(t.Context(), coding.CreateModelRuntimeOptions{AllowModelNetwork: tc.allowNetwork, RefreshOnCreate: new(!tc.skip)})
			require.NoError(t, err)
			assert.Equal(t, tc.requests, requests.Load())
			if tc.requests != 0 {
				assert.NotNil(t, runtime.GetModel("gateway", "remote"))
				_, err := os.Stat(filepath.Join(f.agentDir, "models-store.json"))
				assert.NoError(t, err)
			}
		})
	}

	t.Run("initial network refresh timeout cancels cache restoration", func(t *testing.T) {
		newPackageCommandPathsFixture(t)
		require.NoError(t, os.Unsetenv("PI_OFFLINE"))
		synctest.Test(t, func(t *testing.T) {
			// Every provider that refreshes reads the store from its own goroutine.
			var causeMu sync.Mutex
			var cause error
			store := initialCatalogStore{InMemoryModelsStore: ai.NewInMemoryModelsStore(), read: func(ctx context.Context, _ string) (*ai.ModelsStoreEntry, error) {
				<-ctx.Done()
				causeMu.Lock()
				defer causeMu.Unlock()
				cause = context.Cause(ctx)
				return nil, cause
			}}
			runtime, err := coding.CreateModelRuntime(t.Context(), coding.CreateModelRuntimeOptions{ModelsStore: store, AllowModelNetwork: true, ModelRefreshTimeoutMs: new(1)})
			require.NoError(t, err)
			assert.NotNil(t, runtime)
			causeMu.Lock()
			defer causeMu.Unlock()
			assert.ErrorIs(t, cause, context.DeadlineExceeded)
		})
	})
}

// hasRemoteCatalogProvider reports whether refreshRemoteCatalogs has a built-in provider to read. It returns false once the built-in
// catalog is empty: remoteCatalogProviderIDs then yields nothing, the refresh returns without touching the catalog store, and no test can
// observe a remote read running.
func hasRemoteCatalogProvider() bool {
	for _, id := range ai.ListProviders() {
		if id != codingagent.RadiusProviderID {
			return true
		}
	}
	return false
}
