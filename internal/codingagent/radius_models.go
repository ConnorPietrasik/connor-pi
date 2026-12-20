package codingagent

// Dynamic catalog refresh for one ModelRegistry, and the models.json
// composition helpers the registry reads before provider resolution.

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/Pi-in-Go/PiG/ai"
)

// CatalogRefreshOptions selects providers and whether network access is allowed.
// An empty Providers list refreshes every dynamic provider.
type CatalogRefreshOptions struct {
	AllowNetwork bool
	Force        *bool
	Providers    []string
}

// CatalogRefreshResult mirrors upstream ModelsRefreshResult.
type CatalogRefreshResult struct {
	Aborted bool
	Errors  map[string]error
	// errorOrder retains Promise settlement order, which Pi exposes by iterating its error Map.
	errorOrder []string
}

// ModelNetworkEnabled mirrors ModelRuntime.modelNetworkEnabled
// (PI_OFFLINE === undefined). PIG_OFFLINE is Pig's product-neutral alias.
func ModelNetworkEnabled() bool {
	if _, set := os.LookupEnv("PI_OFFLINE"); set {
		return false
	}
	value := strings.ToLower(strings.TrimSpace(os.Getenv("PIG_OFFLINE")))
	return value != "1" && value != "true" && value != "yes"
}

type catalogRefreshState struct {
	generation uint64
	cancel     context.CancelFunc
	publish    sync.Mutex
}

// defaultModelsStore mirrors ModelRuntime.create: models-store.json next to
// models.json, or an in-memory store without an agent directory.
func defaultModelsStore(agentDir string) ai.ModelsStore {
	if agentDir == "" {
		return ai.NewInMemoryModelsStore()
	}
	return ai.NewFileModelsStore(filepath.Join(agentDir, "models-store.json"))
}

// SetModelsStore replaces the dynamic catalog store.
func (r *ModelRegistry) SetModelsStore(store ai.ModelsStore) {
	r.mu.Lock()
	r.modelsStore = store
	r.mu.Unlock()
}

// dropUncomposableProviders removes models.json providers that set "oauth"
// without "baseUrl", or define a custom model without a base URL, and reports
// them. Upstream applyModelsJson throws for such a provider; the runtime records
// the composition error and keeps the base. A custom model's base URL comes from
// the model, the provider, then the built-in model findModelDefaults picks
// (provider-composer.ts modelFromJson), so a built-in provider whose models ship
// without one needs a base URL in models.json too. The defaults
// come from the whole generated catalog: a stripped API's models are not offered
// (ai.ListModels omits them), but their base URL still composes the entry.
func (c *modelsConfig) recordComposeFailure(providerID, message string) {
	if c.composeFailures == nil {
		c.composeFailures = map[string]string{}
	}
	c.composeFailures[providerID] = message
}

// firstModelDefinitionFailure is the error provider-composer.ts modelFromJson (:216-229) throws for the first custom model of the provider that
// cannot be built, or "": no api (model, provider, then the built-in model findModelDefaults picks), no base URL (the same order), a
// contextWindow or maxTokens that is not positive. A model checks in that order and the models in definition order. An "oauth" provider's
// missing api is judged later, against its catalog.
func firstModelDefinitionFailure(providerID string, provider providerConfig) string {
	var builtIn []*ai.Model
	// pig additive (D92): a stripped API leaves the offered catalog, not the defaults a models.json entry composes from.
	for i := range ai.GeneratedModels {
		if generated := &ai.GeneratedModels[i]; generated.Provider == providerID {
			builtIn = append(builtIn, generated.ToModel())
		}
	}
	builtInIndex := newNativeModelIndex(builtIn)
	for _, model := range provider.Models {
		api := firstModelValue(model.API, provider.API)
		defaults := builtInIndex.find(model.ID, ai.API(api))
		if api == "" && defaults != nil {
			api = string(defaults.ProviderMeta.API)
		}
		// An "oauth" provider's base models come from its catalog, which is not loaded when the configuration is read, so only a provider
		// whose base models are the built-in ones can be judged here.
		if api == "" && provider.OAuth == nil {
			return fmt.Sprintf(`Provider %s, model %s: no "api" specified. Set at provider or model level.`, providerID, model.ID)
		}
		baseURL := firstModelValue(model.BaseURL, provider.BaseURL)
		if baseURL == "" && defaults != nil {
			baseURL = defaults.ProviderMeta.BaseURL
		}
		if baseURL == "" {
			return fmt.Sprintf("Provider %s: \"baseUrl\" is required when defining custom models.", providerID)
		}
		if model.ContextWindow != nil && *model.ContextWindow <= 0 {
			return fmt.Sprintf("Provider %s, model %s: invalid contextWindow", providerID, model.ID)
		}
		if model.MaxTokens != nil && *model.MaxTokens <= 0 {
			return fmt.Sprintf("Provider %s, model %s: invalid maxTokens", providerID, model.ID)
		}
	}
	return ""
}

