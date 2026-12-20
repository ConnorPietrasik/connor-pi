package codingagent

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
)

// Upstream 7027:40 uses in-memory credentials and a network refresh that never observes cancellation. Cleanup releases the Go callback only after every source assertion has completed.
func TestLoginSupersedesOlderStalledCatalogRefreshUpstream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started, release := make(chan struct{}), make(chan struct{})
		provider := credentialTestProvider("stalled-login")
		provider.Name = "Stalled Login"
		provider.Auth.APIKey.Login = func(context.Context, ai.AuthInteraction) (ai.Credential, error) {
			return ai.Credential{Type: ai.CredentialAPIKey, Key: "secret"}, nil
		}
		provider.Auth.APIKey.Check = func(_ context.Context, input ai.APIKeyAuthInput) (*ai.AuthCheck, error) {
			if input.Credential != nil && input.Credential.Key != "" {
				return &ai.AuthCheck{Type: ai.CredentialAPIKey, Source: "stored key"}, nil
			}
			return nil, nil
		}
		provider.Auth.APIKey.Resolve = func(_ context.Context, input ai.APIKeyAuthInput) (*ai.AuthResult, error) {
			key, source := "ambient-key", "ambient key"
			if input.Credential != nil && input.Credential.Key != "" {
				key, source = input.Credential.Key, "stored key"
			}
			return &ai.AuthResult{Auth: ai.ModelAuth{APIKey: key}, Source: source}, nil
		}
		provider.RefreshModels = func(refresh ai.RefreshModelsContext) error {
			if refresh.AllowNetwork {
				close(started)
				<-release
			}
			return nil
		}
		store := ai.NewInMemoryAuthStorage(nil)
		registry := credentialTestRuntime(t, store, provider)
		var callers sync.WaitGroup
		defer func() { close(release); callers.Wait(); registry.NativeModels().Close() }()
		refreshed := make(chan ai.ModelsRefreshResult, 1)
		callers.Go(func() {
			refreshed <- registry.RefreshModelRuntime(t.Context(), ai.ModelsRefreshOptions{AllowNetwork: new(true), Providers: []string{provider.ID}})
		})
		<-started
		type loginResult struct {
			credential ai.Credential
			err        error
		}
		login := make(chan loginResult, 1)
		callers.Go(func() {
			credential, err := registry.LoginNativeProvider(t.Context(), provider.ID, ai.CredentialAPIKey, ai.AuthInteraction{
				Prompt: func(context.Context, ai.AuthPrompt) (string, error) { return "unused", nil }, Notify: func(ai.AuthEvent) {},
			})
			login <- loginResult{credential, err}
		})
		synctest.Wait()
		want := ai.Credential{Type: ai.CredentialAPIKey, Key: "secret"}
		select {
		case got := <-login:
			if got.err != nil || !reflect.DeepEqual(got.credential, want) {
				t.Fatalf("login=%+v", got)
			}
		default:
			t.Fatal("login waited for the older network callback")
		}
		if !slices.ContainsFunc(registry.GetAvailable(), func(model ModelEntry) bool { return model.ModelID == "dynamic" }) {
			t.Fatal("dynamic model unavailable after login")
		}
		if got, err := store.Read(t.Context(), provider.ID); err != nil || !reflect.DeepEqual(got, &want) {
			t.Fatalf("stored=%+v err=%v", got, err)
		}
		select {
		case result := <-refreshed:
			if result.Aborted {
				t.Fatal("supersession reported caller cancellation")
			}
		default:
			t.Fatal("older refresh did not settle while its provider callback remained blocked")
		}
	})
}

// Upstream packages/coding-agent/test/suite/regressions/7027-credential-refresh-hang.test.ts:89. The native provider blocks its catalog until the actual 15-second cancellation, while login's owner loop remains responsive.
func TestInteractiveLoginCompletesBeforeBoundedRefreshUpstream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		registry := credentialTestRuntime(t, ai.NewInMemoryAuthStorage(nil))
		mode := newPostLoginTestMode(t)
		mode.opts.ModelRegistry = registry
		mode.opts.Model = &ai.Model{ID: "faux-1", ProviderMeta: ai.ProviderMetadata{ProviderID: "faux"}}
		started := make(chan context.Context, 1)
		provider := credentialTestProvider("stalled-login")
		provider.RefreshModels = func(refresh ai.RefreshModelsContext) error {
			started <- refresh.Signal
			<-refresh.Signal.Done()
			return context.Cause(refresh.Signal)
		}
		if err := registry.RegisterNativeModelsProvider(provider); err != nil {
			t.Fatal(err)
		}
		before := time.Now()
		mode.completeProviderAuthentication(provider.ID, "Stalled Login", ai.CredentialAPIKey, mode.opts.Model, "", nil)
		signal := <-started
		if time.Since(before) != 0 {
			t.Fatal("login waited for catalog refresh")
		}
		if got := plainRender(mode.chatContainer); strings.Contains(got, "Warning:") || strings.Contains(got, "timed out") {
			t.Fatalf("early warning: %s", got)
		}
		<-signal.Done()
		if elapsed := time.Since(before); elapsed != 15*time.Second || !errors.Is(context.Cause(signal), context.DeadlineExceeded) {
			t.Fatalf("deadline = %s, want 15s", elapsed)
		}
		drainPostLoginTasks(mode)
		if got := plainRender(mode.chatContainer); !strings.Contains(got, "Saved API key for Stalled Login, but its model catalog refresh timed out; using cached models.") {
			t.Fatalf("warning missing: %s", got)
		}
	})
}

type credentialDiscoveryHandle struct {
	*postLoginModelHandle
	selected []*ai.Model
}

func (h *credentialDiscoveryHandle) SetModelOnMain(ctx context.Context, model *ai.Model, options ModelMutationOptions, dispatch func(func() error) error) error {
	h.selected = append(h.selected, model)
	return h.postLoginModelHandle.SetModelOnMain(ctx, model, options, dispatch)
}
