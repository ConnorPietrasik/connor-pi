package codingagent

import (
	"context"
	"encoding/json"
	"github.com/Pi-in-Go/PiG/ai"
	"strings"
	"testing"
	"testing/synctest"
)

func modelCommandProbe(t *testing.T) (*InteractiveMode, *ai.InMemoryModelsStore, *interactiveCatalogStore) {
	t.Helper()
	registry, _, store := radiusTestRegistry(t, "", map[string]ai.Credential{"radius": {Type: ai.CredentialAPIKey, Key: "key"}})
	if err := store.Write(t.Context(), "radius", ai.ModelsStoreEntry{Models: mustStoredModels([]json.RawMessage{storedPickerModel("cached", "Cached")})}); err != nil {
		t.Fatal(err)
	}
	registry.RefreshCatalogs(t.Context(), CatalogRefreshOptions{})
	blocked := &interactiveCatalogStore{InMemoryModelsStore: store, release: make(chan struct{}), started: make(chan context.Context, 4)}
	registry.SetModelsStore(blocked)
	m, _ := newExtensionDialogProbeSized(t, 100, 40)
	m.opts.ModelRegistry = registry
	m.opts.AgentDir = registry.agentDir
	m.runCtx = t.Context()
	m.statusLine = NewFooterComponent(nil, "", nil)
	m.slashRegistry = NewSlashRegistry()
	m.opts.ModelBuilder = func(spec string) (*ai.Model, error) {
		_, id, _ := strings.Cut(spec, "/")
		return &ai.Model{ID: id, DisplayName: id, ProviderMeta: ai.ProviderMetadata{ProviderID: "radius"}}, nil
	}
	return m, store, blocked
}

func TestModelCommandScopedMissDoesNotRefresh(t *testing.T) {
	clearAllAuthEnv(t)
	t.Setenv("PI_OFFLINE", "1")
	synctest.Test(t, func(t *testing.T) {
		m, _, blocked := modelCommandProbe(t)
		m.scopedModelIDs = []string{"radius/unavailable"}
		called := false
		m.findExactModelMatch(t.Context(), "cached", func(spec string, ok bool) {
			called = true
			if ok || spec != "" {
				t.Errorf("out-of-scope match=%q, %v", spec, ok)
			}
		})
		if !called || len(blocked.started) != 0 {
			t.Fatal("scoped miss refreshed")
		}
	})
}

func TestModelCommandCompletionDoesNotOutliveOwner(t *testing.T) {
	clearAllAuthEnv(t)
	t.Setenv("PI_OFFLINE", "1")
	for _, phase := range []string{"refreshing", "queued", "backpressure"} {
		t.Run(phase, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m, _, blocked := modelCommandProbe(t)
				owner, cancel := context.WithCancel(t.Context())
				defer cancel()
				m.backgroundCtx = owner
				called := false
				if phase == "backpressure" {
					for range cap(m.uiTaskCh) {
						m.uiTaskCh <- func() {}
					}
				}
				m.findExactModelMatch(t.Context(), "not-cached", func(string, bool) { called = true })
				<-blocked.started
				if phase != "refreshing" {
					close(blocked.release)
				}
				if phase == "queued" {
					m.backgroundTasks.Wait()
				} else {
					synctest.Wait()
				}
				cancel()
				m.backgroundTasks.Wait()
				for len(m.uiTaskCh) > 0 {
					(<-m.uiTaskCh)()
				}
				if called {
					t.Fatal("completion outlived the owner")
				}
			})
		})
	}
}