func dropUncomposableProviders(config *modelsConfig) []string {
	var failures []string
	for providerID, provider := range config.Providers {
		if provider.OAuth != nil && provider.OAuth.Kind != "" && provider.BaseURL == "" {
			message := fmt.Sprintf("Provider %s: \"baseUrl\" is required when \"oauth\" is set.", providerID)
			failures = append(failures, fmt.Sprintf("Provider %q: %s", providerID, message))
			config.recordComposeFailure(providerID, message)
			delete(config.Providers, providerID)
			continue
		}
		// upstream: provider-composer.ts applyModelsJson rejects a provider that configures nothing.
		if len(provider.Models) == 0 && provider.BaseURL == "" && provider.Headers == nil && provider.Compat == nil && len(provider.ModelOverrides) == 0 && provider.APIKey == "" && provider.OAuth == nil && provider.AuthHeader == nil {
			message := fmt.Sprintf("Provider %s: must specify \"baseUrl\", \"headers\", \"compat\", \"modelOverrides\", or \"models\".", providerID)
			failures = append(failures, fmt.Sprintf("Provider %q: %s", providerID, message))
			config.recordComposeFailure(providerID, message)
			delete(config.Providers, providerID)
			continue
		}
		if message := firstModelDefinitionFailure(providerID, provider); message != "" {
			failures = append(failures, fmt.Sprintf("Provider %q: %s", providerID, message))
			config.recordComposeFailure(providerID, message)
			delete(config.Providers, providerID)
		}
	}
	slices.Sort(failures)
	return failures
}

func nilIfEmptySlice[S ~[]E, E any](s S) S {
	if len(s) == 0 {
		return nil
	}
	return s
}

func nilIfEmptyMap[M ~map[K]V, K comparable, V any](m M) M {
	if len(m) == 0 {
		return nil
	}
	return m
}

func (r *ModelRegistry) storedCredential(providerID string) (ai.Credential, bool) {
	return r.storedCredentialIn(context.Background(), providerID)
}

// storedCredentialIn is storedCredential with its read made in ctx's operation.
func (r *ModelRegistry) storedCredentialIn(ctx context.Context, providerID string) (ai.Credential, bool) {
	r.mu.RLock()
	storage := r.credentialStore
	r.mu.RUnlock()
	if storage == nil {
		return ai.Credential{}, false
	}
	credential, err := storage.Read(ctx, providerID)
	if err != nil || credential == nil {
		return ai.Credential{}, false
	}
	return *credential, true
}

func (r *ModelRegistry) RefreshCatalogs(ctx context.Context, options CatalogRefreshOptions) CatalogRefreshResult {
	result := CatalogRefreshResult{Errors: map[string]error{}}
	if ctx.Err() != nil {
		result.Aborted = true
		return result
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	builtinCtx := ctx
	if !options.AllowNetwork {
		builtinCtx = r.readSnapshotContext(ctx, true)
	}
	wg.Go(func() {
		native := r.refreshNativeModels(ctx, ai.ModelsRefreshOptions{AllowNetwork: new(options.AllowNetwork), Providers: options.Providers, Force: options.Force})
		mu.Lock()
		defer mu.Unlock()
		for _, id := range native.ErrorOrder {
			result.Errors[id] = native.Errors[id]
			result.errorOrder = append(result.errorOrder, id)
		}
	})
	wg.Go(func() {
		remote := r.refreshRemoteCatalogs(builtinCtx, ai.ModelsRefreshOptions{AllowNetwork: new(options.AllowNetwork), Providers: options.Providers, Force: options.Force})
		mu.Lock()
		defer mu.Unlock()
		for _, id := range remote.ErrorOrder {
			result.Errors[id] = remote.Errors[id]
			result.errorOrder = append(result.errorOrder, id)
		}
	})
	wg.Wait()
	maps.Copy(result.Errors, r.refreshNativeProviders(ctx, options.Providers, options.AllowNetwork, options.Force))
	availability := r.reconcileAvailability(ctx, options.Providers, ai.ModelsRefreshResult{Aborted: ctx.Err() != nil, Errors: result.Errors, ErrorOrder: result.errorOrder})
	result.Aborted, result.Errors, result.errorOrder = availability.Aborted, availability.Errors, availability.ErrorOrder
	if backgroundRefresh(ctx) {
		return result
	}
	r.mu.RLock()
	listener := r.onChange
	observers := append([]*modelRegistryChangeListener(nil), r.observers...)
	r.mu.RUnlock()
	for _, observer := range observers {
		observer.publish()
	}
	listener.publish()
	return result
}

func (r *ModelRegistry) readStoredCredential(ctx context.Context, providerID string) (*ai.Credential, error) {
	r.mu.RLock()
	storage := r.credentialStore
	r.mu.RUnlock()
	if storage == nil {
		return nil, nil
	}
	var credential *ai.Credential
	// upstream: packages/ai/src/models.ts:refresh races credential reads against the operation signal while retaining the underlying work.
	err := r.AwaitModelTasks(ctx, func(ctx context.Context) error {
		var err error
		credential, err = storage.Read(ctx, providerID)
		return err
	})
	if err != nil {
		return nil, ai.NewModelsError(ai.ModelsErrorAuth, "Credential store read failed for "+providerID, err)
	}
	return credential, nil
}

func (r *ModelRegistry) catalogStore() ai.ModelsStore {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.modelsStore
}

func (r *ModelRegistry) catalogState(providerID string) *catalogRefreshState {
	r.refreshMu.Lock()
	defer r.refreshMu.Unlock()
	if r.refreshStates == nil {
		r.refreshStates = map[string]*catalogRefreshState{}
	}
	state := r.refreshStates[providerID]
	if state == nil {
		state = &catalogRefreshState{}
		r.refreshStates[providerID] = state
	}
	return state
}

// beginCatalogRefresh supersedes any running refresh of providerID.
func (r *ModelRegistry) beginCatalogRefresh(parent context.Context, providerID string) (context.Context, uint64, func()) {
	state := r.catalogState(providerID)
	ctx, cancel := context.WithCancel(parent)
	r.refreshMu.Lock()
	if state.cancel != nil {
		state.cancel()
	}
	state.generation++
	generation := state.generation
	state.cancel = cancel
	r.refreshMu.Unlock()
	return ctx, generation, func() {
		r.refreshMu.Lock()
		if state.generation == generation {
			state.cancel = nil
		}
		r.refreshMu.Unlock()
		cancel()
	}
}

func (r *ModelRegistry) isCurrentCatalogRefresh(state *catalogRefreshState, generation uint64) bool {
	r.refreshMu.Lock()
	defer r.refreshMu.Unlock()
	return state.generation == generation
}

// publishCatalog mirrors publishProviderModels: publications of one provider
// run in order, persist before updating, and are dropped once superseded.
func (r *ModelRegistry) publishCatalog(ctx context.Context, providerID string, generation uint64, publication ai.ModelsPublication) (bool, error) {
	state := r.catalogState(providerID)
	state.publish.Lock()
	defer state.publish.Unlock()
	if ctx.Err() != nil || !r.isCurrentCatalogRefresh(state, generation) {
		return false, nil
	}
	if publication.Persist != nil {
		if err := r.catalogStore().Write(ctx, providerID, *publication.Persist); err != nil {
			return false, err
		}
	}
	if ctx.Err() != nil || !r.isCurrentCatalogRefresh(state, generation) {
		return false, nil
	}
	if publication.Update != nil {
		publication.Update()
	}
	return true, nil
}
